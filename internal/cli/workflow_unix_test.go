//go:build !windows

package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ParallaxNorth/relik/internal/config"
	"github.com/ParallaxNorth/relik/internal/display"
	"github.com/ParallaxNorth/relik/internal/docker"
	"github.com/ParallaxNorth/relik/internal/relik"
	"github.com/ParallaxNorth/relik/internal/ui"
)

type fakeDockerPaths struct {
	dir      string
	fixture  string
	state    string
	runArgs  string
	execArgs string
	pullArgs string
	calls    string
}

const fakeDockerScript = `#!/bin/sh
if [ -n "${FAKE_DOCKER_CALLS:-}" ]; then printf '%s\n' "$*" >> "$FAKE_DOCKER_CALLS"; fi
if [ "$1" = "container" ] && [ "$2" = "inspect" ]; then
  if [ -n "${FAKE_DOCKER_MISSING:-}" ] && [ ! -f "$FAKE_DOCKER_STATE" ]; then
    echo "Error response from daemon: No such container" >&2
    exit 1
  fi
  if [ "$3" = "-f" ]; then
    case "$4" in
      "{{.Id}}") echo "sha256:abc123"; exit 0 ;;
      "{{.State.Running}}") echo "${FAKE_DOCKER_RUNNING:-true}"; exit 0 ;;
      *) echo ""; exit 0 ;;
    esac
  fi
  cat "$FAKE_DOCKER_FIXTURE"
  exit 0
fi
if [ "$1" = "image" ] && [ "$2" = "inspect" ]; then
  case "$4" in
    *relik.image*) echo "true" ;;
    *) echo "sha256:image123" ;;
  esac
  exit 0
fi
if [ "$1" = "run" ]; then
  printf '%s\n' "$@" > "$FAKE_DOCKER_RUN_ARGS"
  : > "$FAKE_DOCKER_STATE"
  exit 0
fi
if [ "$1" = "pull" ]; then
  printf '%s\n' "$@" > "$FAKE_DOCKER_PULL_ARGS"
  if [ -n "${FAKE_DOCKER_PULL_STDERR:-}" ]; then
    printf '%s\n' "$FAKE_DOCKER_PULL_STDERR" >&2
  fi
  exit "${FAKE_DOCKER_PULL_EXIT:-0}"
fi
if [ "$1" = "ps" ]; then
  if [ -n "${FAKE_DOCKER_PS_OUTPUT:-}" ]; then
    printf '%s\n' "$FAKE_DOCKER_PS_OUTPUT"
  fi
  exit 0
fi
if [ "$1" = "exec" ]; then
  printf '%s\n' "$@" > "$FAKE_DOCKER_EXEC_ARGS"
  exit "${FAKE_DOCKER_EXEC_EXIT:-0}"
fi
if [ "$1" = "start" ] || [ "$1" = "stop" ] || [ "$1" = "rm" ] || [ "$1" = "create" ]; then
  exit 0
fi
echo "fake docker: unexpected command: $*" >&2
exit 99
`

func newFakeDocker(t *testing.T, inspect docker.ContainerInspect) (*docker.Client, fakeDockerPaths) {
	t.Helper()
	dir := t.TempDir()
	paths := fakeDockerPaths{
		dir:      dir,
		fixture:  filepath.Join(dir, "inspect.json"),
		state:    filepath.Join(dir, "created"),
		runArgs:  filepath.Join(dir, "run-args.txt"),
		execArgs: filepath.Join(dir, "exec-args.txt"),
		pullArgs: filepath.Join(dir, "pull-args.txt"),
		calls:    filepath.Join(dir, "calls.txt"),
	}
	data, err := json.Marshal([]docker.ContainerInspect{inspect})
	if err != nil {
		t.Fatalf("marshal inspect fixture: %v", err)
	}
	if err := os.WriteFile(paths.fixture, data, 0o644); err != nil {
		t.Fatalf("write inspect fixture: %v", err)
	}
	script := filepath.Join(dir, "fake-docker")
	if err := os.WriteFile(script, []byte(fakeDockerScript), 0o755); err != nil {
		t.Fatalf("write fake docker: %v", err)
	}
	t.Setenv("FAKE_DOCKER_FIXTURE", paths.fixture)
	t.Setenv("FAKE_DOCKER_STATE", paths.state)
	t.Setenv("FAKE_DOCKER_RUN_ARGS", paths.runArgs)
	t.Setenv("FAKE_DOCKER_EXEC_ARGS", paths.execArgs)
	t.Setenv("FAKE_DOCKER_PULL_ARGS", paths.pullArgs)
	t.Setenv("FAKE_DOCKER_CALLS", paths.calls)
	return docker.NewWithPrefix(script), paths
}

func newWorkflowApp(t *testing.T, cfg config.Config, client *docker.Client) (*App, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	app, out, errOut := newTestApp(t)
	if err := config.Save(cfg); err != nil {
		t.Fatalf("save test config: %v", err)
	}
	app.dockerClient = client
	app.UI = ui.New(out, errOut)
	return app, out, errOut
}

func readArgFile(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read args file %s: %v", path, err)
	}
	return strings.Split(strings.TrimRight(string(data), "\n"), "\n")
}

func sampleInspect(logsDir, resourcesDir string) docker.ContainerInspect {
	var inspect docker.ContainerInspect
	inspect.ID = "abc123"
	inspect.Name = "/relik-work"
	inspect.Created = "2024-01-02T03:04:05.123456789Z"
	inspect.State.Status = "running"
	inspect.State.Running = true
	inspect.Config.Hostname = "work"
	inspect.Config.Image = "ghcr.io/parallaxnorth/relik:latest"
	inspect.Config.Env = []string{"RELIK_NOVNC=true", "RELIK_VNC_PASSWORD=secretpw", "DISPLAY=:1"}
	inspect.Config.Labels = map[string]string{
		"relik.managed": "true",
		"relik.novnc":   "true",
		"relik.logging": "false",
	}
	inspect.NetworkSettings.Ports = map[string][]docker.PortBinding{
		"6080/tcp": {{HostIP: "127.0.0.1", HostPort: "49152"}},
	}
	inspect.Mounts = []docker.ContainerMount{
		{Type: "bind", Source: logsDir, Destination: "/var/log/relik", RW: true},
		{Type: "bind", Source: resourcesDir, Destination: "/opt/relik/resources", RW: false},
	}
	return inspect
}

func TestInfoCommandShowsEndpointAndLogging(t *testing.T) {
	logsDir := filepath.Join(t.TempDir(), "logs")
	resourcesDir := filepath.Join(t.TempDir(), "resources")
	client, _ := newFakeDocker(t, sampleInspect(logsDir, resourcesDir))
	cfg := config.Default()
	cfg.Resources.Enabled = false
	app, out, errOut := newWorkflowApp(t, cfg, client)
	// Persist a saved info file without a live password to exercise fallback.
	infoPath := relik.InfoPath("work")
	savedInfo := relik.ContainerInfo{
		Name:      "work",
		Container: "relik-work",
		Image:     "ghcr.io/parallaxnorth/relik:latest",
		Logging:   true,
		LogsDir:   logsDir,
		NoVNC: relik.NoVNCInfo{
			Enabled:  true,
			Host:     "127.0.0.1",
			Port:     "49152",
			URL:      relik.NoVNCURL("127.0.0.1", "49152"),
			Password: "savedpw",
		},
	}
	if err := relik.WriteContainerInfo(infoPath, savedInfo); err != nil {
		t.Fatalf("write saved info: %v", err)
	}
	// Remove the live password so info must use the saved password.
	inspectWithoutPassword := sampleInspect(logsDir, resourcesDir)
	inspectWithoutPassword.Config.Env = []string{"RELIK_NOVNC=true"}
	// Rewrite fixture through a fresh client while keeping the same env paths.
	fixture, _ := json.Marshal([]docker.ContainerInspect{inspectWithoutPassword})
	if err := os.WriteFile(os.Getenv("FAKE_DOCKER_FIXTURE"), fixture, 0o644); err != nil {
		t.Fatalf("rewrite fixture: %v", err)
	}

	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "info", "work"})
	if err := root.Execute(); err != nil {
		t.Fatalf("info error: %v", err)
	}
	got := out.String()
	normalized := strings.Join(strings.Fields(got), " ")
	for _, want := range []string{
		"Name: work",
		"Container: relik-work",
		"Status: running",
		"NoVNC URL: " + relik.NoVNCURL("127.0.0.1", "49152"),
		"NoVNC port: 49152",
		"VNC password: savedpw",
		"Logging: enabled",
		"Logs dir: " + logsDir,
		"Resources: " + resourcesDir + " -> /opt/relik/resources (read-only)",
		"Info file: " + infoPath,
	} {
		if !strings.Contains(normalized, want) {
			t.Errorf("info output missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(errOut.String(), "warning") {
		t.Errorf("unexpected warning: %s", errOut.String())
	}
}

func TestStartLoggingPersistsOnExistingContainer(t *testing.T) {
	logsDir := filepath.Join(t.TempDir(), "logs")
	resourcesDir := filepath.Join(t.TempDir(), "resources")
	client, _ := newFakeDocker(t, sampleInspect(logsDir, resourcesDir))
	cfg := config.Default()
	cfg.Resources.Enabled = false
	cfg.Logging = false
	app, out, _ := newWorkflowApp(t, cfg, client)

	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "start", "work", "--logging"})
	if err := root.Execute(); err != nil {
		t.Fatalf("start --logging error: %v", err)
	}
	if !strings.Contains(out.String(), "Container 'work' is already running.") {
		t.Errorf("unexpected start output:\n%s", out.String())
	}
	info, err := relik.ReadContainerInfo(relik.InfoPath("work"))
	if err != nil {
		t.Fatalf("ReadContainerInfo: %v", err)
	}
	if !info.Logging {
		t.Error("start --logging did not persist Logging=true")
	}
	if info.NoVNC.Password != "secretpw" || info.NoVNC.Port != "49152" {
		t.Errorf("persisted NoVNC = %+v, want live inspect values", info.NoVNC)
	}
	if info.LogsDir != logsDir || info.ResourcesDir != resourcesDir {
		t.Errorf("persisted dirs = %q/%q", info.LogsDir, info.ResourcesDir)
	}

	// Explicitly disabling logging updates the persisted preference too.
	app, _, _ = newWorkflowApp(t, cfg, client)
	root = NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "start", "work", "--logging=false"})
	if err := root.Execute(); err != nil {
		t.Fatalf("start --logging=false error: %v", err)
	}
	info, err = relik.ReadContainerInfo(relik.InfoPath("work"))
	if err != nil {
		t.Fatalf("ReadContainerInfo after disable: %v", err)
	}
	if info.Logging {
		t.Error("start --logging=false did not persist Logging=false")
	}
	if info.NoVNC.Password != "secretpw" {
		t.Errorf("NoVNC password lost after update: %+v", info.NoVNC)
	}
}

func TestStartLoggingFromConfigDoesNotSetOverride(t *testing.T) {
	logsDir := filepath.Join(t.TempDir(), "logs")
	client, _ := newFakeDocker(t, sampleInspect(logsDir, ""))
	cfg := config.Default()
	cfg.Resources.Enabled = false
	cfg.Logging = true
	app, _, _ := newWorkflowApp(t, cfg, client)
	// Prevent the info file from influencing resolution: start must not
	// rewrite the info file unless the flag was explicitly passed.
	before, err := relik.ReadContainerInfo(relik.InfoPath("work"))
	if err == nil {
		t.Fatalf("unexpected pre-existing info: %+v", before)
	}
	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "start", "work"})
	if err := root.Execute(); err != nil {
		t.Fatalf("start error: %v", err)
	}
	if _, err := os.Stat(relik.InfoPath("work")); !os.IsNotExist(err) {
		t.Errorf("start without --logging should not create info file: stat err = %v", err)
	}
}

func TestEnterWithLoggingUsesScriptAndUniqueLogPath(t *testing.T) {
	logsDir := filepath.Join(t.TempDir(), "logs")
	client, paths := newFakeDocker(t, sampleInspect(logsDir, ""))
	cfg := config.Default()
	cfg.Resources.Enabled = false
	cfg.Logging = false
	app, out, _ := newWorkflowApp(t, cfg, client)

	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "--shell", "zsh", "enter", "work", "--logging"})
	if err := root.Execute(); err != nil {
		t.Fatalf("enter --logging error: %v", err)
	}
	args := readArgFile(t, paths.execArgs)
	if len(args) != 11 {
		t.Fatalf("exec args = %q, want 11 args", args)
	}
	if args[0] != "exec" || args[1] != "-it" || args[2] != "--env" ||
		args[3] != "RELIK_HOST_TERMINAL=1" || args[4] != "--detach-keys" ||
		args[5] != "ctrl-^" || args[6] != "relik-work" ||
		args[7] != "script" || args[8] != "-qefac" || args[9] != "zsh" {
		t.Errorf("exec args = %q", args)
	}
	remoteLog := args[10]
	if !strings.HasPrefix(remoteLog, "/var/log/relik/session-") || !strings.HasSuffix(remoteLog, ".log") {
		t.Errorf("remote log path = %q", remoteLog)
	}
	name := strings.TrimPrefix(remoteLog, "/var/log/relik/")
	hostLog := filepath.Join(logsDir, name)
	if !strings.Contains(out.String(), "Logging session to "+hostLog) {
		t.Errorf("output missing logging path:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "Session log saved to "+hostLog) {
		t.Errorf("output missing saved path:\n%s", out.String())
	}
	info, err := relik.ReadContainerInfo(relik.InfoPath("work"))
	if err != nil {
		t.Fatalf("ReadContainerInfo: %v", err)
	}
	if !info.Logging {
		t.Error("enter --logging did not persist Logging=true")
	}
}

func TestEnterLoggingFallsBackWhenMountMissing(t *testing.T) {
	client, paths := newFakeDocker(t, sampleInspect("", ""))
	inspect := sampleInspect("", "")
	inspect.Mounts = nil
	fixture, _ := json.Marshal([]docker.ContainerInspect{inspect})
	if err := os.WriteFile(os.Getenv("FAKE_DOCKER_FIXTURE"), fixture, 0o644); err != nil {
		t.Fatalf("rewrite fixture: %v", err)
	}
	cfg := config.Default()
	cfg.Resources.Enabled = false
	cfg.Logging = false
	app, _, errOut := newWorkflowApp(t, cfg, client)
	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "enter", "work", "--logging"})
	if err := root.Execute(); err != nil {
		t.Fatalf("enter --logging fallback error: %v", err)
	}
	if !strings.Contains(errOut.String(), "no /var/log/relik mount") {
		t.Errorf("missing fallback warning: %q", errOut.String())
	}
	args := readArgFile(t, paths.execArgs)
	if len(args) < 8 || args[0] != "exec" || args[1] != "-it" ||
		args[2] != "--env" || args[3] != "RELIK_HOST_TERMINAL=1" ||
		args[4] != "--detach-keys" || args[7] == "script" {
		t.Errorf("fallback exec args = %q, want plain shell exec", args)
	}
}

func TestEnterCreatesContainerAndDisplaysNoVNCInfo(t *testing.T) {
	logsDir := filepath.Join(t.TempDir(), "logs")
	resourcesDir := filepath.Join(t.TempDir(), "resources")
	client, paths := newFakeDocker(t, sampleInspect(logsDir, resourcesDir))
	t.Setenv("FAKE_DOCKER_MISSING", "1")
	cfg := config.Default()
	cfg.Logging = false
	cfg.VNC = true
	cfg.VNCGeometry = "1920x1080"
	cfg.VNCScale = 1
	cfg.Resources = config.Resources{Enabled: true, Dir: resourcesDir}
	app, out, _ := newWorkflowApp(t, cfg, client)
	wantLogsDir := filepath.Join(os.Getenv("RELIK_DATA_DIR"), "work", "logs")

	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "enter", "work"})
	if err := root.Execute(); err != nil {
		t.Fatalf("enter new container error: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, "Created and started 'work'.") {
		t.Errorf("missing creation message:\n%s", got)
	}
	if !strings.Contains(got, "Container info written to "+relik.InfoPath("work")) {
		t.Errorf("missing info file message:\n%s", got)
	}
	if !strings.Contains(got, "NoVNC desktop: "+relik.NoVNCURL("127.0.0.1", "49152")) {
		t.Errorf("missing NoVNC URL:\n%s", got)
	}

	runArgs := readArgFile(t, paths.runArgs)
	joined := strings.Join(runArgs, "\n")
	for _, want := range []string{
		"run\n-dit",
		"--name\nrelik-work",
		"--init",
		"--shm-size\n1g",
		"--hostname\nwork",
		"--publish\n127.0.0.1::6080",
		"RELIK_NOVNC=true",
		"DISPLAY=:1",
		"--volume\n" + wantLogsDir + ":/var/log/relik",
		"--volume\n" + resourcesDir + ":/opt/relik/resources:ro",
		"ghcr.io/parallaxnorth/relik:latest",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("run args missing %q:\n%s", want, joined)
		}
	}
	// Extract the generated VNC password from the run args.
	password := ""
	for i, arg := range runArgs {
		if arg == "--env" && i+1 < len(runArgs) && strings.HasPrefix(runArgs[i+1], "RELIK_VNC_PASSWORD=") {
			password = strings.TrimPrefix(runArgs[i+1], "RELIK_VNC_PASSWORD=")
		}
	}
	if len(password) != 8 {
		t.Fatalf("generated VNC password = %q (len %d), want 8 chars", password, len(password))
	}
	if !strings.Contains(got, "VNC password: "+password) {
		t.Errorf("output missing generated password %q:\n%s", password, got)
	}
	info, err := relik.ReadContainerInfo(relik.InfoPath("work"))
	if err != nil {
		t.Fatalf("ReadContainerInfo: %v", err)
	}
	if !info.NoVNC.Enabled || info.NoVNC.Password != password || info.NoVNC.Port != "49152" {
		t.Errorf("info NoVNC = %+v, want password %q port 49152", info.NoVNC, password)
	}
	if info.ResourcesDir != resourcesDir || info.LogsDir != wantLogsDir {
		t.Errorf("info dirs = %q/%q, want %q/%q", info.ResourcesDir, info.LogsDir, resourcesDir, wantLogsDir)
	}
	// The default enter without --logging runs a plain interactive shell.
	execArgs := readArgFile(t, paths.execArgs)
	if len(execArgs) < 8 || execArgs[0] != "exec" || execArgs[1] != "-it" ||
		execArgs[2] != "--env" || execArgs[3] != "RELIK_HOST_TERMINAL=1" ||
		execArgs[4] != "--detach-keys" || execArgs[6] != "relik-work" || execArgs[7] == "script" {
		t.Errorf("exec args = %q, want plain shell", execArgs)
	}
}

func createWithFakeDocker(t *testing.T, cfg config.Config, args ...string) (*App, *bytes.Buffer, *bytes.Buffer, fakeDockerPaths) {
	t.Helper()
	logsDir := filepath.Join(t.TempDir(), "logs")
	resourcesDir := filepath.Join(t.TempDir(), "resources")
	client, paths := newFakeDocker(t, sampleInspect(logsDir, resourcesDir))
	t.Setenv("FAKE_DOCKER_MISSING", "1")
	app, out, errOut := newWorkflowApp(t, cfg, client)
	root := NewRootCmd(app)
	root.SetArgs(append([]string{"--color", "never"}, args...))
	if err := root.Execute(); err != nil {
		t.Fatalf("relik %v error: %v", args, err)
	}
	return app, out, errOut, paths
}

func TestShellAliasEntersDefaultContainer(t *testing.T) {
	cfg := config.Default()
	cfg.Resources.Enabled = false
	_, _, _, paths := createWithFakeDocker(t, cfg, "shell")

	runArgs := readArgFile(t, paths.runArgs)
	joined := strings.Join(runArgs, "\n")
	if !strings.Contains(joined, "--name\nrelik-default") {
		t.Errorf("run args missing default container name:\n%s", joined)
	}
	execArgs := readArgFile(t, paths.execArgs)
	if len(execArgs) == 0 || !strings.Contains(strings.Join(execArgs, "\n"), "relik-default") {
		t.Errorf("exec args missing default container:\n%s", strings.Join(execArgs, "\n"))
	}
}

func TestStartWithoutNameStartsDefaultContainer(t *testing.T) {
	cfg := config.Default()
	cfg.Resources.Enabled = false
	_, _, _, paths := createWithFakeDocker(t, cfg, "start")

	runArgs := readArgFile(t, paths.runArgs)
	joined := strings.Join(runArgs, "\n")
	if !strings.Contains(joined, "--name\nrelik-default") {
		t.Errorf("run args missing default container name:\n%s", joined)
	}
}

func TestVNCIsDisabledByDefault(t *testing.T) {
	cfg := config.Default()
	cfg.Resources.Enabled = false
	_, out, _, paths := createWithFakeDocker(t, cfg, "enter", "work")

	runArgs := readArgFile(t, paths.runArgs)
	joined := strings.Join(runArgs, "\n")
	for _, unwanted := range []string{"RELIK_NOVNC=true", "RELIK_VNC_PASSWORD=", "--publish\n127.0.0.1::6080", "DISPLAY=:1"} {
		if strings.Contains(joined, unwanted) {
			t.Errorf("run args unexpectedly contain %q:\n%s", unwanted, joined)
		}
	}
	if !strings.Contains(joined, "RELIK_NOVNC=false") {
		t.Errorf("run args missing RELIK_NOVNC=false:\n%s", joined)
	}
	if strings.Contains(out.String(), "NoVNC desktop:") || strings.Contains(out.String(), "VNC password:") {
		t.Errorf("output unexpectedly advertises NoVNC:\n%s", out.String())
	}
	info, err := relik.ReadContainerInfo(relik.InfoPath("work"))
	if err != nil {
		t.Fatalf("ReadContainerInfo: %v", err)
	}
	if info.NoVNC.Enabled || info.NoVNC.Password != "" || info.NoVNC.URL != "" || info.NoVNC.Port != "" {
		t.Errorf("info NoVNC = %+v, want disabled", info.NoVNC)
	}
}

func TestVNCFlagEnablesContainer(t *testing.T) {
	cfg := config.Default()
	cfg.Resources.Enabled = false
	cfg.VNCGeometry = "1920x1080"
	cfg.VNCScale = 1
	_, out, _, paths := createWithFakeDocker(t, cfg, "--vnc", "enter", "work")

	runArgs := readArgFile(t, paths.runArgs)
	joined := strings.Join(runArgs, "\n")
	for _, want := range []string{
		"RELIK_NOVNC=true",
		"RELIK_VNC_GEOMETRY=1920x1080",
		"RELIK_VNC_SCALE=1",
		"GLYCIN_DISABLE_SANDBOX=i-know-the-risks",
		"--publish\n127.0.0.1::6080",
		"DISPLAY=:1",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("run args missing %q:\n%s", want, joined)
		}
	}
	password := ""
	for i, arg := range runArgs {
		if arg == "--env" && i+1 < len(runArgs) && strings.HasPrefix(runArgs[i+1], "RELIK_VNC_PASSWORD=") {
			password = strings.TrimPrefix(runArgs[i+1], "RELIK_VNC_PASSWORD=")
		}
	}
	if len(password) != 8 {
		t.Fatalf("generated VNC password = %q, want 8 chars", password)
	}
	if !strings.Contains(out.String(), "NoVNC desktop: "+relik.NoVNCURL("127.0.0.1", "49152")) {
		t.Errorf("output missing NoVNC URL:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "VNC password: "+password) {
		t.Errorf("output missing VNC password:\n%s", out.String())
	}
	info, err := relik.ReadContainerInfo(relik.InfoPath("work"))
	if err != nil {
		t.Fatalf("ReadContainerInfo: %v", err)
	}
	if !info.NoVNC.Enabled || info.NoVNC.Password != password || info.NoVNC.Port != "49152" {
		t.Errorf("info NoVNC = %+v, want enabled with password %q", info.NoVNC, password)
	}
}

func TestVNCHiDPIConfigEnablesScaling(t *testing.T) {
	cfg := config.Default()
	cfg.Resources.Enabled = false
	cfg.VNCGeometry = "3840x2160"
	cfg.VNCScale = 2
	_, _, _, paths := createWithFakeDocker(t, cfg, "--vnc", "enter", "work")

	runArgs := readArgFile(t, paths.runArgs)
	joined := strings.Join(runArgs, "\n")
	for _, want := range []string{
		"RELIK_VNC_GEOMETRY=3840x2160",
		"RELIK_VNC_SCALE=2",
		"GDK_SCALE=2",
		"GDK_DPI_SCALE=0.5",
		"QT_SCALE_FACTOR=2",
		"XCURSOR_SIZE=40",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("run args missing %q:\n%s", want, joined)
		}
	}
}

func TestVNCAutoSettingsUseDetectedHiDPIDisplay(t *testing.T) {
	cfg := config.Default()
	cfg.Resources.Enabled = false
	cfg.VNCGeometry = config.AutoVNCGeometry
	cfg.VNCScale = config.AutoVNCScale

	logsDir := filepath.Join(t.TempDir(), "logs")
	resourcesDir := filepath.Join(t.TempDir(), "resources")
	client, paths := newFakeDocker(t, sampleInspect(logsDir, resourcesDir))
	t.Setenv("FAKE_DOCKER_MISSING", "1")
	app, _, _ := newWorkflowApp(t, cfg, client)
	app.detectDisplay = func() (display.Info, error) {
		return display.Info{Width: 3840, Height: 2160, Scale: 2}, nil
	}
	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "--vnc", "enter", "work"})
	if err := root.Execute(); err != nil {
		t.Fatalf("relik --vnc enter work error: %v", err)
	}

	joined := strings.Join(readArgFile(t, paths.runArgs), "\n")
	for _, want := range []string{
		"RELIK_VNC_GEOMETRY=3840x2160",
		"RELIK_VNC_SCALE=2",
		"GDK_SCALE=2",
		"GDK_DPI_SCALE=0.5",
		"QT_SCALE_FACTOR=2",
		"XCURSOR_SIZE=40",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("run args missing %q:\n%s", want, joined)
		}
	}
}

func TestVNCAutoSettingsUse1080pWithoutScaling(t *testing.T) {
	cfg := config.Default()
	cfg.Resources.Enabled = false
	cfg.VNCGeometry = config.AutoVNCGeometry
	cfg.VNCScale = config.AutoVNCScale

	logsDir := filepath.Join(t.TempDir(), "logs")
	resourcesDir := filepath.Join(t.TempDir(), "resources")
	client, paths := newFakeDocker(t, sampleInspect(logsDir, resourcesDir))
	t.Setenv("FAKE_DOCKER_MISSING", "1")
	app, _, _ := newWorkflowApp(t, cfg, client)
	app.detectDisplay = func() (display.Info, error) {
		return display.Info{Width: 1920, Height: 1080}, nil
	}
	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "--vnc", "enter", "work"})
	if err := root.Execute(); err != nil {
		t.Fatalf("relik --vnc enter work error: %v", err)
	}

	joined := strings.Join(readArgFile(t, paths.runArgs), "\n")
	for _, want := range []string{
		"RELIK_VNC_GEOMETRY=1920x1080",
		"RELIK_VNC_SCALE=1",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("run args missing %q:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "GDK_SCALE=") {
		t.Errorf("run args unexpectedly enable HiDPI scaling:\n%s", joined)
	}
}

func TestVNCExplicitScaleOverridesAuto(t *testing.T) {
	cfg := config.Default()
	cfg.Resources.Enabled = false
	cfg.VNCGeometry = config.AutoVNCGeometry
	cfg.VNCScale = 1

	logsDir := filepath.Join(t.TempDir(), "logs")
	resourcesDir := filepath.Join(t.TempDir(), "resources")
	client, paths := newFakeDocker(t, sampleInspect(logsDir, resourcesDir))
	t.Setenv("FAKE_DOCKER_MISSING", "1")
	app, _, _ := newWorkflowApp(t, cfg, client)
	app.detectDisplay = func() (display.Info, error) {
		return display.Info{Width: 3840, Height: 2160, Scale: 2}, nil
	}
	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "--vnc", "enter", "work"})
	if err := root.Execute(); err != nil {
		t.Fatalf("relik --vnc enter work error: %v", err)
	}

	joined := strings.Join(readArgFile(t, paths.runArgs), "\n")
	if !strings.Contains(joined, "RELIK_VNC_GEOMETRY=3840x2160") {
		t.Errorf("run args missing detected geometry:\n%s", joined)
	}
	if !strings.Contains(joined, "RELIK_VNC_SCALE=1") {
		t.Errorf("run args missing explicit scale override:\n%s", joined)
	}
	if strings.Contains(joined, "GDK_SCALE=") {
		t.Errorf("run args unexpectedly enable HiDPI scaling with explicit 1x scale:\n%s", joined)
	}
}

func TestVNCAutoSettingsFallBackWhenDetectionFails(t *testing.T) {
	cfg := config.Default()
	cfg.Resources.Enabled = false
	cfg.VNCGeometry = config.AutoVNCGeometry
	cfg.VNCScale = config.AutoVNCScale

	logsDir := filepath.Join(t.TempDir(), "logs")
	resourcesDir := filepath.Join(t.TempDir(), "resources")
	client, paths := newFakeDocker(t, sampleInspect(logsDir, resourcesDir))
	t.Setenv("FAKE_DOCKER_MISSING", "1")
	app, out, errOut := newWorkflowApp(t, cfg, client)
	app.detectDisplay = func() (display.Info, error) {
		return display.Info{}, errors.New("no display server")
	}
	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "--vnc", "enter", "work"})
	if err := root.Execute(); err != nil {
		t.Fatalf("relik --vnc enter work error: %v", err)
	}

	joined := strings.Join(readArgFile(t, paths.runArgs), "\n")
	if !strings.Contains(joined, "RELIK_VNC_GEOMETRY="+config.FallbackVNCGeometry) {
		t.Errorf("run args missing fallback geometry:\n%s", joined)
	}
	if !strings.Contains(joined, "RELIK_VNC_SCALE=1") {
		t.Errorf("run args missing fallback scale:\n%s", joined)
	}
	if !strings.Contains(out.String()+errOut.String(), "Could not detect host display resolution") {
		t.Errorf("output missing detection warning:\n%s%s", out.String(), errOut.String())
	}
}

func TestVNCFlagFalseOverridesConfig(t *testing.T) {
	cfg := config.Default()
	cfg.Resources.Enabled = false
	cfg.VNC = true
	_, out, _, paths := createWithFakeDocker(t, cfg, "enter", "work", "--vnc=false")

	runArgs := readArgFile(t, paths.runArgs)
	joined := strings.Join(runArgs, "\n")
	if !strings.Contains(joined, "RELIK_NOVNC=false") {
		t.Errorf("run args missing RELIK_NOVNC=false:\n%s", joined)
	}
	if strings.Contains(joined, "RELIK_VNC_PASSWORD=") || strings.Contains(joined, "--publish\n127.0.0.1::6080") {
		t.Errorf("run args should not publish NoVNC with --vnc=false:\n%s", joined)
	}
	if strings.Contains(out.String(), "NoVNC desktop:") {
		t.Errorf("output unexpectedly advertises NoVNC:\n%s", out.String())
	}
	info, err := relik.ReadContainerInfo(relik.InfoPath("work"))
	if err != nil {
		t.Fatalf("ReadContainerInfo: %v", err)
	}
	if info.NoVNC.Enabled {
		t.Errorf("info NoVNC = %+v, want disabled", info.NoVNC)
	}
}

func TestContainerCreationSetsTimezone(t *testing.T) {
	t.Setenv("TZ", "Europe/Berlin")
	cfg := config.Default()
	cfg.Resources.Enabled = false
	_, _, _, paths := createWithFakeDocker(t, cfg, "enter", "host-tz")
	runArgs := readArgFile(t, paths.runArgs)
	joined := strings.Join(runArgs, "\n")
	if !strings.Contains(joined, "--env\nTZ=Europe/Berlin") {
		t.Errorf("run args missing host timezone:\n%s", joined)
	}

	cfg.Timezone = "America/New_York"
	_, _, _, paths = createWithFakeDocker(t, cfg, "enter", "config-tz")
	runArgs = readArgFile(t, paths.runArgs)
	joined = strings.Join(runArgs, "\n")
	if !strings.Contains(joined, "--env\nTZ=America/New_York") {
		t.Errorf("run args missing configured timezone override:\n%s", joined)
	}
	if strings.Contains(joined, "TZ=Europe/Berlin") {
		t.Errorf("run args contain host timezone instead of config override:\n%s", joined)
	}
}
