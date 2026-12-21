package relik

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// DataHome returns the per-user data directory root. XDG_DATA_HOME is
// honored on Linux; platform conventions are used elsewhere.
func DataHome() string {
	if v := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); v != "" {
		return ExpandHome(v)
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "."
	}
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support")
	case "windows":
		if v := os.Getenv("LOCALAPPDATA"); v != "" {
			return v
		}
		return filepath.Join(home, "AppData", "Local")
	default:
		return filepath.Join(home, ".local", "share")
	}
}

// DataDir returns relik's per-user data directory. RELIK_DATA_DIR can
// override the platform default with the full relik data directory path.
func DataDir() string {
	if v := strings.TrimSpace(os.Getenv("RELIK_DATA_DIR")); v != "" {
		v = ExpandHome(v)
		if abs, err := filepath.Abs(v); err == nil {
			return abs
		}
		return v
	}
	return filepath.Join(DataHome(), "relik")
}

// DefaultResourcesDir returns the default directory for user-provided
// binaries and scripts that are mounted into new containers.
func DefaultResourcesDir() string {
	return filepath.Join(DataDir(), "resources")
}

// BoxDir returns the per-container directory holding info and logs.
func BoxDir(name string) string {
	return filepath.Join(DataDir(), name)
}

// LogsDir returns the host directory where session logs for a container live.
func LogsDir(name string) string {
	return filepath.Join(BoxDir(name), "logs")
}

// InfoPath returns the path of the container info file.
func InfoPath(name string) string {
	return filepath.Join(BoxDir(name), "info.json")
}
