package relik

import (
	"path/filepath"
	"testing"
)

func TestParseMount(t *testing.T) {
	dir := t.TempDir()
	home := "/home/alice"

	tests := []struct {
		name       string
		spec       string
		wantHost   string
		wantTarget string
		wantMode   string
	}{
		{
			name:       "absolute host and target",
			spec:       dir + ":/CTF",
			wantHost:   dir,
			wantTarget: "/CTF",
		},
		{
			name:       "home shorthand",
			spec:       "~/Projects/CTF:/CTF",
			wantHost:   filepath.Join(home, "Projects", "CTF"),
			wantTarget: "/CTF",
		},
		{
			name:       "read only",
			spec:       dir + ":/data:ro",
			wantHost:   dir,
			wantTarget: "/data",
			wantMode:   "ro",
		},
		{
			name:       "bare host path",
			spec:       dir,
			wantHost:   dir,
			wantTarget: "/mnt/" + filepath.Base(dir),
		},
		{
			name:       "target cleaned",
			spec:       dir + ":/a/../b",
			wantHost:   dir,
			wantTarget: "/b",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseMount(tc.spec, home)
			if err != nil {
				t.Fatalf("ParseMount(%q) error: %v", tc.spec, err)
			}
			if got.Host != tc.wantHost {
				t.Errorf("Host = %q, want %q", got.Host, tc.wantHost)
			}
			if got.Target != tc.wantTarget {
				t.Errorf("Target = %q, want %q", got.Target, tc.wantTarget)
			}
			if got.Mode != tc.wantMode {
				t.Errorf("Mode = %q, want %q", got.Mode, tc.wantMode)
			}
		})
	}
}

func TestParseMountErrors(t *testing.T) {
	dir := t.TempDir()
	specs := []string{
		"",
		dir + ":",
		dir + ":relative",
		dir + ":/",
		dir + ":/x:rx",
		dir + ":/x:",
		dir + ":/a:b:c",
		":/CTF",
	}
	for _, spec := range specs {
		if _, err := ParseMount(spec, "/home/alice"); err == nil {
			t.Errorf("ParseMount(%q) succeeded, want error", spec)
		}
	}
}

func TestSplitMountSpecWindowsDrive(t *testing.T) {
	host, target, mode, err := splitMountSpec(`C:\Users\me\CTF:/CTF:ro`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if host != `C:\Users\me\CTF` || target != "/CTF" || mode != "ro" {
		t.Fatalf("got host=%q target=%q mode=%q", host, target, mode)
	}

	host, target, mode, err = splitMountSpec(`C:\Users\me\CTF`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if host != `C:\Users\me\CTF` || target != "" || mode != "" {
		t.Fatalf("got host=%q target=%q mode=%q", host, target, mode)
	}
}

func TestMountVolumeSpec(t *testing.T) {
	m := Mount{Host: "/host/dir", Target: "/CTF", Mode: "ro"}
	if got := m.VolumeSpec(); got != "/host/dir:/CTF:ro" {
		t.Fatalf("VolumeSpec() = %q", got)
	}
	m.Mode = ""
	if got := m.VolumeSpec(); got != "/host/dir:/CTF" {
		t.Fatalf("VolumeSpec() = %q", got)
	}
}
