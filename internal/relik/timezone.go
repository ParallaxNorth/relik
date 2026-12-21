package relik

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	_ "time/tzdata"
)

// ValidateTimezone checks that name is a valid IANA timezone name such as
// "UTC" or "America/New_York".
func ValidateTimezone(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("timezone cannot be empty")
	}
	if name == "Local" {
		return fmt.Errorf("invalid timezone 'Local' (use an IANA name like UTC or America/New_York)")
	}
	if _, err := time.LoadLocation(name); err != nil {
		return fmt.Errorf("invalid timezone '%s' (use an IANA name like UTC or America/New_York)", name)
	}
	return nil
}

// ResolveTimezone returns the configured timezone override when set, or the
// host's timezone otherwise. It returns an empty string if neither is known.
func ResolveTimezone(override string) string {
	if tz := strings.TrimSpace(override); tz != "" {
		return tz
	}
	return HostTimezone()
}

// HostTimezone detects the host's IANA timezone name from the TZ environment
// variable, /etc/localtime, or /etc/timezone. It returns an empty string when
// the host timezone cannot be determined.
func HostTimezone() string {
	if tz := strings.TrimSpace(os.Getenv("TZ")); tz != "" {
		tz = strings.TrimPrefix(tz, ":")
		if ValidateTimezone(tz) == nil {
			return tz
		}
	}
	if tz := timezoneFromLocaltime("/etc/localtime"); tz != "" {
		return tz
	}
	if data, err := os.ReadFile("/etc/timezone"); err == nil {
		tz := strings.TrimSpace(strings.SplitN(string(data), "\n", 2)[0])
		if ValidateTimezone(tz) == nil {
			return tz
		}
	}
	if loc := time.Now().Location(); loc != nil {
		name := loc.String()
		if name != "" && name != "Local" && ValidateTimezone(name) == nil {
			return name
		}
	}
	return ""
}

func timezoneFromLocaltime(path string) string {
	target, err := os.Readlink(path)
	if err != nil {
		return ""
	}
	target = filepath.ToSlash(target)
	const marker = "zoneinfo/"
	idx := strings.LastIndex(target, marker)
	if idx < 0 {
		return ""
	}
	tz := strings.TrimPrefix(target[idx+len(marker):], "/")
	if ValidateTimezone(tz) != nil {
		return ""
	}
	return tz
}
