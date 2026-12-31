//go:build windows

package docker

func isRoot() bool {
	return false
}

func defaultRootless() bool {
	return false
}

func rootlessUserNS() string {
	return "keep-id"
}
