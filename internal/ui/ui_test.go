package ui

import (
	"bytes"
	"strings"
	"testing"
)

func TestColorModes(t *testing.T) {
	var out, errOut bytes.Buffer
	u := New(&out, &errOut)

	if err := u.SetColorMode("never"); err != nil {
		t.Fatalf("SetColorMode(never): %v", err)
	}
	if got := u.Error("boom"); got != "boom" {
		t.Fatalf("Error with color disabled = %q", got)
	}

	if err := u.SetColorMode("always"); err != nil {
		t.Fatalf("SetColorMode(always): %v", err)
	}
	if got := u.Error("boom"); !strings.Contains(got, "\x1b[") {
		t.Fatalf("Error with color enabled = %q, expected ANSI escapes", got)
	}

	if err := u.SetColorMode("auto"); err != nil {
		t.Fatalf("SetColorMode(auto): %v", err)
	}
	if u.ColorEnabled() {
		t.Fatalf("color should be disabled for a non-terminal buffer")
	}

	if err := u.SetColorMode("bogus"); err == nil {
		t.Fatalf("SetColorMode(bogus) succeeded, want error")
	}
}

func TestWriters(t *testing.T) {
	var out, errOut bytes.Buffer
	u := New(&out, &errOut)
	_ = u.SetColorMode("never")

	u.Successf("done %s", "x")
	u.Warnf("careful")
	if out.String() != "done x\n" {
		t.Fatalf("stdout = %q", out.String())
	}
	if errOut.String() != "careful\n" {
		t.Fatalf("stderr = %q", errOut.String())
	}
}
