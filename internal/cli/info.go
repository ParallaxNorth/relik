package cli

import (
	"fmt"
	"os/exec"
	"runtime"

	"github.com/ParallaxNorth/relik/internal/docker"
	"github.com/ParallaxNorth/relik/internal/relik"
	"github.com/spf13/cobra"
)

func newInfoCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "info [NAME]",
		Short: "Show container details, NoVNC URL, and password",
		Args:  atMostArgs(1, "relik info [NAME]"),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := relik.DefaultName
			if len(args) == 1 {
				name = args[0]
			}
			return app.containerInfo(name)
		},
	}
}

func newVNCCmd(app *App) *cobra.Command {
	var open bool
	cmd := &cobra.Command{
		Use:     "vnc [NAME]",
		Aliases: []string{"novnc"},
		Short:   "Show (and optionally open) the VNC desktop URL",
		Args:    atMostArgs(1, "relik vnc [NAME]"),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := relik.DefaultName
			if len(args) == 1 {
				name = args[0]
			}
			return app.containerNoVNC(name, open)
		},
	}
	cmd.Flags().BoolVar(&open, "open", false, "open the NoVNC URL in the default browser")
	return cmd
}

type noVNCEndpoint struct {
	Enabled  bool
	Host     string
	Port     string
	Password string
	URL      string
}

// endpointFromInspect merges live container inspect data with the saved info
// file. Live data wins; the saved file fills gaps and keeps the password.
func endpointFromInspect(inspect docker.ContainerInspect, saved relik.ContainerInfo, hasSaved bool) noVNCEndpoint {
	ep := noVNCEndpoint{Host: "127.0.0.1"}
	if host, port, ok := inspect.PublishedPort("6080"); ok {
		ep.Host = host
		ep.Port = port
		ep.Enabled = true
	}
	if password := inspect.EnvValue("RELIK_VNC_PASSWORD"); password != "" {
		ep.Password = password
		ep.Enabled = true
	}
	if inspect.Config.Labels["relik.novnc"] == "true" {
		ep.Enabled = true
	}
	if hasSaved {
		if ep.Port == "" && saved.NoVNC.Port != "" {
			ep.Port = saved.NoVNC.Port
			if saved.NoVNC.Host != "" {
				ep.Host = saved.NoVNC.Host
			}
		}
		if ep.Password == "" {
			ep.Password = saved.NoVNC.Password
		}
		if !ep.Enabled && saved.NoVNC.Enabled {
			ep.Enabled = true
		}
	}
	if !ep.Enabled {
		return noVNCEndpoint{}
	}
	if ep.Port != "" {
		ep.URL = relik.NoVNCURL(ep.Host, ep.Port)
	} else if hasSaved && saved.NoVNC.URL != "" {
		ep.URL = saved.NoVNC.URL
	}
	return ep
}

func (a *App) persistContainerLogging(name string, inspect docker.ContainerInspect, logging bool) {
	path := relik.InfoPath(name)
	info, err := relik.ReadContainerInfo(path)
	if err != nil {
		info = relik.ContainerInfo{
			Name:      name,
			Container: relik.ContainerName(name),
			Image:     inspect.Config.Image,
			Hostname:  inspect.Config.Hostname,
			CreatedAt: inspect.Created,
			LogsDir:   relik.LogsDir(name),
		}
		for _, m := range inspect.Mounts {
			info.Mounts = append(info.Mounts, m.VolumeSpec())
			switch m.Destination {
			case "/opt/relik/resources":
				info.ResourcesDir = m.Source
			case "/var/log/relik":
				info.LogsDir = m.Source
			}
		}
		ep := endpointFromInspect(inspect, relik.ContainerInfo{}, false)
		if ep.Enabled {
			info.NoVNC = relik.NoVNCInfo{
				Enabled:  true,
				Host:     ep.Host,
				Port:     ep.Port,
				URL:      ep.URL,
				Password: ep.Password,
			}
		}
	}
	info.Logging = logging
	if err := relik.WriteContainerInfo(path, info); err != nil {
		a.UI.Warnf("Could not update container info file: %v", err)
	}
}

func (a *App) containerInfo(name string) error {
	if err := relik.ValidateName(name); err != nil {
		return err
	}
	client, err := a.client()
	if err != nil {
		return err
	}
	cname := relik.ContainerName(name)
	inspect, err := client.InspectContainer(cname)
	if err != nil {
		if !client.ContainerExists(cname) {
			return fmt.Errorf("no such container: %s", name)
		}
		return dockerFailure(fmt.Sprintf("failed to inspect container '%s'", cname), err)
	}

	infoPath := relik.InfoPath(name)
	saved, savedErr := relik.ReadContainerInfo(infoPath)
	hasSaved := savedErr == nil

	image := inspect.Config.Image
	if image == "" && hasSaved {
		image = saved.Image
	}
	if image == "" {
		image = "unknown"
	}
	created := inspect.Created
	if created == "" && hasSaved {
		created = saved.CreatedAt
	}
	state := inspect.State.Status
	if state == "" {
		if inspect.State.Running {
			state = "running"
		} else {
			state = "unknown"
		}
	}

	logging := a.cfg.Logging
	if hasSaved {
		logging = saved.Logging
	} else if v, ok := inspect.Config.Labels["relik.logging"]; ok {
		logging = v == "true"
	}
	endpoint := endpointFromInspect(inspect, saved, hasSaved)
	logsDir := relik.LogsDir(name)
	if hasSaved && saved.LogsDir != "" {
		logsDir = saved.LogsDir
	} else {
		for _, m := range inspect.Mounts {
			if m.Destination == "/var/log/relik" && m.Source != "" {
				logsDir = m.Source
				break
			}
		}
	}

	label := func(s string) string {
		return a.UI.Accent(fmt.Sprintf("%-14s", s+":"))
	}
	a.UI.Printf("%s%s", label("Name"), name)
	a.UI.Printf("%s%s", label("Container"), cname)
	a.UI.Printf("%s%s", label("Image"), image)
	if inspect.Config.Hostname != "" {
		a.UI.Printf("%s%s", label("Hostname"), inspect.Config.Hostname)
	}
	a.UI.Printf("%s%s", label("Status"), a.stateStyle(state)(state))
	if created != "" {
		a.UI.Printf("%s%s", label("Created"), created)
	}

	if endpoint.Enabled {
		if endpoint.URL != "" {
			a.UI.Printf("%s%s", label("NoVNC URL"), a.UI.Accent(endpoint.URL))
		} else {
			a.UI.Printf("%s%s", label("NoVNC URL"), "unavailable (no published port)")
		}
		if endpoint.Port != "" {
			a.UI.Printf("%s%s", label("NoVNC port"), fmt.Sprintf("%s (host %s -> container 6080)", endpoint.Port, endpoint.Host))
		}
		if endpoint.Password != "" {
			a.UI.Printf("%s%s", label("VNC password"), endpoint.Password)
		}
	} else {
		a.UI.Printf("%s%s", label("NoVNC"), "disabled")
	}

	logState := "disabled"
	if logging {
		logState = "enabled"
		if !inspect.HasMount("/var/log/relik") {
			logState += " (unavailable: no /var/log/relik mount)"
		}
	}
	a.UI.Printf("%s%s", label("Logging"), logState)
	a.UI.Printf("%s%s", label("Logs dir"), logsDir)

	resourcesSource := ""
	for _, m := range inspect.Mounts {
		if m.Destination == "/opt/relik/resources" {
			resourcesSource = m.Source
			break
		}
	}
	if resourcesSource == "" && hasSaved && saved.ResourcesDir != "" && inspect.HasMount("/opt/relik/resources") {
		resourcesSource = saved.ResourcesDir
	}
	if resourcesSource != "" {
		a.UI.Printf("%s%s -> /opt/relik/resources (read-only)", label("Resources"), resourcesSource)
	} else {
		a.UI.Printf("%s%s", label("Resources"), "not mounted")
	}

	if hasSaved {
		a.UI.Printf("%s%s", label("Info file"), infoPath)
	} else {
		a.UI.Printf("%s%s", label("Info file"), infoPath+" (not found)")
	}

	if len(inspect.Mounts) > 0 {
		a.UI.Printf("%s", label("Mounts"))
		for _, m := range inspect.Mounts {
			a.UI.Printf("  %s", m.VolumeSpec())
		}
	}
	a.notifyImageUpdate(image)
	return nil
}

func (a *App) containerNoVNC(name string, open bool) error {
	if err := relik.ValidateName(name); err != nil {
		return err
	}
	client, err := a.client()
	if err != nil {
		return err
	}
	cname := relik.ContainerName(name)
	inspect, err := client.InspectContainer(cname)
	if err != nil {
		if !client.ContainerExists(cname) {
			return fmt.Errorf("no such container: %s", name)
		}
		return dockerFailure(fmt.Sprintf("failed to inspect container '%s'", cname), err)
	}
	if !inspect.State.Running {
		if err := client.StartContainer(cname); err != nil {
			return dockerFailure(fmt.Sprintf("failed to start container '%s'", cname), err)
		}
		a.UI.Successf("Started '%s'.", name)
		if updated, err := client.InspectContainer(cname); err == nil {
			inspect = updated
		}
	}
	saved, savedErr := relik.ReadContainerInfo(relik.InfoPath(name))
	endpoint := endpointFromInspect(inspect, saved, savedErr == nil)
	if !endpoint.Enabled || endpoint.URL == "" {
		return fmt.Errorf("VNC is not enabled for container '%s'", name)
	}
	a.UI.Infof("VNC desktop: %s", endpoint.URL)
	if endpoint.Password != "" {
		a.UI.Infof("VNC password: %s", endpoint.Password)
	}
	if open {
		if err := openURL(endpoint.URL); err != nil {
			a.UI.Warnf("Could not open browser: %v", err)
		}
	}
	return nil
}

func openURL(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}
