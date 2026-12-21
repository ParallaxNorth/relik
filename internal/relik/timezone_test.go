package relik

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateTimezone(t *testing.T) {
	for _, name := range []string{"UTC", "Etc/UTC", "America/New_York", "Europe/Berlin"} {
		if err := ValidateTimezone(name); err != nil {
			t.Errorf("ValidateTimezone(%q) error: %v", name, err)
		}
	}
	for _, name := range []string{"", "Not/A_Real_Zone", "Local", "../UTC"} {
		if err := ValidateTimezone(name); err == nil {
			t.Errorf("ValidateTimezone(%q) succeeded, want error", name)
		}
	}
}

func TestHostTimezoneHonorsTZ(t *testing.T) {
	t.Setenv("TZ", "Europe/Berlin")
	if got := HostTimezone(); got != "Europe/Berlin" {
		t.Errorf("HostTimezone() = %q, want Europe/Berlin", got)
	}
}

func TestResolveTimezoneOverride(t *testing.T) {
	t.Setenv("TZ", "Europe/Berlin")
	if got := ResolveTimezone("America/New_York"); got != "America/New_York" {
		t.Errorf("ResolveTimezone override = %q, want America/New_York", got)
	}
	if got := ResolveTimezone(""); got != "Europe/Berlin" {
		t.Errorf("ResolveTimezone host fallback = %q, want Europe/Berlin", got)
	}
}

func TestTimezoneFromLocaltimeSymlink(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "localtime")
	target := filepath.Join(dir, "zoneinfo", "America", "New_York")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatalf("mkdir zoneinfo: %v", err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	if got := timezoneFromLocaltime(link); got != "America/New_York" {
		t.Errorf("timezoneFromLocaltime() = %q, want America/New_York", got)
	}
}
