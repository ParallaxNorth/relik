//go:build !windows

package cli

import (
	"strings"
	"testing"

	"github.com/ParallaxNorth/relik/internal/config"
)

func TestInfoNotifiesNewImageAvailable(t *testing.T) {
	client, _ := newFakeDocker(t, sampleInspect("", ""))
	cfg := config.Default()
	cfg.Resources.Enabled = false
	app, out, errOut := newWorkflowApp(t, cfg, client)
	app.checkImageUpdate = func(ref string) (bool, error) {
		if ref != "ghcr.io/parallaxnorth/relik:latest" {
			t.Errorf("checked unexpected image %q", ref)
		}
		return true, nil
	}

	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "info", "work"})
	if err := root.Execute(); err != nil {
		t.Fatalf("info error: %v", err)
	}
	if !strings.Contains(out.String(), "relik-work") || !strings.Contains(out.String(), "Image:") {
		t.Errorf("info output missing container details:\n%s", out.String())
	}
	want := "New image available for 'ghcr.io/parallaxnorth/relik:latest'. Run 'relik pull ghcr.io/parallaxnorth/relik:latest' to update."
	if !strings.Contains(errOut.String(), want) {
		t.Errorf("stderr = %q, want %q", errOut.String(), want)
	}
}

func TestListNotifiesNewImageAvailable(t *testing.T) {
	client, _ := newFakeDocker(t, sampleInspect("", ""))
	t.Setenv("FAKE_DOCKER_PS_OUTPUT", "relik-work|ghcr.io/parallaxnorth/relik:latest|running|Up 2 hours|||2024-01-02 03:04:05 +0000 UTC")
	cfg := config.Default()
	cfg.Resources.Enabled = false
	app, out, errOut := newWorkflowApp(t, cfg, client)
	app.checkImageUpdate = func(ref string) (bool, error) {
		return ref == "ghcr.io/parallaxnorth/relik:latest", nil
	}

	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "list"})
	if err := root.Execute(); err != nil {
		t.Fatalf("list error: %v", err)
	}
	if !strings.Contains(out.String(), "work") || !strings.Contains(out.String(), "ghcr.io/parallaxnorth/relik:latest") {
		t.Errorf("list output missing container:\n%s", out.String())
	}
	if !strings.Contains(errOut.String(), "New image available for 'ghcr.io/parallaxnorth/relik:latest'.") {
		t.Errorf("stderr missing update notification:\n%s", errOut.String())
	}
}

func TestListNoNotificationWhenCheckFails(t *testing.T) {
	client, _ := newFakeDocker(t, sampleInspect("", ""))
	t.Setenv("FAKE_DOCKER_PS_OUTPUT", "relik-work|ghcr.io/parallaxnorth/relik:latest|running|Up 2 hours|||2024-01-02 03:04:05 +0000 UTC")
	cfg := config.Default()
	cfg.Resources.Enabled = false
	app, _, errOut := newWorkflowApp(t, cfg, client)
	app.checkImageUpdate = func(string) (bool, error) {
		return false, errRegistryUnavailable
	}

	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "list"})
	if err := root.Execute(); err != nil {
		t.Fatalf("list error: %v", err)
	}
	if strings.Contains(errOut.String(), "New image available") {
		t.Errorf("unexpected update notification:\n%s", errOut.String())
	}
}

var errRegistryUnavailable = &registryCheckError{}

type registryCheckError struct{}

func (*registryCheckError) Error() string { return "registry unavailable" }
