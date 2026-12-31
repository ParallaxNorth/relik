//go:build !windows

package cli

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ParallaxNorth/relik/internal/config"
)

func TestExecPassesOptionsAndCommand(t *testing.T) {
	client, paths := newFakeDocker(t, sampleInspect(filepath.Join(t.TempDir(), "logs"), filepath.Join(t.TempDir(), "resources")))
	cfg := config.Default()
	cfg.Resources.Enabled = false
	app, _, _ := newWorkflowApp(t, cfg, client)

	root := NewRootCmd(app)
	root.SetArgs([]string{
		"--color", "never",
		"exec", "work",
		"--workdir", "/home/relik",
		"--env", "FOO=bar",
		"-e", "BAZ=a=b",
		"--", "sh", "-c", "echo $FOO",
	})
	if err := root.Execute(); err != nil {
		t.Fatalf("exec error: %v", err)
	}
	got := readArgFile(t, paths.execArgs)
	want := []string{
		"exec", "-i",
		"--workdir", "/home/relik",
		"--env", "FOO=bar",
		"--env", "BAZ=a=b",
		"relik-work",
		"sh", "-c", "echo $FOO",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("exec args mismatch\ngot:  %q\nwant: %q", got, want)
	}
}

func TestExecStartsStoppedContainer(t *testing.T) {
	t.Setenv("FAKE_DOCKER_RUNNING", "false")
	client, paths := newFakeDocker(t, sampleInspect("", ""))
	cfg := config.Default()
	cfg.Resources.Enabled = false
	app, _, _ := newWorkflowApp(t, cfg, client)

	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "exec", "work", "--", "id"})
	if err := root.Execute(); err != nil {
		t.Fatalf("exec stopped container error: %v", err)
	}
	calls := strings.Join(readArgFile(t, paths.calls), "\n")
	if !strings.Contains(calls, "start relik-work") {
		t.Fatalf("exec did not start stopped container:\n%s", calls)
	}
	got := readArgFile(t, paths.execArgs)
	want := []string{"exec", "-i", "relik-work", "id"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("exec args = %q, want %q", got, want)
	}
}

func TestExecMissingContainerFails(t *testing.T) {
	t.Setenv("FAKE_DOCKER_MISSING", "1")
	client, _ := newFakeDocker(t, sampleInspect("", ""))
	cfg := config.Default()
	cfg.Resources.Enabled = false
	app, _, _ := newWorkflowApp(t, cfg, client)

	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "exec", "work", "--", "id"})
	err := root.Execute()
	if err == nil || !strings.Contains(err.Error(), "no such container: work") {
		t.Fatalf("exec missing container error = %v", err)
	}
}

func TestExecPropagatesExitCode(t *testing.T) {
	t.Setenv("FAKE_DOCKER_EXEC_EXIT", "7")
	client, _ := newFakeDocker(t, sampleInspect("", ""))
	cfg := config.Default()
	cfg.Resources.Enabled = false
	app, _, _ := newWorkflowApp(t, cfg, client)

	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "exec", "work", "--", "false"})
	err := root.Execute()
	var codeErr *exitCodeError
	if !errors.As(err, &codeErr) {
		t.Fatalf("exec error = %v (%T), want exitCodeError", err, err)
	}
	if codeErr.code != 7 {
		t.Fatalf("exit code = %d, want 7", codeErr.code)
	}
}
