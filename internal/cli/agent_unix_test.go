//go:build !windows

package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ParallaxNorth/relik/internal/agent"
	"github.com/ParallaxNorth/relik/internal/config"
	"github.com/ParallaxNorth/relik/internal/docker"
)

type agentFakePaths struct {
	dir          string
	fixture      string
	state        string
	runArgs      string
	execArgs     string
	calls        string
	importFile   string
	installedBin string
}

const agentFakeDockerScript = `#!/bin/sh
if [ -n "${FAKE_DOCKER_CALLS:-}" ]; then printf '%s\n' "$*" >> "$FAKE_DOCKER_CALLS"; fi
if [ "$1" = "container" ] && [ "$2" = "inspect" ]; then
  if [ -n "${FAKE_DOCKER_MISSING:-}" ] && [ ! -f "$FAKE_DOCKER_STATE" ]; then
    echo "Error response from daemon: No such container" >&2
    exit 1
  fi
  if [ "$3" = "-f" ]; then
    case "$4" in
      "{{.Id}}") echo "sha256:abc123"; exit 0 ;;
      "{{.State.Running}}") echo "${FAKE_DOCKER_RUNNING:-true}"; exit 0 ;;
      *) echo ""; exit 0 ;;
    esac
  fi
  cat "$FAKE_DOCKER_FIXTURE"
  exit 0
fi
if [ "$1" = "image" ] && [ "$2" = "inspect" ]; then
  case "$4" in
    *relik.image*) echo "true" ;;
    *) echo "sha256:image123" ;;
  esac
  exit 0
fi
if [ "$1" = "run" ]; then
  printf '%s\n' "$@" > "$FAKE_DOCKER_RUN_ARGS"
  : > "$FAKE_DOCKER_STATE"
  exit 0
fi
if [ "$1" = "start" ] || [ "$1" = "stop" ] || [ "$1" = "rm" ] || [ "$1" = "create" ]; then
  exit 0
fi
if [ "$1" = "exec" ]; then
  printf '%s\n' "$@" > "$FAKE_DOCKER_EXEC_ARGS"
  all="$*"
  case "$all" in
    *"auth list --format json"*)
      printf '%s' "${FAKE_DOCKER_AUTH_LIST:-[]}"
      exit 0
      ;;
    *"auth import"*)
      if [ -n "${FAKE_DOCKER_IMPORT_FILE:-}" ]; then cat > "$FAKE_DOCKER_IMPORT_FILE"; fi
      exit 0
      ;;
    *"uname -m"*)
      printf '%s\n' "${FAKE_DOCKER_UNAME:-x86_64}"
      exit 0
      ;;
    *"command -v opencode"*)
      printf '%s' "${FAKE_DOCKER_OPENCODE_PATH:-}"
      exit 0
      ;;
    *"chmod 0755"*)
      if [ -n "${FAKE_DOCKER_INSTALLED_BIN:-}" ]; then cat > "$FAKE_DOCKER_INSTALLED_BIN"; fi
      printf '%s\n' "${FAKE_DOCKER_HOME:-/home/relik}/.local/bin/opencode"
      exit 0
      ;;
  esac
  exit 0
fi
echo "fake docker: unexpected command: $*" >&2
exit 99
`

func newAgentFakeDocker(t *testing.T, inspect docker.ContainerInspect) (*docker.Client, agentFakePaths) {
	t.Helper()
	dir := t.TempDir()
	paths := agentFakePaths{
		dir:          dir,
		fixture:      filepath.Join(dir, "inspect.json"),
		state:        filepath.Join(dir, "created"),
		runArgs:      filepath.Join(dir, "run-args.txt"),
		execArgs:     filepath.Join(dir, "exec-args.txt"),
		calls:        filepath.Join(dir, "calls.txt"),
		importFile:   filepath.Join(dir, "imported.json"),
		installedBin: filepath.Join(dir, "installed-opencode"),
	}
	data, err := json.Marshal([]docker.ContainerInspect{inspect})
	if err != nil {
		t.Fatalf("marshal inspect fixture: %v", err)
	}
	if err := os.WriteFile(paths.fixture, data, 0o644); err != nil {
		t.Fatalf("write inspect fixture: %v", err)
	}
	script := filepath.Join(dir, "fake-docker")
	if err := os.WriteFile(script, []byte(agentFakeDockerScript), 0o755); err != nil {
		t.Fatalf("write fake docker: %v", err)
	}
	t.Setenv("FAKE_DOCKER_FIXTURE", paths.fixture)
	t.Setenv("FAKE_DOCKER_STATE", paths.state)
	t.Setenv("FAKE_DOCKER_RUN_ARGS", paths.runArgs)
	t.Setenv("FAKE_DOCKER_EXEC_ARGS", paths.execArgs)
	t.Setenv("FAKE_DOCKER_CALLS", paths.calls)
	t.Setenv("FAKE_DOCKER_IMPORT_FILE", paths.importFile)
	t.Setenv("FAKE_DOCKER_INSTALLED_BIN", paths.installedBin)
	t.Setenv("FAKE_DOCKER_OPENCODE_PATH", "/home/relik/.local/bin/opencode")
	t.Setenv("FAKE_DOCKER_AUTH_LIST", `[{"id":"opencode","connections":[{"id":"cred"}]}]`)
	return docker.NewWithPrefix(script), paths
}

func TestAgentOpenCodeLaunchesExistingContainer(t *testing.T) {
	client, paths := newAgentFakeDocker(t, sampleInspect("", ""))
	cfg := config.Default()
	cfg.Resources.Enabled = false
	app, _, _ := newWorkflowApp(t, cfg, client)
	exported := false
	app.exportOpenCodeAuth = func() ([]byte, bool, error) {
		exported = true
		return []byte(`[{"provider":"test"}]`), true, nil
	}

	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "agent", "opencode", "work", "--", "--continue"})
	if err := root.Execute(); err != nil {
		t.Fatalf("agent opencode error: %v", err)
	}
	got := readArgFile(t, paths.execArgs)
	want := []string{"exec", "-i", "relik-work", "/home/relik/.local/bin/opencode", "--continue"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("exec args = %q, want %q", got, want)
	}
	if exported {
		t.Error("exported host credentials even though container already has credentials")
	}
	calls := strings.Join(readArgFile(t, paths.calls), "\n")
	if strings.Contains(calls, "auth import") {
		t.Errorf("unexpected auth import:\n%s", calls)
	}
}

func TestAgentOpenCodeInstallsAndImportsCredentials(t *testing.T) {
	client, paths := newAgentFakeDocker(t, sampleInspect("", ""))
	cfg := config.Default()
	cfg.Resources.Enabled = false
	app, out, errOut := newWorkflowApp(t, cfg, client)
	t.Setenv("FAKE_DOCKER_OPENCODE_PATH", "")
	t.Setenv("FAKE_DOCKER_AUTH_LIST", "[]")

	cachePath := agent.OpenCodeBinaryPath(os.Getenv("RELIK_DATA_DIR"), "x64")
	if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err != nil {
		t.Fatalf("mkdir cache: %v", err)
	}
	const cachedBinary = "#!/bin/sh\necho fake-opencode\n"
	if err := os.WriteFile(cachePath, []byte(cachedBinary), 0o755); err != nil {
		t.Fatalf("write cached binary: %v", err)
	}
	app.exportOpenCodeAuth = func() ([]byte, bool, error) {
		return []byte(`[{"id":"host","token":"secret-token"}]`), true, nil
	}

	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "agent", "opencode", "work"})
	if err := root.Execute(); err != nil {
		t.Fatalf("agent opencode error: %v", err)
	}
	installed, err := os.ReadFile(paths.installedBin)
	if err != nil {
		t.Fatalf("read installed binary: %v", err)
	}
	if string(installed) != cachedBinary {
		t.Fatalf("installed binary = %q, want cached binary", string(installed))
	}
	imported, err := os.ReadFile(paths.importFile)
	if err != nil {
		t.Fatalf("read imported credentials: %v", err)
	}
	if string(imported) != `[{"id":"host","token":"secret-token"}]` {
		t.Fatalf("imported credentials = %q", string(imported))
	}
	got := readArgFile(t, paths.execArgs)
	want := []string{"exec", "-i", "relik-work", "/home/relik/.local/bin/opencode"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("exec args = %q, want %q", got, want)
	}
	combined := out.String() + errOut.String()
	if !strings.Contains(combined, "Imported OpenCode credentials from the host.") {
		t.Errorf("output missing import confirmation:\n%s", combined)
	}
	if strings.Contains(combined, "secret-token") {
		t.Errorf("output leaked credential:\n%s", combined)
	}
}

func TestAgentOpenCodeSyncAuthForce(t *testing.T) {
	client, paths := newAgentFakeDocker(t, sampleInspect("", ""))
	cfg := config.Default()
	cfg.Resources.Enabled = false
	app, _, _ := newWorkflowApp(t, cfg, client)
	app.exportOpenCodeAuth = func() ([]byte, bool, error) {
		return []byte(`[{"id":"forced"}]`), true, nil
	}

	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "agent", "opencode", "work", "--sync-auth"})
	if err := root.Execute(); err != nil {
		t.Fatalf("agent opencode --sync-auth error: %v", err)
	}
	imported, err := os.ReadFile(paths.importFile)
	if err != nil {
		t.Fatalf("read imported credentials: %v", err)
	}
	if string(imported) != `[{"id":"forced"}]` {
		t.Fatalf("imported credentials = %q", string(imported))
	}
}

func TestAgentOpenCodeCreatesContainer(t *testing.T) {
	client, paths := newAgentFakeDocker(t, sampleInspect("", ""))
	t.Setenv("FAKE_DOCKER_MISSING", "1")
	cfg := config.Default()
	cfg.Resources.Enabled = false
	app, out, _ := newWorkflowApp(t, cfg, client)

	root := NewRootCmd(app)
	root.SetArgs([]string{"--color", "never", "agent", "opencode", "work", "--workdir", "/workspace"})
	if err := root.Execute(); err != nil {
		t.Fatalf("agent opencode create error: %v", err)
	}
	runArgs := strings.Join(readArgFile(t, paths.runArgs), "\n")
	if !strings.Contains(runArgs, "--name\nrelik-work") {
		t.Errorf("run args missing container name:\n%s", runArgs)
	}
	if !strings.Contains(out.String(), "Created and started 'work'.") {
		t.Errorf("missing creation message:\n%s", out.String())
	}
	got := readArgFile(t, paths.execArgs)
	want := []string{"exec", "-i", "--workdir", "/workspace", "relik-work", "/home/relik/.local/bin/opencode"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("exec args = %q, want %q", got, want)
	}
}

func TestContainerWorkdirForHostCwd(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	parent := filepath.Dir(cwd)
	inspect := docker.ContainerInspect{
		Mounts: []docker.ContainerMount{
			{Source: parent, Destination: "/workspace"},
			{Source: "/unrelated", Destination: "/other"},
		},
	}
	want := "/workspace/" + filepath.Base(cwd)
	if got := containerWorkdirForHostCwd(inspect); got != want {
		t.Errorf("workdir = %q, want %q", got, want)
	}
	inspect.Mounts = []docker.ContainerMount{
		{Source: filepath.Join(cwd, "child"), Destination: "/child"},
	}
	if got := containerWorkdirForHostCwd(inspect); got != "" {
		t.Errorf("workdir = %q, want empty for unmatched cwd", got)
	}
}
