package relik

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// NoVNCInfo describes the NoVNC web desktop endpoint of a container.
type NoVNCInfo struct {
	Enabled  bool   `json:"enabled"`
	Host     string `json:"host,omitempty"`
	Port     string `json:"port,omitempty"`
	URL      string `json:"url,omitempty"`
	Password string `json:"password,omitempty"`
}

// ContainerInfo is the metadata persisted to the host for each container.
// It is written to ~/.local/share/relik/<name>/info.json with owner-only
// permissions because it contains the container's VNC password.
type ContainerInfo struct {
	Name         string    `json:"name"`
	Container    string    `json:"container"`
	Image        string    `json:"image,omitempty"`
	Hostname     string    `json:"hostname,omitempty"`
	CreatedAt    string    `json:"created_at,omitempty"`
	Logging      bool      `json:"logging"`
	NoVNC        NoVNCInfo `json:"novnc"`
	LogsDir      string    `json:"logs_dir,omitempty"`
	ResourcesDir string    `json:"resources_dir,omitempty"`
	Mounts       []string  `json:"mounts,omitempty"`
}

// NoVNCURL returns the browser URL for a host binding and published NoVNC
// port. An empty host (or a wildcard binding) is shown as 127.0.0.1.
func NoVNCURL(host, port string) string {
	port = strings.TrimSpace(port)
	if port == "" {
		return ""
	}
	host = strings.TrimSpace(host)
	if host == "" || host == "0.0.0.0" || host == "::" || host == "[::]" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + "/vnc.html?autoconnect=true&resize=scale&path=websockify"
}

// ReadContainerInfo reads a persisted container info file.
func ReadContainerInfo(path string) (ContainerInfo, error) {
	var info ContainerInfo
	data, err := os.ReadFile(path)
	if err != nil {
		return info, err
	}
	if err := json.Unmarshal(data, &info); err != nil {
		return info, fmt.Errorf("parse container info '%s': %w", path, err)
	}
	return info, nil
}

// WriteContainerInfo atomically writes info to path with owner-only
// permissions, creating the parent directory with owner-only permissions.
func WriteContainerInfo(path string, info ContainerInfo) error {
	if info.CreatedAt == "" {
		info.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if info.Container == "" && info.Name != "" {
		info.Container = ContainerName(info.Name)
	}
	if info.LogsDir == "" && info.Name != "" {
		info.LogsDir = LogsDir(info.Name)
	}
	data, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return fmt.Errorf("encode container info: %w", err)
	}
	data = append(data, '\n')

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create container data directory '%s': %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".info-*.json")
	if err != nil {
		return fmt.Errorf("create temporary info file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		tmp.Close()
		os.Remove(tmpName)
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("chmod temporary info file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write temporary info file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("close temporary info file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("write container info '%s': %w", path, err)
	}
	return nil
}

// RemoveContainerInfo removes a container info file, ignoring a missing file.
func RemoveContainerInfo(path string) error {
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
