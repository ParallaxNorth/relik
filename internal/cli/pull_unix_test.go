//go:build !windows

package cli

import (
	"reflect"
	"strings"
	"testing"

	"github.com/ParallaxNorth/relik/internal/config"
)

func TestPullUsesConfiguredImage(t *testing.T) {
	client, paths := newFakeDocker(t, sampleInspect("", ""))
	cfg := config.Default()
	cfg.Resources.Enabled = false
	cfg.Image = "example/custom:latest"
	app, out, _ := newWorkflowApp(t, cfg, client)

	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "pull"})
	if err := root.Execute(); err != nil {
		t.Fatalf("pull error: %v", err)
	}
	got := readArgFile(t, paths.pullArgs)
	want := []string{"pull", "example/custom:latest"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("pull args = %q, want %q", got, want)
	}
	if !strings.Contains(out.String(), "Pulling image 'example/custom:latest'...") {
		t.Errorf("output missing pull start message:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "Pulled image 'example/custom:latest'.") {
		t.Errorf("output missing pull success message:\n%s", out.String())
	}
}

func TestPullExplicitImageOverridesConfigured(t *testing.T) {
	client, paths := newFakeDocker(t, sampleInspect("", ""))
	cfg := config.Default()
	cfg.Resources.Enabled = false
	app, _, _ := newWorkflowApp(t, cfg, client)

	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "pull", "registry.example/relik:test"})
	if err := root.Execute(); err != nil {
		t.Fatalf("pull error: %v", err)
	}
	got := readArgFile(t, paths.pullArgs)
	want := []string{"pull", "registry.example/relik:test"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("pull args = %q, want %q", got, want)
	}
}

func TestPullFailureReportsDetail(t *testing.T) {
	client, _ := newFakeDocker(t, sampleInspect("", ""))
	t.Setenv("FAKE_DOCKER_PULL_EXIT", "1")
	t.Setenv("FAKE_DOCKER_PULL_STDERR", "registry unavailable")
	cfg := config.Default()
	cfg.Resources.Enabled = false
	app, _, errOut := newWorkflowApp(t, cfg, client)

	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "pull"})
	err := root.Execute()
	if err == nil || !strings.Contains(err.Error(), "registry unavailable") {
		t.Fatalf("pull error = %v, want registry detail", err)
	}
	if !strings.Contains(errOut.String(), "registry unavailable") {
		t.Errorf("stderr missing registry detail:\n%s", errOut.String())
	}
}
