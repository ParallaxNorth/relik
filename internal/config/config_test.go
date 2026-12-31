package config

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ParallaxNorth/relik/internal/buildinfo"
)

func TestDefaultConfig(t *testing.T) {
	t.Setenv("RELIK_DATA_DIR", filepath.Join(t.TempDir(), "data"))
	cfg := Default()
	if cfg.Image != buildinfo.DefaultImage {
		t.Errorf("Image = %q, want %q", cfg.Image, buildinfo.DefaultImage)
	}
	if cfg.Logging {
		t.Error("Logging should default to false")
	}
	if cfg.VNC {
		t.Error("VNC should default to false")
	}
	if cfg.VNCGeometry != DefaultVNCGeometry {
		t.Errorf("VNCGeometry = %q, want %q", cfg.VNCGeometry, DefaultVNCGeometry)
	}
	if cfg.VNCScale != DefaultVNCScale {
		t.Errorf("VNCScale = %d, want %d", cfg.VNCScale, DefaultVNCScale)
	}
	if cfg.Timezone != "" {
		t.Errorf("Timezone = %q, want empty host default", cfg.Timezone)
	}
	if len(cfg.DefaultMounts) != 0 {
		t.Errorf("DefaultMounts = %q, want no default mounts", cfg.DefaultMounts)
	}
	if !cfg.Resources.Enabled {
		t.Error("Resources.Enabled should default to true")
	}
	wantDir := filepath.Join(os.Getenv("RELIK_DATA_DIR"), "resources")
	if cfg.ResourcesDir() != wantDir {
		t.Errorf("ResourcesDir() = %q, want %q", cfg.ResourcesDir(), wantDir)
	}
}

func TestConfigPathOverride(t *testing.T) {
	want := filepath.Join(t.TempDir(), "custom", "config.toml")
	t.Setenv("RELIK_CONFIG", want)
	if got := ConfigPath(); got != want {
		t.Errorf("ConfigPath() = %q, want %q", got, want)
	}
	if Exists() {
		t.Error("Exists() = true for a missing config file")
	}
}

func TestLoadFileAppliesDefaults(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "data")
	t.Setenv("RELIK_DATA_DIR", dataDir)

	path := filepath.Join(t.TempDir(), "relik.conf")
	content := "logging = true\n\n[resources]\nenabled = false\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile error: %v", err)
	}
	if cfg.Image != buildinfo.DefaultImage {
		t.Errorf("Image = %q, want default %q", cfg.Image, buildinfo.DefaultImage)
	}
	if !cfg.Logging {
		t.Error("Logging = false, want true")
	}
	if cfg.VNC {
		t.Error("VNC = true, want default false")
	}
	if cfg.Timezone != "" {
		t.Errorf("Timezone = %q, want empty host default", cfg.Timezone)
	}
	if cfg.Resources.Enabled {
		t.Error("Resources.Enabled = true, want false")
	}
	if cfg.ResourcesDir() != filepath.Join(dataDir, "resources") {
		t.Errorf("ResourcesDir() = %q, want default under data dir", cfg.ResourcesDir())
	}
}

func TestSaveFileRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "relik.conf")
	dir := filepath.Join(t.TempDir(), "resources")
	cfg := Config{
		Image:         "example/kali:custom",
		DefaultMounts: []string{"/tmp/ctf:/CTF:ro"},
		Logging:       true,
		VNC:           true,
		VNCGeometry:   "3840x2160",
		VNCScale:      2,
		Timezone:      "America/New_York",
		Resources: Resources{
			Enabled: true,
			Dir:     dir,
		},
	}
	if err := SaveFile(path, cfg); err != nil {
		t.Fatalf("SaveFile error: %v", err)
	}
	loaded, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile error: %v", err)
	}
	if loaded.Image != cfg.Image {
		t.Errorf("Image = %q, want %q", loaded.Image, cfg.Image)
	}
	if len(loaded.DefaultMounts) != 1 || loaded.DefaultMounts[0] != cfg.DefaultMounts[0] {
		t.Errorf("DefaultMounts = %q, want %q", loaded.DefaultMounts, cfg.DefaultMounts)
	}
	if loaded.Logging != cfg.Logging || loaded.VNC != cfg.VNC {
		t.Errorf("Logging/VNC = %t/%t, want %t/%t", loaded.Logging, loaded.VNC, cfg.Logging, cfg.VNC)
	}
	if loaded.VNCGeometry != cfg.VNCGeometry || loaded.VNCScale != cfg.VNCScale {
		t.Errorf("VNCGeometry/VNCScale = %q/%d, want %q/%d", loaded.VNCGeometry, loaded.VNCScale, cfg.VNCGeometry, cfg.VNCScale)
	}
	if loaded.Timezone != cfg.Timezone {
		t.Errorf("Timezone = %q, want %q", loaded.Timezone, cfg.Timezone)
	}
	if loaded.ResourcesDir() != cfg.ResourcesDir() {
		t.Errorf("ResourcesDir = %q, want %q", loaded.ResourcesDir(), cfg.ResourcesDir())
	}

	fi, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat config: %v", err)
	}
	if fi.Mode().Perm() != 0o644 {
		t.Errorf("config mode = %o, want 644", fi.Mode().Perm())
	}
}

func TestSaveFileRejectsInvalidConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "relik.conf")
	tests := []Config{
		{Image: ""},
		{Image: "img", DefaultMounts: []string{""}},
		{Image: "img", DefaultMounts: []string{"/tmp:relative"}},
		{Image: "img", DefaultMounts: []string{"/tmp:/"}},
		{Image: "img", Timezone: "Not/A_Real_Zone"},
		{Image: "img", VNCScale: -1},
		{Image: "img", VNCScale: MaxVNCScale + 1},
		{Image: "img", VNCGeometry: "1920"},
		{Image: "img", VNCGeometry: "1920x"},
		{Image: "img", VNCGeometry: "0x1080"},
		{Image: "img", VNCGeometry: "99999x1080"},
		{Image: "img", VNCGeometry: "widexhigh"},
	}
	for _, cfg := range tests {
		if err := SaveFile(path, cfg); err == nil {
			t.Errorf("SaveFile(%+v) succeeded, want validation error", cfg)
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("invalid config should not create a file, stat err = %v", err)
	}
}

func TestResourcesDirExpandsHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cfg := Config{Resources: Resources{Enabled: true, Dir: "~/my-tools"}}
	want := filepath.Join(home, "my-tools")
	if got := cfg.ResourcesDir(); got != want {
		t.Errorf("ResourcesDir() = %q, want %q", got, want)
	}
}

func TestRunWizard(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dataDir := filepath.Join(t.TempDir(), "data")
	t.Setenv("RELIK_DATA_DIR", dataDir)
	resourceDir := filepath.Join(t.TempDir(), "custom-resources")
	existingDir := filepath.Join(t.TempDir(), "existing")
	newMount := filepath.Join(t.TempDir(), "new-mount")

	current := Config{
		Image:         "example/base:latest",
		DefaultMounts: []string{existingDir + ":/existing"},
		Logging:       false,
		VNC:           true,
		VNCScale:      DefaultVNCScale,
		Timezone:      "Europe/Paris",
		Resources:     Resources{Enabled: true, Dir: resourceDir},
	}
	input := strings.Join([]string{
		"example/custom:latest", // image
		"America/New_York",      // timezone
		"y",                     // logging
		"n",                     // vnc
		"y",                     // resources
		resourceDir,             // resources dir
		"n",                     // do not keep existing mounts
		newMount,                // new default mount (bare host)
		"",                      // finish mounts
	}, "\n") + "\n"
	var out bytes.Buffer
	cfg, err := RunWizard(current, strings.NewReader(input), &out)
	if err != nil {
		t.Fatalf("RunWizard error: %v\noutput:\n%s", err, out.String())
	}
	if cfg.Image != "example/custom:latest" {
		t.Errorf("Image = %q", cfg.Image)
	}
	if !cfg.Logging || cfg.VNC {
		t.Errorf("Logging/VNC = %t/%t, want true/false", cfg.Logging, cfg.VNC)
	}
	if cfg.Timezone != "America/New_York" {
		t.Errorf("Timezone = %q, want America/New_York", cfg.Timezone)
	}
	if !cfg.Resources.Enabled || cfg.ResourcesDir() != resourceDir {
		t.Errorf("Resources = %+v", cfg.Resources)
	}
	if len(cfg.DefaultMounts) != 1 || cfg.DefaultMounts[0] != newMount {
		t.Errorf("DefaultMounts = %q, want [%s]", cfg.DefaultMounts, newMount)
	}
	if !strings.Contains(out.String(), "Using image: example/custom:latest") {
		t.Errorf("wizard output missing summary:\n%s", out.String())
	}
}

func TestRunWizardRejectsBadMountAndRetries(t *testing.T) {
	t.Setenv("RELIK_DATA_DIR", filepath.Join(t.TempDir(), "data"))
	input := strings.Join([]string{
		"",              // image default
		"",              // timezone default
		"",              // logging default
		"",              // vnc default
		"",              // resources default
		"",              // resources dir default
		"/tmp:relative", // invalid container path
		"/tmp:/CTF",     // valid mount
		"",              // finish
	}, "\n") + "\n"
	var out bytes.Buffer
	cfg, err := RunWizard(Default(), strings.NewReader(input), &out)
	if err != nil {
		t.Fatalf("RunWizard error: %v\noutput:\n%s", err, out.String())
	}
	if len(cfg.DefaultMounts) != 1 || cfg.DefaultMounts[0] != "/tmp:/CTF" {
		t.Errorf("DefaultMounts = %q, want [/tmp:/CTF]", cfg.DefaultMounts)
	}
	if !strings.Contains(out.String(), "invalid mount") {
		t.Errorf("expected invalid mount notice:\n%s", out.String())
	}
}

func TestRunWizardRejectsBadTimezoneAndRetries(t *testing.T) {
	t.Setenv("RELIK_DATA_DIR", filepath.Join(t.TempDir(), "data"))
	input := strings.Join([]string{
		"",           // image default
		"Not/A_Zone", // invalid timezone
		"UTC",        // valid timezone
		"",           // logging default
		"",           // vnc default
		"",           // resources default
		"",           // resources dir default
		"",           // finish mounts
	}, "\n") + "\n"
	var out bytes.Buffer
	cfg, err := RunWizard(Default(), strings.NewReader(input), &out)
	if err != nil {
		t.Fatalf("RunWizard error: %v\noutput:\n%s", err, out.String())
	}
	if cfg.Timezone != "UTC" {
		t.Errorf("Timezone = %q, want UTC", cfg.Timezone)
	}
	if !strings.Contains(out.String(), "invalid timezone") {
		t.Errorf("expected invalid timezone notice:\n%s", out.String())
	}
}

func TestIsNotExist(t *testing.T) {
	_, err := LoadFile(filepath.Join(t.TempDir(), "missing.conf"))
	if err == nil {
		t.Fatal("LoadFile missing file returned nil error")
	}
	if !IsNotExist(err) {
		t.Errorf("IsNotExist(%v) = false, want true", err)
	}
}
