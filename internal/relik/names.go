// Package relik contains core domain helpers shared by the CLI.
package relik

import (
	"fmt"
	"regexp"
	"strings"
)

const (
	// Prefix is prepended to user-facing container names.
	Prefix = "relik-"
	// CloneRepo is the repository used for clone images.
	CloneRepo = "relik-clone"
	// DefaultName is used when no container name is given.
	DefaultName = "default"
)

var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

// ValidateName checks that a user-supplied container name is safe and valid.
func ValidateName(name string) error {
	if name == "" {
		return fmt.Errorf("container name cannot be empty")
	}
	if !validName.MatchString(name) {
		return fmt.Errorf("invalid name '%s' (use letters, digits, '_', '.', '-')", name)
	}
	if len(name) > 63 {
		return fmt.Errorf("name is too long (max 63 characters)")
	}
	return nil
}

// ContainerName returns the full docker container name for a short name.
func ContainerName(name string) string {
	return Prefix + name
}

// ShortName strips the relik prefix from a full container name.
func ShortName(full string) string {
	if len(full) >= len(Prefix) && full[:len(Prefix)] == Prefix {
		return full[len(Prefix):]
	}
	return full
}

// CloneImageRef returns the image reference for a clone of the given name.
func CloneImageRef(name string) string {
	return CloneRepo + ":" + name
}

// IsCloneImageRef reports whether an image reference points at a clone image.
func IsCloneImageRef(ref string) bool {
	return strings.HasPrefix(ref, CloneRepo+":") || strings.Contains(ref, "/"+CloneRepo+":")
}
