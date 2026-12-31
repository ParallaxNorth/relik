// Package cli implements the relik command-line interface.
package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ParallaxNorth/relik/internal/buildinfo"
	"github.com/ParallaxNorth/relik/internal/config"
	"github.com/ParallaxNorth/relik/internal/display"
	"github.com/ParallaxNorth/relik/internal/docker"
	"github.com/ParallaxNorth/relik/internal/relik"
	"github.com/ParallaxNorth/relik/internal/ui"
	"github.com/spf13/cobra"
)

type exitCodeError struct {
	code int
}

func (e *exitCodeError) Error() string {
	return fmt.Sprintf("exit status %d", e.code)
}

// App holds shared state for the CLI commands.
type App struct {
	UI *ui.UI

	image      string
	mountSpecs []string
	colorMode  string
	shell      string
	logging    bool
	loggingSet bool
	vnc        bool
	vncSet     bool

	cfg         config.Config
	configReady bool

	stdin       io.Reader
	interactive *bool

	detectDisplay      func() (display.Info, error)
	exportOpenCodeAuth func() ([]byte, bool, error)
	checkImageUpdate   func(ref string) (bool, error)

	dockerClient *docker.Client
}

// Execute runs the CLI and returns the process exit code.
func Execute() int {
	cobra.EnableCommandSorting = false

	app := &App{UI: ui.New(os.Stdout, os.Stderr), stdin: os.Stdin}
	_ = app.UI.SetColorMode("auto")
	root := NewRootCmd(app)
	if err := root.Execute(); err != nil {
		var codeErr *exitCodeError
		if errors.As(err, &codeErr) {
			return codeErr.code
		}
		fmt.Fprintln(os.Stderr, app.UI.Error("relik: "+err.Error()))
		return 1
	}
	return 0
}

// NewRootCmd builds the relik command tree.
func NewRootCmd(app *App) *cobra.Command {
	root := &cobra.Command{
		Use:   "relik [COMMAND] [NAME]",
		Short: "Manage persistent Kali Linux containers",
		Long: `Manage persistent Kali Linux containers.

Containers are named "relik-NAME" and persist after you exit. New containers
use a preconfigured Kali image with kali-linux-headless, zsh, tmux, neovim,
atuin, NoVNC, Firefox ESR, and other tools installed.

The first run asks a few questions and saves defaults to
~/.config/relik/relik.conf. A resources directory at
~/.local/share/relik/resources is created and mounted read-only at
/opt/relik/resources in new containers.`,
		Example: `  relik                              # show help
  relik shell                        # create/start/enter the default container
  relik start                        # create/start the default container
  relik work                         # create/start/enter the "work" container
  relik enter work
  relik --mount ~/Projects:/Projects enter work
  relik exec work -- id
  relik exec work --workdir /home/relik --env FOO=bar -- sh -c 'echo "$FOO"'
  relik agent opencode work     # run OpenCode inside the container
  relik pull                    # pull/update the configured image
  relik start work --mount ~/scratch:/scratch --logging
  relik --vnc enter desktop          # enable the VNC web desktop on creation
  relik info work                    # show status, VNC URL, and password
  relik vnc work --open
  relik config
  relik config init
  relik stop work
  relik rm work
  relik clone work work-backup
  relik clones
  relik images
  relik image rm work-backup
  relik image prune`,
		Version:       buildinfo.Version,
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ArbitraryArgs,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			if err := app.UI.SetColorMode(app.colorMode); err != nil {
				return err
			}
			app.loggingSet = flagChanged(cmd, "logging")
			app.vncSet = flagChanged(cmd, "vnc")
			if isConfigFreeCommand(cmd) {
				return nil
			}
			if cmd == cmd.Root() && len(args) == 0 {
				return nil
			}
			if err := app.ensureConfig(); err != nil {
				return err
			}
			app.resolveOptions(cmd)
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			switch len(args) {
			case 0:
				return cmd.Help()
			case 1:
				return app.enterContainer(args[0])
			default:
				return fmt.Errorf("too many arguments (try 'relik help')")
			}
		},
	}
	root.SetVersionTemplate("{{.Name}} {{.Version}}\n")

	root.PersistentFlags().StringVar(&app.image, "image", buildinfo.DefaultImage,
		"image used when creating new containers [env: RELIK_IMAGE]")
	root.PersistentFlags().StringArrayVarP(&app.mountSpecs, "mount", "v", nil,
		"bind mount a host path into new containers (HOST:CONTAINER[:MODE], repeatable)")
	root.PersistentFlags().StringVar(&app.colorMode, "color", "auto",
		"colorize output: auto, always, or never [env: NO_COLOR]")
	root.PersistentFlags().StringVar(&app.shell, "shell", "auto",
		"shell for 'enter': auto, zsh, bash, or sh")
	root.PersistentFlags().BoolVarP(&app.logging, "logging", "l", false,
		"write session output to a timestamped log in ~/.local/share/relik/NAME/logs")
	root.PersistentFlags().BoolVar(&app.vnc, "vnc", false,
		"enable the VNC web desktop for new containers (or set vnc = true in the config)")

	root.AddCommand(
		newEnterCmd(app),
		newExecCmd(app),
		newAgentCmd(app),
		newPullCmd(app),
		newStartCmd(app),
		newStopCmd(app),
		newRemoveCmd(app),
		newCloneCmd(app),
		newListCmd(app),
		newClonesCmd(app),
		newInfoCmd(app),
		newVNCCmd(app),
		newConfigCmd(app),
		newImagesCmd(app),
		newImageCmd(app),
		newRMICmd(app),
		newPruneCmd(app),
		newVersionCmd(app),
	)

	return root
}

func flagChanged(cmd *cobra.Command, name string) bool {
	if f := cmd.Flags().Lookup(name); f != nil && f.Changed {
		return true
	}
	if f := cmd.InheritedFlags().Lookup(name); f != nil && f.Changed {
		return true
	}
	if f := cmd.Root().PersistentFlags().Lookup(name); f != nil && f.Changed {
		return true
	}
	return false
}

// resolveOptions applies flag > environment > config > default precedence
// for options that can be set in multiple places.
func (a *App) resolveOptions(cmd *cobra.Command) {
	image := strings.TrimSpace(a.image)
	if !flagChanged(cmd, "image") {
		switch {
		case strings.TrimSpace(os.Getenv("RELIK_IMAGE")) != "":
			image = strings.TrimSpace(os.Getenv("RELIK_IMAGE"))
		case strings.TrimSpace(a.cfg.Image) != "":
			image = strings.TrimSpace(a.cfg.Image)
		default:
			image = buildinfo.DefaultImage
		}
	}
	a.image = image

	if !a.loggingSet {
		a.logging = a.cfg.Logging
	}
	if !a.vncSet {
		a.vnc = a.cfg.VNC
	}
}

func (a *App) client() (*docker.Client, error) {
	if a.dockerClient != nil {
		return a.dockerClient, nil
	}
	c, err := docker.Detect()
	if err != nil {
		return nil, err
	}
	a.dockerClient = c
	return c, nil
}

// parseMounts combines config default mounts with CLI mounts. Later mounts
// override earlier ones with the same container target.
func (a *App) parseMounts() ([]relik.Mount, error) {
	home, _ := os.UserHomeDir()
	specs := make([]string, 0, len(a.cfg.DefaultMounts)+len(a.mountSpecs))
	specs = append(specs, a.cfg.DefaultMounts...)
	specs = append(specs, a.mountSpecs...)

	mounts := make([]relik.Mount, 0, len(specs))
	indexByTarget := make(map[string]int, len(specs))
	for _, spec := range specs {
		m, err := relik.ParseMount(spec, home)
		if err != nil {
			return nil, fmt.Errorf("mount '%s': %w", spec, err)
		}
		if i, ok := indexByTarget[m.Target]; ok {
			mounts[i] = m
			continue
		}
		indexByTarget[m.Target] = len(mounts)
		mounts = append(mounts, m)
	}
	return mounts, nil
}

func (a *App) shellValue() (string, error) {
	switch a.shell {
	case "", "auto":
		return "auto", nil
	case "zsh", "bash", "sh":
		return a.shell, nil
	default:
		return "", fmt.Errorf("invalid shell '%s' (use auto, zsh, bash, or sh)", a.shell)
	}
}

func validateMountHosts(mounts []relik.Mount) error {
	for _, m := range mounts {
		if _, err := os.Stat(m.Host); err != nil {
			if os.IsNotExist(err) {
				return fmt.Errorf("mount host path '%s' does not exist", m.Host)
			}
			return fmt.Errorf("cannot access mount host path '%s': %v", m.Host, err)
		}
	}
	return nil
}

func dockerFailure(prefix string, err error) error {
	var cmdErr *docker.CommandError
	if errors.As(err, &cmdErr) {
		if detail := cmdErr.Detail(); detail != "" {
			return fmt.Errorf("%s: %s", prefix, detail)
		}
	}
	return fmt.Errorf("%s: %w", prefix, err)
}

func (a *App) warnMountsIgnored(name string) {
	if len(a.mountSpecs) == 0 {
		return
	}
	a.UI.Warnf("Container '%s' already exists; mount options only apply when a container is created.", name)
}

func (a *App) prepareMounts(name string, userMounts []relik.Mount) ([]relik.Mount, error) {
	mounts := append([]relik.Mount(nil), userMounts...)
	hasTarget := func(target string) bool {
		for _, m := range mounts {
			if m.Target == target {
				return true
			}
		}
		return false
	}

	logsDir := relik.LogsDir(name)
	if err := os.MkdirAll(logsDir, 0o700); err != nil {
		return nil, fmt.Errorf("create log directory '%s': %w", logsDir, err)
	}
	if !hasTarget("/var/log/relik") {
		mounts = append(mounts, relik.Mount{Host: logsDir, Target: "/var/log/relik"})
	}

	if a.cfg.Resources.Enabled {
		resourcesDir := a.cfg.ResourcesDir()
		if resourcesDir == "" {
			return nil, fmt.Errorf("resources directory cannot be empty")
		}
		if !hasTarget("/opt/relik/resources") {
			if err := os.MkdirAll(resourcesDir, 0o755); err != nil {
				return nil, fmt.Errorf("create resources directory '%s': %w", resourcesDir, err)
			}
			mounts = append(mounts, relik.Mount{
				Host:   resourcesDir,
				Target: "/opt/relik/resources",
				Mode:   "ro",
			})
		}
	}
	return mounts, nil
}

func (a *App) createContainer(client *docker.Client, name, image string, start bool, mounts []relik.Mount, labels []docker.Label) error {
	cname := relik.ContainerName(name)
	if strings.TrimSpace(image) == "" {
		image = a.image
	}
	image = strings.TrimSpace(image)
	if image == "" {
		return fmt.Errorf("image cannot be empty")
	}
	allMounts, err := a.prepareMounts(name, mounts)
	if err != nil {
		return err
	}
	if err := validateMountHosts(allMounts); err != nil {
		return err
	}
	if !client.ImageExists(image) {
		a.UI.Infof("Pulling image '%s'...", image)
		if err := client.PullImage(image, a.UI.Out, a.UI.Err); err != nil {
			return dockerFailure(fmt.Sprintf("failed to pull image '%s'", image), err)
		}
	}

	imageIsRelik := client.ImageIsRelik(image)
	vnc := a.vnc
	if vnc && !imageIsRelik {
		a.UI.Warnf("NoVNC is only available for relik images; creating '%s' without NoVNC. Use a relik image or disable NoVNC to silence this warning.", name)
		vnc = false
	}
	vncPassword := ""
	var env []string
	var ports []string
	if tz := relik.ResolveTimezone(a.cfg.Timezone); tz != "" {
		env = append(env, "TZ="+tz)
	}
	if imageIsRelik {
		env = append(env, "RELIK_NOVNC="+strconv.FormatBool(vnc))
		if vnc {
			vncPassword, err = relik.GenerateVNCPassword()
			if err != nil {
				return err
			}
			geometry, scale := a.resolveVNCSettings(a.cfg.VNCGeometry, a.cfg.VNCScale)
			env = append(env,
				"RELIK_VNC_PASSWORD="+vncPassword,
				"RELIK_VNC_GEOMETRY="+geometry,
				"RELIK_VNC_SCALE="+strconv.Itoa(scale),
				"DISPLAY=:1",
				// Glycin's bubblewrap sandbox cannot nest inside container
				// sandboxes; keep GTK/Xfce icon loading working.
				"GLYCIN_DISABLE_SANDBOX=i-know-the-risks",
			)
			env = append(env, vncDesktopEnv(scale)...)
			ports = append(ports, "127.0.0.1::6080")
		}
	}

	labels = append([]docker.Label(nil), labels...)
	labels = append(labels,
		docker.Label{Key: "relik.novnc", Value: strconv.FormatBool(vnc)},
		docker.Label{Key: "relik.logging", Value: strconv.FormatBool(a.logging)},
	)

	opts := docker.CreateOptions{
		Name:        cname,
		Hostname:    name,
		Image:       image,
		Start:       start,
		Mounts:      allMounts,
		ExtraLabels: labels,
		Env:         env,
		Ports:       ports,
		ShmSize:     "1g",
	}
	if !imageIsRelik {
		opts.Entrypoint = "/bin/sleep"
		opts.Command = []string{"infinity"}
	}

	if err := client.CreateContainer(opts); err != nil {
		if isTunUnavailable(err) {
			_ = client.RemoveContainer(cname)
			a.UI.Warnf("Could not attach /dev/net/tun; creating container without VPN device support.")
			opts.DisableTun = true
			if err := client.CreateContainer(opts); err != nil {
				return dockerFailure(fmt.Sprintf("failed to create container '%s'", cname), err)
			}
		} else {
			return dockerFailure(fmt.Sprintf("failed to create container '%s'", cname), err)
		}
	}

	info := relik.ContainerInfo{
		Name:      name,
		Container: cname,
		Image:     image,
		Hostname:  name,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Logging:   a.logging,
		LogsDir:   relik.LogsDir(name),
		NoVNC: relik.NoVNCInfo{
			Enabled:  vnc,
			Password: vncPassword,
		},
	}
	for _, m := range allMounts {
		info.Mounts = append(info.Mounts, m.VolumeSpec())
		switch m.Target {
		case "/opt/relik/resources":
			info.ResourcesDir = m.Host
		case "/var/log/relik":
			info.LogsDir = m.Host
		}
	}
	if vnc {
		info.NoVNC.Host = "127.0.0.1"
		if inspect, inspectErr := client.InspectContainer(cname); inspectErr == nil {
			if host, port, ok := inspect.PublishedPort("6080"); ok {
				info.NoVNC.Host = host
				info.NoVNC.Port = port
				info.NoVNC.URL = relik.NoVNCURL(host, port)
			}
		}
	}

	infoPath := relik.InfoPath(name)
	if err := relik.WriteContainerInfo(infoPath, info); err != nil {
		a.UI.Warnf("Could not write container info file: %v", err)
	} else {
		a.UI.Infof("Container info written to %s", infoPath)
	}
	if info.NoVNC.Enabled {
		if info.NoVNC.URL != "" {
			a.UI.Infof("NoVNC desktop: %s", info.NoVNC.URL)
		}
		if info.NoVNC.Password != "" {
			a.UI.Infof("VNC password: %s", info.NoVNC.Password)
		}
	}
	return nil
}

// resolveVNCSettings resolves explicit or "auto" VNC geometry and scale
// settings from the host display. Auto geometry uses the host's pixel
// resolution; auto scale picks 2x on 4K/HiDPI displays and 1x otherwise.
func (a *App) resolveVNCSettings(configuredGeometry string, configuredScale int) (string, int) {
	geometry := strings.TrimSpace(configuredGeometry)
	autoGeometry := geometry == "" || strings.EqualFold(geometry, config.AutoVNCGeometry)
	autoScale := configuredScale == config.AutoVNCScale
	if !autoGeometry && !autoScale {
		return geometry, configuredScale
	}
	detect := a.detectDisplay
	if detect == nil {
		detect = display.Detect
	}
	info, err := detect()
	if err != nil {
		if autoGeometry {
			geometry = config.FallbackVNCGeometry
		}
		if autoScale {
			configuredScale = config.FallbackVNCScale
		}
		a.UI.Warnf("Could not detect host display resolution for VNC auto settings: %v; using %s and %dx scale.", err, geometry, configuredScale)
		return geometry, configuredScale
	}
	if autoGeometry {
		detected := fmt.Sprintf("%dx%d", info.Width, info.Height)
		if _, _, err := config.ParseVNCGeometry(detected); err != nil {
			a.UI.Warnf("Detected host display resolution %s is not usable for vnc_geometry (%v); using %s.", detected, err, config.FallbackVNCGeometry)
			geometry = config.FallbackVNCGeometry
		} else {
			geometry = detected
		}
	}
	if autoScale {
		configuredScale = info.DefaultScale()
	}
	return geometry, configuredScale
}

const (
	vncBaseCursorSize = 24
	vncCursorStep     = 8
)

// vncCursorSize returns the X cursor size for a desktop scale. HiDPI scales
// step one 8px cursor size smaller than pure multiplication to avoid an
// oversized cursor (40 instead of 48 at 2x).
func vncCursorSize(scale int) int {
	size := vncBaseCursorSize * scale
	if scale > 1 {
		size -= vncCursorStep
	}
	return size
}

// vncDesktopEnv returns the application scaling variables for a HiDPI NoVNC
// desktop. They are set on the container so shells opened by container exec
// see the same scaling as applications started from the desktop menu.
func vncDesktopEnv(scale int) []string {
	if scale <= 1 {
		return nil
	}
	dpiScale := strconv.FormatFloat(1/float64(scale), 'f', 4, 64)
	dpiScale = strings.TrimRight(strings.TrimRight(dpiScale, "0"), ".")
	return []string{
		"GDK_SCALE=" + strconv.Itoa(scale),
		"GDK_DPI_SCALE=" + dpiScale,
		"QT_SCALE_FACTOR=" + strconv.Itoa(scale),
		"XCURSOR_SIZE=" + strconv.Itoa(vncCursorSize(scale)),
	}
}

func isTunUnavailable(err error) bool {
	var cmdErr *docker.CommandError
	if errors.As(err, &cmdErr) {
		return strings.Contains(strings.ToLower(cmdErr.Detail()), "/dev/net/tun")
	}
	return false
}

func (a *App) execFailure(cname string, err error) error {
	var cmdErr *docker.CommandError
	if errors.As(err, &cmdErr) {
		var execErr *exec.ExitError
		if errors.As(cmdErr.Err, &execErr) {
			return &exitCodeError{code: execErr.ExitCode()}
		}
	}
	return dockerFailure(fmt.Sprintf("failed to exec into container '%s'", cname), err)
}

func nextLogName(logsDir string, now time.Time) string {
	base := "session-" + now.Format("20060102-150405")
	name := base + ".log"
	for i := 1; ; i++ {
		if _, err := os.Stat(filepath.Join(logsDir, name)); errors.Is(err, os.ErrNotExist) {
			return name
		}
		name = fmt.Sprintf("%s-%d.log", base, i)
	}
}

func (a *App) enterContainer(name string) error {
	if err := relik.ValidateName(name); err != nil {
		return err
	}
	shell, err := a.shellValue()
	if err != nil {
		return err
	}
	mounts, err := a.parseMounts()
	if err != nil {
		return err
	}
	client, err := a.client()
	if err != nil {
		return err
	}
	cname := relik.ContainerName(name)

	inspect, inspectErr := client.InspectContainer(cname)
	if inspectErr != nil {
		if client.ContainerExists(cname) {
			return dockerFailure(fmt.Sprintf("failed to inspect container '%s'", cname), inspectErr)
		}
		if err := a.createContainer(client, name, "", true, mounts, nil); err != nil {
			return err
		}
		a.UI.Successf("Created and started '%s'.", name)
		inspect, inspectErr = client.InspectContainer(cname)
		if inspectErr != nil {
			return dockerFailure(fmt.Sprintf("failed to inspect container '%s'", cname), inspectErr)
		}
	} else {
		a.warnMountsIgnored(name)
		if !inspect.State.Running {
			if err := client.StartContainer(cname); err != nil {
				return dockerFailure(fmt.Sprintf("failed to start container '%s'", cname), err)
			}
			if updated, err := client.InspectContainer(cname); err == nil {
				inspect = updated
			}
		}
	}
	a.notifyImageUpdate(inspect.Config.Image)
	// The container was created above; inspect data is only needed to
	// assemble the info file when a logging preference is being persisted.
	logging := a.logging
	if !a.loggingSet {
		if info, err := relik.ReadContainerInfo(relik.InfoPath(name)); err == nil {
			logging = info.Logging
		} else if v, ok := inspect.Config.Labels["relik.logging"]; ok {
			logging = v == "true"
		}
	}
	if a.loggingSet {
		a.persistContainerLogging(name, inspect, logging)
	}

	if logging {
		if !inspect.HasMount("/var/log/relik") {
			a.UI.Warnf("Container '%s' has no /var/log/relik mount; logging is unavailable. Recreate the container to enable logging.", name)
		} else {
			logsDir := relik.LogsDir(name)
			for _, m := range inspect.Mounts {
				if m.Destination == "/var/log/relik" && m.Source != "" {
					logsDir = m.Source
					break
				}
			}
			if err := os.MkdirAll(logsDir, 0o700); err != nil {
				return fmt.Errorf("create log directory '%s': %w", logsDir, err)
			}
			logName := nextLogName(logsDir, time.Now())
			hostPath := filepath.Join(logsDir, logName)
			remotePath := "/var/log/relik/" + logName
			a.UI.Infof("Logging session to %s", hostPath)
			if err := client.ExecInteractiveWithLog(cname, shell, remotePath, a.input(), a.UI.Out, a.UI.Err); err != nil {
				return a.execFailure(cname, err)
			}
			a.UI.Infof("Session log saved to %s", hostPath)
			return nil
		}
	}

	if err := client.ExecInteractive(cname, shell, a.input(), a.UI.Out, a.UI.Err); err != nil {
		return a.execFailure(cname, err)
	}
	return nil
}
