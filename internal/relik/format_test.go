package relik

import "testing"

func TestHumanSize(t *testing.T) {
	tests := []struct {
		in   int64
		want string
	}{
		{0, "0B"},
		{999, "999B"},
		{1024, "1.0KiB"},
		{10 * 1024, "10KiB"},
		{1048576, "1.0MiB"},
		{123456789, "118MiB"},
		{-1, "?"},
	}
	for _, tc := range tests {
		if got := HumanSize(tc.in); got != tc.want {
			t.Errorf("HumanSize(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFormatCreated(t *testing.T) {
	if got := FormatCreated("2024-01-02T03:04:05.123456789Z"); got != "2024-01-02 03:04:05" {
		t.Errorf("FormatCreated T = %q", got)
	}
	if got := FormatCreated("2024-01-02 03:04:05 +0000 UTC"); got != "2024-01-02 03:04:05" {
		t.Errorf("FormatCreated space = %q", got)
	}
	if got := FormatCreated("short"); got != "short" {
		t.Errorf("FormatCreated short = %q", got)
	}
}
