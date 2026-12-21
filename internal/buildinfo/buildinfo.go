// Package buildinfo holds version and build metadata injected at build time.
package buildinfo

import "fmt"

var (
	// Version is the release version, injected via -ldflags.
	Version = "dev"
	// Commit is the git commit hash, injected via -ldflags.
	Commit = "none"
	// Date is the build date, injected via -ldflags.
	Date = "unknown"
	// DefaultImage is the Kali container image used for new containers.
	DefaultImage = "ghcr.io/parallaxnorth/relik:latest"
)

// Long returns a human-readable version string including build metadata.
func Long() string {
	return fmt.Sprintf("relik %s (commit %s, built %s)", Version, Commit, Date)
}
