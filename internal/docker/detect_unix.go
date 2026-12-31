//go:build !windows

package docker

import "os"

func isRoot() bool {
	return os.Geteuid() == 0
}

func defaultRootless() bool {
	return !isRoot()
}

// rootlessUserNS maps the invoking host user to the image's non-root user
// (relik is UID/GID 1000). Podman keeps the plain "keep-id" spelling when the
// host user already uses those IDs.
func rootlessUserNS() string {
	if os.Geteuid() == 1000 && os.Getegid() == 1000 {
		return "keep-id"
	}
	return "keep-id:uid=1000,gid=1000"
}
