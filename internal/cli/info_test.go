package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ParallaxNorth/relik/internal/config"
	"github.com/ParallaxNorth/relik/internal/docker"
	"github.com/ParallaxNorth/relik/internal/relik"
)

func TestEndpointFromInspectMergesLiveAndSaved(t *testing.T) {
	inspect := docker.ContainerInspect{}
	inspect.Config.Env = []string{"RELIK_NOVNC=true", "RELIK_VNC_PASSWORD=livepass"}
	inspect.Config.Labels = map[string]string{"relik.novnc": "true"}
	inspect.NetworkSettings.Ports = map[string][]docker.PortBinding{
		"6080/tcp": {{HostIP: "127.0.0.1", HostPort: "49152"}},
	}
	saved := relik.ContainerInfo{
		NoVNC: relik.NoVNCInfo{
			Enabled:  true,
			Host:     "127.0.0.1",
			Port:     "11111",
			URL:      relik.NoVNCURL("127.0.0.1", "11111"),
			Password: "savedpw",
		},
	}
	ep := endpointFromInspect(inspect, saved, true)
	if !ep.Enabled || ep.Host != "127.0.0.1" || ep.Port != "49152" {
		t.Errorf("endpoint = %+v, want live host/port", ep)
	}
	if ep.Password != "livepass" {
		t.Errorf("password = %q, want livepass", ep.Password)
	}
	wantURL := relik.NoVNCURL("127.0.0.1", "49152")
	if ep.URL != wantURL {
		t.Errorf("URL = %q, want %q", ep.URL, wantURL)
	}
}

func TestEndpointFromInspectFallsBackToSaved(t *testing.T) {
	inspect := docker.ContainerInspect{}
	inspect.Config.Labels = map[string]string{"relik.novnc": "true"}
	saved := relik.ContainerInfo{
		NoVNC: relik.NoVNCInfo{
			Enabled:  true,
			Host:     "127.0.0.1",
			Port:     "22222",
			URL:      relik.NoVNCURL("127.0.0.1", "22222"),
			Password: "savedpw",
		},
	}
	ep := endpointFromInspect(inspect, saved, true)
	if !ep.Enabled || ep.Port != "22222" || ep.Password != "savedpw" {
		t.Errorf("endpoint = %+v, want saved port/password", ep)
	}
	if ep.URL != saved.NoVNC.URL {
		t.Errorf("URL = %q, want %q", ep.URL, saved.NoVNC.URL)
	}
}

func TestEndpointFromInspectDisabled(t *testing.T) {
	ep := endpointFromInspect(docker.ContainerInspect{}, relik.ContainerInfo{}, false)
	if ep != (noVNCEndpoint{}) {
		t.Errorf("endpoint = %+v, want zero", ep)
	}
}

func TestPersistContainerLoggingCreatesAndUpdatesInfo(t *testing.T) {
	app, _, _ := newTestApp(t)
	created := "2024-01-02T03:04:05.123456789Z"
	resourceDir := filepath.Join(t.TempDir(), "res")
	logsDir := filepath.Join(t.TempDir(), "logs")
	inspect := docker.ContainerInspect{
		Created: created,
		Config: struct {
			Hostname   string            `json:"Hostname"`
			Image      string            `json:"Image"`
			Env        []string          `json:"Env"`
			Labels     map[string]string `json:"Labels"`
			Entrypoint []string          `json:"Entrypoint"`
			Cmd        []string          `json:"Cmd"`
		}{
			Hostname: "work",
			Image:    "example/relik:latest",
			Env:      []string{"RELIK_VNC_PASSWORD=secretpw"},
			Labels:   map[string]string{"relik.novnc": "true"},
		},
		NetworkSettings: struct {
			Ports map[string][]docker.PortBinding `json:"Ports"`
		}{
			Ports: map[string][]docker.PortBinding{
				"6080/tcp": {{HostIP: "127.0.0.1", HostPort: "49152"}},
			},
		},
		Mounts: []docker.ContainerMount{
			{Source: logsDir, Destination: "/var/log/relik", RW: true},
			{Source: resourceDir, Destination: "/opt/relik/resources", RW: false},
		},
	}
	app.persistContainerLogging("work", inspect, true)

	infoPath := relik.InfoPath("work")
	info, err := relik.ReadContainerInfo(infoPath)
	if err != nil {
		t.Fatalf("ReadContainerInfo error: %v", err)
	}
	if !info.Logging {
		t.Error("Logging = false, want true")
	}
	if info.Name != "work" || info.Container != "relik-work" || info.Image != "example/relik:latest" {
		t.Errorf("identity fields = %+v", info)
	}
	if info.Hostname != "work" || info.CreatedAt != created {
		t.Errorf("hostname/created = %q/%q", info.Hostname, info.CreatedAt)
	}
	if info.LogsDir != logsDir || info.ResourcesDir != resourceDir {
		t.Errorf("logs/resources dirs = %q/%q", info.LogsDir, info.ResourcesDir)
	}
	if !info.NoVNC.Enabled || info.NoVNC.Port != "49152" || info.NoVNC.Password != "secretpw" {
		t.Errorf("NoVNC = %+v", info.NoVNC)
	}
	if fi, err := os.Stat(infoPath); err != nil {
		t.Fatalf("stat info file: %v", err)
	} else if fi.Mode().Perm() != 0o600 {
		t.Errorf("info file mode = %o, want 600", fi.Mode().Perm())
	}

	// Updating an existing info file must preserve existing fields such as the
	// saved password and NOVNC host/port when inspect data has no live port.
	emptyInspect := docker.ContainerInspect{Created: created}
	emptyInspect.Config.Hostname = "work"
	emptyInspect.Config.Image = "example/relik:latest"
	app.persistContainerLogging("work", emptyInspect, false)
	updated, err := relik.ReadContainerInfo(infoPath)
	if err != nil {
		t.Fatalf("ReadContainerInfo after update: %v", err)
	}
	if updated.Logging {
		t.Error("Logging = true after disabling, want false")
	}
	if updated.NoVNC.Password != "secretpw" || updated.NoVNC.Port != "49152" {
		t.Errorf("NoVNC lost on update: %+v", updated.NoVNC)
	}
	if updated.ResourcesDir != resourceDir || updated.LogsDir != logsDir {
		t.Errorf("dirs lost on update: %+v", updated)
	}
}

func TestParseMountsMergesAndOverridesTargets(t *testing.T) {
	app, _, _ := newTestApp(t)
	app.cfg.DefaultMounts = []string{"/host/a:/data", "/host/b:/b:ro"}
	app.mountSpecs = []string{"/host/c:/data:rw", "/host/d:/d"}
	mounts, err := app.parseMounts()
	if err != nil {
		t.Fatalf("parseMounts error: %v", err)
	}
	if len(mounts) != 3 {
		t.Fatalf("got %d mounts, want 3: %+v", len(mounts), mounts)
	}
	if mounts[0].Target != "/data" || mounts[0].Host != "/host/c" || mounts[0].Mode != "rw" {
		t.Errorf("override mount = %+v, want /host/c:/data:rw", mounts[0])
	}
	if mounts[1].Target != "/b" || mounts[1].Host != "/host/b" || mounts[1].Mode != "ro" {
		t.Errorf("second mount = %+v", mounts[1])
	}
	if mounts[2].Target != "/d" || mounts[2].Host != "/host/d" {
		t.Errorf("third mount = %+v", mounts[2])
	}
}

func TestPrepareMountsAddsLogsAndResources(t *testing.T) {
	app, _, _ := newTestApp(t)
	dataDir := os.Getenv("RELIK_DATA_DIR")
	resourceDir := filepath.Join(t.TempDir(), "custom-resources")
	app.cfg = config.Default()
	app.cfg.Resources = config.Resources{Enabled: true, Dir: resourceDir}

	mounts, err := app.prepareMounts("work", []relik.Mount{{Host: "/host/ctf", Target: "/CTF"}})
	if err != nil {
		t.Fatalf("prepareMounts error: %v", err)
	}
	targets := map[string]relik.Mount{}
	for _, m := range mounts {
		targets[m.Target] = m
	}
	if len(mounts) != 3 {
		t.Fatalf("got %d mounts, want 3: %+v", len(mounts), mounts)
	}
	if m := targets["/CTF"]; m.Host != "/host/ctf" {
		t.Errorf("CTF mount = %+v", m)
	}
	logsMount := targets["/var/log/relik"]
	wantLogs := filepath.Join(dataDir, "work", "logs")
	if logsMount.Host != wantLogs {
		t.Errorf("logs mount = %+v, want host %q", logsMount, wantLogs)
	}
	if fi, err := os.Stat(wantLogs); err != nil {
		t.Fatalf("logs dir not created: %v", err)
	} else if fi.Mode().Perm() != 0o700 {
		t.Errorf("logs dir mode = %o, want 700", fi.Mode().Perm())
	}
	resMount := targets["/opt/relik/resources"]
	if resMount.Host != resourceDir || resMount.Mode != "ro" {
		t.Errorf("resources mount = %+v, want %s ro", resMount, resourceDir)
	}
	if _, err := os.Stat(resourceDir); err != nil {
		t.Errorf("resources dir not created: %v", err)
	}

	// Explicit user mounts for the managed targets are not duplicated.
	customLogs := filepath.Join(t.TempDir(), "custom-logs")
	customRes := filepath.Join(t.TempDir(), "custom-res")
	mounts, err = app.prepareMounts("work", []relik.Mount{
		{Host: customLogs, Target: "/var/log/relik"},
		{Host: customRes, Target: "/opt/relik/resources", Mode: "ro"},
	})
	if err != nil {
		t.Fatalf("prepareMounts override error: %v", err)
	}
	if len(mounts) != 2 {
		t.Fatalf("got %d mounts with overrides, want 2: %+v", len(mounts), mounts)
	}
	if mounts[0].Host != customLogs || mounts[1].Host != customRes {
		t.Errorf("override mounts = %+v", mounts)
	}

	// Disabling resources omits the resources mount.
	app.cfg.Resources.Enabled = false
	mounts, err = app.prepareMounts("work", nil)
	if err != nil {
		t.Fatalf("prepareMounts disabled error: %v", err)
	}
	if len(mounts) != 1 || mounts[0].Target != "/var/log/relik" {
		t.Errorf("mounts with resources disabled = %+v", mounts)
	}
}
