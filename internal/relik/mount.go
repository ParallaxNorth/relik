package relik

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Mount describes a bind mount from the host into a container.
type Mount struct {
	Host   string // absolute host path
	Target string // absolute path inside the container
	Mode   string // "", "ro", or "rw"
}

// VolumeSpec returns the docker --volume argument for this mount.
func (m Mount) VolumeSpec() string {
	spec := m.Host + ":" + m.Target
	if m.Mode != "" {
		spec += ":" + m.Mode
	}
	return spec
}

// ParseMount parses a mount specification of the form
// HOST:CONTAINER[:MODE]. A bare HOST is mounted at /mnt/<basename>.
func ParseMount(spec, homeDir string) (Mount, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return Mount{}, fmt.Errorf("mount specification cannot be empty")
	}

	host, target, mode, err := splitMountSpec(spec)
	if err != nil {
		return Mount{}, err
	}

	host = expandHome(host, homeDir)
	absHost, err := filepath.Abs(host)
	if err != nil {
		return Mount{}, fmt.Errorf("invalid mount host path '%s': %w", host, err)
	}

	if target == "" {
		base := filepath.Base(absHost)
		if base == "" || base == "." || base == string(filepath.Separator) {
			return Mount{}, fmt.Errorf("cannot derive a container path from '%s'; use HOST:CONTAINER", spec)
		}
		target = path.Join("/mnt", base)
	}
	if !path.IsAbs(target) || !strings.HasPrefix(target, "/") {
		return Mount{}, fmt.Errorf("mount container path '%s' must be an absolute path", target)
	}
	target = path.Clean(target)
	if target == "/" {
		return Mount{}, fmt.Errorf("refusing to mount over container root '/'")
	}

	switch mode {
	case "", "ro", "rw":
	default:
		return Mount{}, fmt.Errorf("invalid mount mode '%s' (use 'ro' or 'rw')", mode)
	}

	return Mount{
		Host:   absHost,
		Target: target,
		Mode:   mode,
	}, nil
}

// splitMountSpec splits HOST[:TARGET[:MODE]], taking Windows drive letters
// such as C:\path into account.
func splitMountSpec(spec string) (host, target, mode string, err error) {
	// Determine where the host path ends when the spec starts with a Windows
	// drive prefix (e.g. C:\dir or C:/dir).
	start := 0
	if len(spec) >= 3 && isASCIIAlpha(spec[0]) && spec[1] == ':' &&
		(spec[2] == '\\' || spec[2] == '/') {
		start = 2
	}

	rest := spec[start:]
	parts := strings.Split(rest, ":")
	switch len(parts) {
	case 1:
		host = parts[0]
	case 2:
		host = parts[0]
		target = parts[1]
	case 3:
		host = parts[0]
		target = parts[1]
		mode = parts[2]
	default:
		return "", "", "", fmt.Errorf("invalid mount specification '%s' (use HOST:CONTAINER[:MODE])", spec)
	}

	// Re-attach the drive prefix we stripped above.
	if start == 2 {
		host = spec[:2] + host
	}
	if host == "" {
		return "", "", "", fmt.Errorf("invalid mount specification '%s': host path is empty", spec)
	}
	if target == "" && len(parts) > 1 {
		return "", "", "", fmt.Errorf("invalid mount specification '%s': container path is empty", spec)
	}
	if len(parts) == 3 && mode == "" {
		return "", "", "", fmt.Errorf("invalid mount specification '%s': mode is empty", spec)
	}
	return host, target, mode, nil
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// ExpandHome expands a leading ~ in p using the current user's home directory.
func ExpandHome(p string) string {
	if p != "~" && !strings.HasPrefix(p, "~/") && !strings.HasPrefix(p, `~\`) {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	return expandHome(p, home)
}

func expandHome(p, homeDir string) string {
	if p != "~" && !strings.HasPrefix(p, "~/") && !strings.HasPrefix(p, `~\`) {
		return p
	}
	if homeDir == "" {
		if h, err := os.UserHomeDir(); err == nil {
			homeDir = h
		}
	}
	if homeDir == "" {
		return p
	}
	if p == "~" {
		return homeDir
	}
	return filepath.Join(homeDir, p[2:])
}
