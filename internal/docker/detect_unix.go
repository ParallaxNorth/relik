//go:build !windows

package docker

import "os"

func isRoot() bool {
	return os.Geteuid() == 0
}
