package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ParallaxNorth/relik/internal/config"
	"github.com/ParallaxNorth/relik/internal/ui"
)

func newTestApp(t *testing.T) (*App, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	t.Setenv("RELIK_CONFIG", filepath.Join(t.TempDir(), "relik.conf"))
	t.Setenv("RELIK_DATA_DIR", filepath.Join(t.TempDir(), "data"))
	var out, errOut bytes.Buffer
	app := &App{UI: ui.New(&out, &errOut), stdin: strings.NewReader("")}
	app.checkImageUpdate = func(string) (bool, error) { return false, nil }
	return app, &out, &errOut
}

func TestVersionCommand(t *testing.T) {
	app, out, _ := newTestApp(t)
	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "version"})
	if err := root.Execute(); err != nil {
		t.Fatalf("version error: %v", err)
	}
	if !strings.Contains(out.String(), "relik ") || !strings.Contains(out.String(), "Default image:") {
		t.Fatalf("unexpected version output: %q", out.String())
	}
}

func TestRootNoArgsShowsHelp(t *testing.T) {
	app, out, _ := newTestApp(t)
	root := NewRootCmd(app)
	root.SetOut(out)
	root.SetArgs([]string{})
	if err := root.Execute(); err != nil {
		t.Fatalf("root help error: %v", err)
	}
	got := out.String()
	for _, want := range []string{"Usage:", "Available Commands:", "shell"} {
		if !strings.Contains(got, want) {
			t.Errorf("help output missing %q:\n%s", want, got)
		}
	}
	if _, err := os.Stat(config.ConfigPath()); !os.IsNotExist(err) {
		t.Fatalf("root help should not create config file, stat err = %v", err)
	}
}

func TestVNCCursorSize(t *testing.T) {
	for _, tc := range []struct {
		scale int
		want  int
	}{
		{1, 24},
		{2, 40},
		{3, 64},
		{4, 88},
	} {
		if got := vncCursorSize(tc.scale); got != tc.want {
			t.Errorf("vncCursorSize(%d) = %d, want %d", tc.scale, got, tc.want)
		}
	}
}

func TestUsageErrors(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"clone", "one"}, "usage: relik clone <container> <new_container>"},
		{[]string{"list", "extra"}, "usage: relik list"},
		{[]string{"image"}, "usage: relik image <list|rm|prune> ..."},
		{[]string{"image", "bogus"}, "unknown image command 'bogus'"},
		{[]string{"a", "b"}, "too many arguments"},
		{[]string{"rm", "bad name"}, "invalid name 'bad name'"},
		{[]string{"--shell", "fish", "enter", "work"}, "invalid shell 'fish'"},
		{[]string{"--mount", "/tmp:relative", "enter", "work"}, "must be an absolute path"},
		{[]string{"--mount", "/tmp:/", "enter", "work"}, "refusing to mount over container root"},
		{[]string{"--mount", "/tmp:relative", "work"}, "must be an absolute path"},
		{[]string{"rmi", "bad/name"}, "not a relik clone image"},
		{[]string{"exec"}, "usage: relik exec <NAME> [--] <COMMAND...>"},
		{[]string{"exec", "work"}, "usage: relik exec <NAME> [--] <COMMAND...>"},
		{[]string{"exec", "bad name", "--", "true"}, "invalid name 'bad name'"},
		{[]string{"exec", "work", "--workdir", "relative", "--", "true"}, "must be an absolute container path"},
		{[]string{"exec", "work", "--env", "NOVALUE", "--", "true"}, "expected KEY=VALUE"},
		{[]string{"exec", "work", "--env", "=value", "--", "true"}, "expected KEY=VALUE"},
		{[]string{"agent"}, "usage: relik agent <opencode> [NAME] [-- ARGS...]"},
		{[]string{"agent", "bogus"}, "unknown agent 'bogus' (available: opencode)"},
		{[]string{"agent", "opencode", "a", "b"}, "usage: relik agent opencode [NAME] [-- ARGS...]"},
		{[]string{"agent", "opencode", "bad name"}, "invalid name 'bad name'"},
		{[]string{"agent", "opencode", "work", "--workdir", "relative"}, "must be an absolute container path"},
		{[]string{"pull", "one", "two"}, "usage: relik pull [IMAGE]"},
	}
	for _, tc := range tests {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			app, _, _ := newTestApp(t)
			root := NewRootCmd(app)
			root.SetArgs(append([]string{"--color", "never"}, tc.args...))
			err := root.Execute()
			if err == nil {
				t.Fatalf("expected error containing %q", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.want)
			}
		})
	}
}

func TestMountFlagParsing(t *testing.T) {
	app, _, _ := newTestApp(t)
	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "--mount", "/tmp:/CTF:ro", "-v", "/var:/var", "version"})
	if err := root.Execute(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	mounts, err := app.parseMounts()
	if err != nil {
		t.Fatalf("parseMounts error: %v", err)
	}
	if len(mounts) != 2 {
		t.Fatalf("got %d mounts, want 2", len(mounts))
	}
	if mounts[0].Target != "/CTF" || mounts[0].Mode != "ro" {
		t.Fatalf("first mount = %+v", mounts[0])
	}
	if mounts[1].Target != "/var" {
		t.Fatalf("second mount = %+v", mounts[1])
	}
}
