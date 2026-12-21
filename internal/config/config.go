// Package config loads, saves, and validates relik user configuration.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/ParallaxNorth/relik/internal/buildinfo"
	"github.com/ParallaxNorth/relik/internal/relik"
)

// Resources controls mounting a host directory of user binaries and scripts
// into newly created containers.
type Resources struct {
	Enabled bool   `toml:"enabled"`
	Dir     string `toml:"dir"`
}

// Config is the user configuration stored in ~/.config/relik/relik.conf.
type Config struct {
	Image         string    `toml:"image"`
	DefaultMounts []string  `toml:"default_mounts"`
	Logging       bool      `toml:"logging"`
	VNC           bool      `toml:"vnc"`
	Timezone      string    `toml:"timezone"`
	Resources     Resources `toml:"resources"`
}

// Default returns the default configuration.
func Default() Config {
	return Config{
		Image: buildinfo.DefaultImage,
		VNC:   false,
		Resources: Resources{
			Enabled: true,
			Dir:     relik.DefaultResourcesDir(),
		},
	}
}

// ConfigPath returns the configuration file path. RELIK_CONFIG overrides
// the standard per-user config directory location.
func ConfigPath() string {
	if p := strings.TrimSpace(os.Getenv("RELIK_CONFIG")); p != "" {
		p = relik.ExpandHome(p)
		if abs, err := filepath.Abs(p); err == nil {
			return abs
		}
		return p
	}
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "relik", "relik.conf")
}

// Exists reports whether a configuration file exists at ConfigPath.
func Exists() bool {
	fi, err := os.Stat(ConfigPath())
	return err == nil && !fi.IsDir()
}

// Load reads the configuration from ConfigPath. A missing file returns an
// error wrapping os.ErrNotExist; callers that want defaults should check
// Exists first.
func Load() (Config, error) {
	return LoadFile(ConfigPath())
}

// LoadFile reads the configuration from path. Fields absent from the file
// take their default values.
func LoadFile(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("read config '%s': %w", path, err)
	}
	if _, err := toml.Decode(string(data), &cfg); err != nil {
		return cfg, fmt.Errorf("parse config '%s': %w", path, err)
	}
	cfg = Normalize(cfg)
	if err := Validate(cfg); err != nil {
		return cfg, fmt.Errorf("invalid config '%s': %w", path, err)
	}
	return cfg, nil
}

// Normalize trims user input and fills in the default resources directory.
func Normalize(cfg Config) Config {
	cfg.Image = strings.TrimSpace(cfg.Image)
	cfg.Timezone = strings.TrimSpace(cfg.Timezone)
	for i, spec := range cfg.DefaultMounts {
		cfg.DefaultMounts[i] = strings.TrimSpace(spec)
	}
	cfg.Resources.Dir = strings.TrimSpace(cfg.Resources.Dir)
	if cfg.Resources.Dir == "" {
		cfg.Resources.Dir = relik.DefaultResourcesDir()
	}
	return cfg
}

// Validate checks that the configuration is usable.
func Validate(cfg Config) error {
	if strings.TrimSpace(cfg.Image) == "" {
		return fmt.Errorf("image cannot be empty")
	}
	if cfg.Resources.Enabled && cfg.ResourcesDir() == "" {
		return fmt.Errorf("resources.dir cannot be empty when resources are enabled")
	}
	if cfg.Timezone != "" {
		if err := relik.ValidateTimezone(cfg.Timezone); err != nil {
			return fmt.Errorf("timezone: %w", err)
		}
	}
	home, _ := os.UserHomeDir()
	for i, spec := range cfg.DefaultMounts {
		if strings.TrimSpace(spec) == "" {
			return fmt.Errorf("default_mounts[%d] cannot be empty", i)
		}
		if _, err := relik.ParseMount(spec, home); err != nil {
			return fmt.Errorf("default_mounts[%d]: %w", i, err)
		}
	}
	return nil
}

// ResourcesDir returns the expanded absolute resources directory path.
func (c Config) ResourcesDir() string {
	dir := relik.ExpandHome(strings.TrimSpace(c.Resources.Dir))
	if dir == "" {
		return ""
	}
	if abs, err := filepath.Abs(dir); err == nil {
		return abs
	}
	return dir
}

// Marshal renders the configuration as TOML with a short header.
func Marshal(cfg Config) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("# relik configuration\n")
	buf.WriteString("# Edit this file or run 'relik config init' to change these settings.\n\n")
	if err := toml.NewEncoder(&buf).Encode(cfg); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Save validates and atomically writes the configuration to ConfigPath.
func Save(cfg Config) error {
	return SaveFile(ConfigPath(), cfg)
}

// SaveFile validates and atomically writes the configuration to path.
func SaveFile(path string, cfg Config) error {
	cfg = Normalize(cfg)
	if err := Validate(cfg); err != nil {
		return err
	}
	data, err := Marshal(cfg)
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create config directory '%s': %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".relik.conf-*")
	if err != nil {
		return fmt.Errorf("create temporary config: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		tmp.Close()
		os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write config: %w", err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		cleanup()
		return fmt.Errorf("chmod config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("close config: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("save config '%s': %w", path, err)
	}
	return nil
}

// IsNotExist reports whether err indicates that no configuration file exists.
func IsNotExist(err error) bool {
	return errors.Is(err, os.ErrNotExist)
}
