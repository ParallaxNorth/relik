package cli

import (
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/ParallaxNorth/relik/internal/config"
	"github.com/ParallaxNorth/relik/internal/relik"
	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"
)

func (a *App) input() io.Reader {
	if a.stdin != nil {
		return a.stdin
	}
	return os.Stdin
}

func (a *App) isInteractive() bool {
	if a.interactive != nil {
		return *a.interactive
	}
	in := a.input()
	f, ok := in.(*os.File)
	if !ok {
		return false
	}
	return isatty.IsTerminal(f.Fd()) || isatty.IsCygwinTerminal(f.Fd())
}

func isConfigCommand(cmd *cobra.Command) bool {
	for c := cmd; c != nil; c = c.Parent() {
		if c.Name() == "config" {
			return true
		}
	}
	return false
}

func isConfigFreeCommand(cmd *cobra.Command) bool {
	for c := cmd; c != nil; c = c.Parent() {
		switch c.Name() {
		case "config", "completion":
			return true
		}
	}
	switch cmd.Name() {
	case "version", "help", "__complete", "__completeNoDesc":
		return true
	}
	return false
}

func ensureResourcesDir(cfg config.Config) error {
	if !cfg.Resources.Enabled {
		return nil
	}
	dir := cfg.ResourcesDir()
	if dir == "" {
		return fmt.Errorf("resources directory cannot be empty")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create resources directory '%s': %w", dir, err)
	}
	return nil
}

// ensureConfig loads the configuration file, running the first-run helper when
// the file does not exist yet.
func (a *App) ensureConfig() error {
	if a.configReady {
		return nil
	}
	cfg, err := config.Load()
	if err != nil {
		if !config.IsNotExist(err) {
			return err
		}
		cfg = config.Default()
		interactive := a.isInteractive()
		if interactive {
			fmt.Fprintln(a.UI.Out, a.UI.Accent("relik first-run setup"))
			cfg, err = config.RunWizard(cfg, a.input(), a.UI.Out)
			if err != nil {
				return err
			}
		}
		cfg = config.Normalize(cfg)
		if err := config.Save(cfg); err != nil {
			return err
		}
		if interactive {
			a.UI.Successf("Saved configuration to %s", config.ConfigPath())
		}
	}
	if err := ensureResourcesDir(cfg); err != nil {
		return err
	}
	a.cfg = cfg
	a.configReady = true
	return nil
}

func (a *App) printConfig() {
	cfg := a.cfg
	label := func(s string) string {
		return a.UI.Accent(fmt.Sprintf("%-18s", s))
	}
	a.UI.Printf("%s%s", label("Config file:"), config.ConfigPath())
	a.UI.Printf("%s%s", label("Data dir:"), relik.DataDir())
	a.UI.Printf("%s%s", label("Image:"), cfg.Image)
	tz := cfg.Timezone
	if tz == "" {
		if host := relik.HostTimezone(); host != "" {
			tz = host + " (host default)"
		} else {
			tz = "(host default)"
		}
	}
	a.UI.Printf("%s%s", label("Timezone:"), tz)
	a.UI.Printf("%s%t", label("VNC:"), cfg.VNC)
	a.UI.Printf("%s%s", label("VNC geometry:"), cfg.VNCGeometry)
	scale := "auto"
	if cfg.VNCScale > 0 {
		scale = strconv.Itoa(cfg.VNCScale)
	}
	a.UI.Printf("%s%s", label("VNC scale:"), scale)
	a.UI.Printf("%s%t", label("Logging:"), cfg.Logging)
	a.UI.Printf("%s%t", label("Resources:"), cfg.Resources.Enabled)
	if cfg.Resources.Enabled {
		a.UI.Printf("%s%s", label("Resources dir:"), cfg.ResourcesDir())
	}
	if len(cfg.DefaultMounts) == 0 {
		a.UI.Printf("%s%s", label("Default mounts:"), "(none)")
	} else {
		a.UI.Printf("%s%s", label("Default mounts:"), joinStrings(cfg.DefaultMounts, ", "))
	}
}

func joinStrings(items []string, sep string) string {
	out := ""
	for i, item := range items {
		if i > 0 {
			out += sep
		}
		out += item
	}
	return out
}

func newConfigCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Show or initialize relik configuration",
		Args:  atMostArgs(0, "relik config"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := app.ensureConfig(); err != nil {
				return err
			}
			app.printConfig()
			return nil
		},
	}

	var force bool
	initCmd := &cobra.Command{
		Use:   "init",
		Short: "Run the interactive configuration helper",
		Args:  atMostArgs(0, "relik config init"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if config.Exists() && !force {
				if err := app.ensureConfig(); err != nil {
					return err
				}
				app.printConfig()
				app.UI.Infof("Configuration already exists at %s.", config.ConfigPath())
				app.UI.Infof("Use 'relik config init --force' to overwrite it.")
				return nil
			}
			cfg := config.Default()
			if config.Exists() {
				if loaded, err := config.Load(); err == nil {
					cfg = loaded
				} else if !force {
					return err
				}
			}
			fmt.Fprintln(app.UI.Out, app.UI.Accent("relik configuration helper"))
			var err error
			cfg, err = config.RunWizard(cfg, app.input(), app.UI.Out)
			if err != nil {
				return err
			}
			cfg = config.Normalize(cfg)
			if err := config.Save(cfg); err != nil {
				return err
			}
			if err := ensureResourcesDir(cfg); err != nil {
				return err
			}
			app.cfg = cfg
			app.configReady = true
			app.UI.Successf("Saved configuration to %s", config.ConfigPath())
			return nil
		},
	}
	initCmd.Flags().BoolVarP(&force, "force", "f", false, "overwrite an existing configuration")

	showCmd := &cobra.Command{
		Use:   "show",
		Short: "Show the current configuration",
		Args:  atMostArgs(0, "relik config show"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := app.ensureConfig(); err != nil {
				return err
			}
			app.printConfig()
			return nil
		},
	}
	cmd.AddCommand(initCmd, showCmd)
	return cmd
}
