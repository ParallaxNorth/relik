package cli

import (
	"errors"
	"strings"
	"testing"
)

func TestImageDigestSet(t *testing.T) {
	set := imageDigestSet([]string{
		"ghcr.io/parallaxnorth/relik@sha256:ABC",
		"docker.io/library/app@sha256:def",
		"sha256:123",
		"not-a-digest",
		"",
	})
	for _, want := range []string{"sha256:abc", "sha256:def", "sha256:123"} {
		if _, ok := set[want]; !ok {
			t.Errorf("digest set missing %q: %v", want, set)
		}
	}
	if len(set) != 3 {
		t.Errorf("digest set = %v, want 3 entries", set)
	}
}

func TestNotifyImageUpdateWarnsOnce(t *testing.T) {
	app, _, errOut := newTestApp(t)
	calls := 0
	app.checkImageUpdate = func(ref string) (bool, error) {
		calls++
		return ref == "ghcr.io/example/app:latest", nil
	}
	app.notifyImageUpdate("ghcr.io/example/app:latest", "ghcr.io/example/app:latest", "")
	if calls != 1 {
		t.Fatalf("update checks = %d, want 1", calls)
	}
	want := "New image available for 'ghcr.io/example/app:latest'. Run 'relik pull ghcr.io/example/app:latest' to update."
	if !strings.Contains(errOut.String(), want) {
		t.Fatalf("stderr = %q, want %q", errOut.String(), want)
	}
}

func TestNotifyImageUpdateIgnoresErrors(t *testing.T) {
	app, _, errOut := newTestApp(t)
	app.checkImageUpdate = func(string) (bool, error) {
		return false, errors.New("registry unavailable")
	}
	app.notifyImageUpdate("ghcr.io/example/app:latest")
	if strings.Contains(errOut.String(), "New image available") {
		t.Fatalf("unexpected notification: %q", errOut.String())
	}
}

func TestNotifyImageUpdateDisabledByEnvironment(t *testing.T) {
	t.Setenv("RELIK_NO_UPDATE_CHECK", "1")
	app, _, errOut := newTestApp(t)
	calls := 0
	app.checkImageUpdate = func(string) (bool, error) {
		calls++
		return true, nil
	}
	app.notifyImageUpdate("ghcr.io/example/app:latest")
	if calls != 0 {
		t.Fatalf("update checks = %d, want 0", calls)
	}
	if errOut.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", errOut.String())
	}
}
