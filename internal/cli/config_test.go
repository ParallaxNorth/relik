package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ParallaxNorth/relik/internal/config"
)

func TestConfigFreeCommandsDoNotCreateConfig(t *testing.T) {
	app, _, _ := newTestApp(t)
	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "version"})
	if err := root.Execute(); err != nil {
		t.Fatalf("version error: %v", err)
	}
	if _, err := os.Stat(config.ConfigPath()); !os.IsNotExist(err) {
		t.Fatalf("version created config file: stat err = %v", err)
	}
	resources := filepath.Join(os.Getenv("RELIK_DATA_DIR"), "resources")
	if _, err := os.Stat(resources); !os.IsNotExist(err) {
		t.Fatalf("version created resources dir: stat err = %v", err)
	}

	app, _, _ = newTestApp(t)
	var completionOut strings.Builder
	root = NewRootCmd(app)
	root.SetOut(&completionOut)
	root.SetArgs([]string{"--color", "never", "completion", "bash"})
	if err := root.Execute(); err != nil {
		t.Fatalf("completion error: %v", err)
	}
	if !strings.Contains(completionOut.String(), "complete") {
		t.Fatalf("completion produced unexpected output: %q", completionOut.String())
	}
	if _, err := os.Stat(config.ConfigPath()); !os.IsNotExist(err) {
		t.Fatalf("completion created config file: stat err = %v", err)
	}
}

func TestFirstRunNonInteractiveSavesDefaults(t *testing.T) {
	app, out, _ := newTestApp(t)
	interactive := false
	app.interactive = &interactive
	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "config"})
	if err := root.Execute(); err != nil {
		t.Fatalf("config error: %v", err)
	}
	if _, err := os.Stat(config.ConfigPath()); err != nil {
		t.Fatalf("config file not created: %v", err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load saved config: %v", err)
	}
	if cfg.Logging || cfg.VNC || cfg.Timezone != "" || !cfg.Resources.Enabled {
		t.Errorf("unexpected saved defaults: %+v", cfg)
	}
	if _, err := os.Stat(cfg.ResourcesDir()); err != nil {
		t.Fatalf("resources dir not created: %v", err)
	}
	if strings.Contains(out.String(), "first-run setup") {
		t.Errorf("non-interactive run should not show wizard: %q", out.String())
	}
	if !strings.Contains(out.String(), "Config file:") || !strings.Contains(out.String(), "Resources dir:") || !strings.Contains(out.String(), "Timezone:") {
		t.Errorf("config output missing fields:\n%s", out.String())
	}
}

func TestFirstRunInteractiveWizard(t *testing.T) {
	app, out, _ := newTestApp(t)
	customResources := filepath.Join(t.TempDir(), "my-resources")
	answers := strings.Join([]string{
		"example/custom:latest", // image
		"Europe/Berlin",         // timezone
		"y",                     // logging
		"n",                     // vnc
		"y",                     // resources enabled
		customResources,         // resources dir
		"",                      // no default mounts
	}, "\n") + "\n"
	app.stdin = strings.NewReader(answers)
	interactive := true
	app.interactive = &interactive

	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "config"})
	if err := root.Execute(); err != nil {
		t.Fatalf("config error: %v", err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load saved config: %v", err)
	}
	if cfg.Image != "example/custom:latest" || !cfg.Logging || cfg.VNC || cfg.Timezone != "Europe/Berlin" {
		t.Errorf("saved config = %+v", cfg)
	}
	if !cfg.Resources.Enabled || cfg.ResourcesDir() != customResources {
		t.Errorf("saved resources = %+v (dir %q)", cfg.Resources, cfg.ResourcesDir())
	}
	if _, err := os.Stat(customResources); err != nil {
		t.Fatalf("custom resources dir not created: %v", err)
	}
	if !strings.Contains(out.String(), "relik first-run setup") {
		t.Errorf("missing wizard heading:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "Saved configuration to "+config.ConfigPath()) {
		t.Errorf("missing save confirmation:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "Logging:") || !strings.Contains(out.String(), "VNC:") || !strings.Contains(out.String(), "Timezone:") {
		t.Errorf("missing config summary:\n%s", out.String())
	}
}

func TestConfigInit(t *testing.T) {
	app, out, _ := newTestApp(t)
	app.stdin = strings.NewReader("\n\n\n\n\n\n\n")
	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "config", "init"})
	if err := root.Execute(); err != nil {
		t.Fatalf("config init error: %v", err)
	}
	if _, err := os.Stat(config.ConfigPath()); err != nil {
		t.Fatalf("config file not created: %v", err)
	}
	if !strings.Contains(out.String(), "relik configuration helper") {
		t.Errorf("missing helper heading:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "Saved configuration to") {
		t.Errorf("missing save confirmation:\n%s", out.String())
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("RELIK_DATA_DIR"), "resources")); err != nil {
		t.Fatalf("resources dir not created: %v", err)
	}
}
