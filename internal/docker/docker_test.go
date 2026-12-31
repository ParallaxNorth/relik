//go:build !windows

package docker

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ParallaxNorth/relik/internal/relik"
)

func writeFakeDocker(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	script := filepath.Join(dir, "fake-docker")
	if err := os.WriteFile(script, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatalf("write fake docker: %v", err)
	}
	return script
}

func TestCreateContainerArgs(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	t.Setenv("FAKE_DOCKER_ARGS", argsFile)
	script := writeFakeDocker(t, `printf '%s\n' "$@" > "$FAKE_DOCKER_ARGS"`+"\n")
	client := NewWithPrefix(script)

	err := client.CreateContainer(CreateOptions{
		Name:     "relik-test",
		Hostname: "test",
		Image:    "example/image:latest",
		Start:    true,
		Mounts: []relik.Mount{
			{Host: "/host/ctf", Target: "/CTF"},
			{Host: "/host/ro", Target: "/ro", Mode: "ro"},
		},
		ExtraLabels: []Label{
			{Key: "relik.clone", Value: "true"},
		},
	})
	if err != nil {
		t.Fatalf("CreateContainer error: %v", err)
	}

	data, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("read args: %v", err)
	}
	got := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	want := []string{
		"run", "-dit",
		"--name", "relik-test",
		"--label", "relik.managed=true",
		"--cap-add", "NET_ADMIN",
		"--device", "/dev/net/tun",
		"--init",
		"--hostname", "test",
		"--volume", "/host/ctf:/CTF",
		"--volume", "/host/ro:/ro:ro",
		"--label", "relik.clone=true",
		"example/image:latest",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("args mismatch\ngot:  %q\nwant: %q", got, want)
	}
}

func TestExecArgs(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	t.Setenv("FAKE_DOCKER_ARGS", argsFile)
	script := writeFakeDocker(t, `printf '%s\n' "$@" > "$FAKE_DOCKER_ARGS"`+"\n")
	client := NewWithPrefix(script)

	err := client.Exec("relik-work", []string{"sh", "-c", "echo hi"}, ExecOptions{
		Workdir: "/home/relik",
		Env:     []string{"FOO=bar", "BAZ=qux"},
	}, strings.NewReader(""), io.Discard, io.Discard)
	if err != nil {
		t.Fatalf("Exec error: %v", err)
	}
	data, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("read args: %v", err)
	}
	got := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	want := []string{
		"exec", "-i",
		"--workdir", "/home/relik",
		"--env", "FOO=bar",
		"--env", "BAZ=qux",
		"relik-work",
		"sh", "-c", "echo hi",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("args mismatch\ngot:  %q\nwant: %q", got, want)
	}
}

func TestExecTTYArgs(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	t.Setenv("FAKE_DOCKER_ARGS", argsFile)
	script := writeFakeDocker(t, `printf '%s\n' "$@" > "$FAKE_DOCKER_ARGS"`+"\n")
	client := NewWithPrefix(script)

	err := client.Exec("relik-work", []string{"id"}, ExecOptions{TTY: true}, strings.NewReader(""), io.Discard, io.Discard)
	if err != nil {
		t.Fatalf("Exec error: %v", err)
	}
	data, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("read args: %v", err)
	}
	got := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	want := []string{"exec", "-it", "--detach-keys", "ctrl-^", "relik-work", "id"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("args mismatch\ngot:  %q\nwant: %q", got, want)
	}
}

func TestExecStreamsIO(t *testing.T) {
	t.Setenv("FAKE_DOCKER_ARGS", filepath.Join(t.TempDir(), "args.txt"))
	script := writeFakeDocker(t, `cat
printf 'stderr-line\n' >&2
`)
	client := NewWithPrefix(script)

	var stdout, stderr bytes.Buffer
	err := client.Exec("relik-work", []string{"cat"}, ExecOptions{}, strings.NewReader("hello\n"), &stdout, &stderr)
	if err != nil {
		t.Fatalf("Exec error: %v", err)
	}
	if stdout.String() != "hello\n" {
		t.Errorf("stdout = %q, want %q", stdout.String(), "hello\n")
	}
	if stderr.String() != "stderr-line\n" {
		t.Errorf("stderr = %q, want %q", stderr.String(), "stderr-line\n")
	}
}

func TestCreateContainerStopped(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	t.Setenv("FAKE_DOCKER_ARGS", argsFile)
	script := writeFakeDocker(t, `printf '%s\n' "$@" > "$FAKE_DOCKER_ARGS"`+"\n")
	client := NewWithPrefix(script)

	err := client.CreateContainer(CreateOptions{
		Name:     "relik-copy",
		Hostname: "copy",
		Image:    "relik-clone:copy",
		Start:    false,
	})
	if err != nil {
		t.Fatalf("CreateContainer error: %v", err)
	}
	data, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("read args: %v", err)
	}
	if !strings.HasPrefix(string(data), "create\n-it\n") {
		t.Fatalf("unexpected args: %q", string(data))
	}
}

func TestListContainersParses(t *testing.T) {
	script := writeFakeDocker(t, `cat <<'EOF'
relik-default|ghcr.io/parallaxnorth/relik:latest|running|Up 2 hours|||2024-01-02 03:04:05 +0000 UTC
relik-work|relik-clone:work|exited|Exited (0) 1 hour ago|true|default|2024-02-03 04:05:06 +0000 UTC
EOF
`)
	client := NewWithPrefix(script)
	containers, err := client.ListContainers()
	if err != nil {
		t.Fatalf("ListContainers error: %v", err)
	}
	if len(containers) != 2 {
		t.Fatalf("got %d containers, want 2", len(containers))
	}
	if containers[0].FullName != "relik-default" || containers[0].CloneFlag != "" {
		t.Fatalf("first container = %+v", containers[0])
	}
	if containers[1].CloneFlag != "true" || containers[1].CloneSource != "default" {
		t.Fatalf("second container = %+v", containers[1])
	}
}

func TestCommandErrorDetail(t *testing.T) {
	script := writeFakeDocker(t, "echo 'daemon exploded' >&2\nexit 1\n")
	client := NewWithPrefix(script)
	err := client.StartContainer("relik-default")
	if err == nil {
		t.Fatal("expected error")
	}
	cmdErr, ok := err.(*CommandError)
	if !ok {
		t.Fatalf("error type = %T, want *CommandError", err)
	}
	if cmdErr.Detail() != "daemon exploded" {
		t.Fatalf("Detail = %q", cmdErr.Detail())
	}
}

func TestCreateContainerOptions(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	t.Setenv("FAKE_DOCKER_ARGS", argsFile)
	script := writeFakeDocker(t, `printf '%s\n' "$@" > "$FAKE_DOCKER_ARGS"`+"\n")
	client := NewWithPrefix(script)

	err := client.CreateContainer(CreateOptions{
		Name:        "relik-custom",
		Hostname:    "custom",
		Image:       "example/custom:latest",
		Start:       true,
		DisableTun:  true,
		ShmSize:     "1g",
		Ports:       []string{"127.0.0.1::6080"},
		Env:         []string{"RELIK_NOVNC=false", "RELIK_VNC_PASSWORD=abcdefgh"},
		ExtraLabels: []Label{{Key: "relik.novnc", Value: "false"}},
		Entrypoint:  "/bin/sleep",
		Command:     []string{"infinity"},
	})
	if err != nil {
		t.Fatalf("CreateContainer error: %v", err)
	}
	data, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("read args: %v", err)
	}
	got := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	want := []string{
		"run", "-dit",
		"--name", "relik-custom",
		"--label", "relik.managed=true",
		"--cap-add", "NET_ADMIN",
		"--init",
		"--shm-size", "1g",
		"--hostname", "custom",
		"--publish", "127.0.0.1::6080",
		"--env", "RELIK_NOVNC=false",
		"--env", "RELIK_VNC_PASSWORD=abcdefgh",
		"--entrypoint", "/bin/sleep",
		"--label", "relik.novnc=false",
		"example/custom:latest",
		"infinity",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("args mismatch\ngot:  %q\nwant: %q", got, want)
	}
}

func TestDetectPodmanRootlessWithoutSudo(t *testing.T) {
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "calls.txt")
	podman := filepath.Join(dir, "podman")
	body := `#!/bin/sh
printf '%s\n' "$*" >> "` + argsFile + `"
if [ "$1" = "info" ] && [ "$2" = "--format" ]; then
  echo "true"
  exit 0
fi
if [ "$1" = "info" ]; then
  printf 'host:\n  security:\n    rootless: true\n'
  exit 0
fi
exit 0
`
	if err := os.WriteFile(podman, []byte(body), 0o755); err != nil {
		t.Fatalf("write fake podman: %v", err)
	}
	sudo := filepath.Join(dir, "sudo")
	if err := os.WriteFile(sudo, []byte("#!/bin/sh\nexit 99\n"), 0o755); err != nil {
		t.Fatalf("write fake sudo: %v", err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("RELIK_CONTAINER_RUNTIME", "")

	client, err := Detect()
	if err != nil {
		t.Fatalf("Detect error: %v", err)
	}
	if client.Runtime() != RuntimePodman || !client.Rootless() {
		t.Fatalf("runtime = %q rootless = %t, want podman rootless", client.Runtime(), client.Rootless())
	}
	if len(client.prefix) != 1 || client.prefix[0] != podman {
		t.Fatalf("prefix = %q, want [%s]", client.prefix, podman)
	}
}

func TestDetectPodmanDoesNotFallBackToSudoOnPermissionDenied(t *testing.T) {
	dir := t.TempDir()
	podman := filepath.Join(dir, "podman")
	body := `#!/bin/sh
echo "permission denied" >&2
exit 1
`
	if err := os.WriteFile(podman, []byte(body), 0o755); err != nil {
		t.Fatalf("write fake podman: %v", err)
	}
	sudo := filepath.Join(dir, "sudo")
	if err := os.WriteFile(sudo, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("write fake sudo: %v", err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("RELIK_CONTAINER_RUNTIME", "podman")

	client, err := Detect()
	if err != nil {
		t.Fatalf("Detect error: %v", err)
	}
	if len(client.prefix) != 1 || client.prefix[0] != podman {
		t.Fatalf("prefix = %q, want direct podman invocation", client.prefix)
	}
	if !client.IsPodman() {
		t.Fatalf("runtime = %q, want podman", client.Runtime())
	}
}

func TestDetectDockerPreferredWhenBothInstalled(t *testing.T) {
	dir := t.TempDir()
	docker := filepath.Join(dir, "docker")
	if err := os.WriteFile(docker, []byte("#!/bin/sh\necho ok\n"), 0o755); err != nil {
		t.Fatalf("write fake docker: %v", err)
	}
	podman := filepath.Join(dir, "podman")
	if err := os.WriteFile(podman, []byte("#!/bin/sh\necho true\n"), 0o755); err != nil {
		t.Fatalf("write fake podman: %v", err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("RELIK_CONTAINER_RUNTIME", "")

	client, err := Detect()
	if err != nil {
		t.Fatalf("Detect error: %v", err)
	}
	if client.Runtime() != RuntimeDocker {
		t.Fatalf("runtime = %q, want docker", client.Runtime())
	}
}

func TestDetectPodmanShim(t *testing.T) {
	dir := t.TempDir()
	docker := filepath.Join(dir, "docker")
	body := `#!/bin/sh
if [ "$1" = "--version" ]; then echo "podman version 5.0.0"; exit 0; fi
if [ "$1" = "info" ] && [ "$2" = "--format" ]; then echo "true"; exit 0; fi
exit 0
`
	if err := os.WriteFile(docker, []byte(body), 0o755); err != nil {
		t.Fatalf("write fake docker shim: %v", err)
	}
	podman := filepath.Join(dir, "podman")
	if err := os.WriteFile(podman, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatalf("write fake podman: %v", err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("RELIK_CONTAINER_RUNTIME", "auto")

	client, err := Detect()
	if err != nil {
		t.Fatalf("Detect error: %v", err)
	}
	if client.Runtime() != RuntimePodman {
		t.Fatalf("runtime = %q, want podman", client.Runtime())
	}
}

func TestCreateContainerRootlessPodmanArgs(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	t.Setenv("FAKE_DOCKER_ARGS", argsFile)
	script := writeFakeDocker(t, `printf '%s\n' "$@" > "$FAKE_DOCKER_ARGS"`+"\n")
	client := NewPodmanWithPrefix(true, script)

	err := client.CreateContainer(CreateOptions{
		Name:     "relik-test",
		Hostname: "test",
		Image:    "example/image:latest",
		Start:    true,
	})
	if err != nil {
		t.Fatalf("CreateContainer error: %v", err)
	}
	data, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("read args: %v", err)
	}
	got := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	found := false
	for i := 0; i+1 < len(got); i++ {
		if got[i] == "--userns" && got[i+1] == rootlessUserNS() {
			found = true
		}
	}
	if !found {
		t.Fatalf("rootless podman args missing --userns %s: %q", rootlessUserNS(), got)
	}
}

func TestCreateContainerRootfulPodmanHasNoKeepID(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	t.Setenv("FAKE_DOCKER_ARGS", argsFile)
	script := writeFakeDocker(t, `printf '%s\n' "$@" > "$FAKE_DOCKER_ARGS"`+"\n")
	client := NewPodmanWithPrefix(false, script)

	if err := client.CreateContainer(CreateOptions{
		Name:     "relik-test",
		Hostname: "test",
		Image:    "example/image:latest",
		Start:    true,
	}); err != nil {
		t.Fatalf("CreateContainer error: %v", err)
	}
	data, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("read args: %v", err)
	}
	if strings.Contains(string(data), "keep-id") {
		t.Fatalf("rootful podman args unexpectedly contain keep-id: %q", string(data))
	}
}

func TestCloneImageRefPerRuntime(t *testing.T) {
	dockerClient := NewWithPrefix("fake-docker")
	if got := dockerClient.CloneImageRef("work"); got != "relik-clone:work" {
		t.Fatalf("docker clone ref = %q", got)
	}
	podmanClient := NewPodmanWithPrefix(true, "fake-podman")
	if got := podmanClient.CloneImageRef("work"); got != "localhost/relik-clone:work" {
		t.Fatalf("podman clone ref = %q", got)
	}
	if got := podmanClient.normalizeImageRef("relik-clone:work"); got != "localhost/relik-clone:work" {
		t.Fatalf("normalized clone ref = %q", got)
	}
}

func TestListContainersPodmanLabelFallback(t *testing.T) {
	script := writeFakeDocker(t, `if [ "$1" = "ps" ]; then
  case "$*" in
    *'.Label "relik'*) echo "template: can't evaluate field Label" >&2; exit 1 ;;
    *) echo 'relik-work|localhost/relik-clone:work|running|Up 2 minutes|relik.clone=true,relik.clone.source=default|2024-02-03 04:05:06 +0000 UTC' ; exit 0 ;;
  esac
fi
exit 0
`)
	client := NewPodmanWithPrefix(true, script)
	containers, err := client.ListContainers()
	if err != nil {
		t.Fatalf("ListContainers error: %v", err)
	}
	if len(containers) != 1 || containers[0].CloneFlag != "true" || containers[0].CloneSource != "default" {
		t.Fatalf("containers = %+v", containers)
	}
}

func TestParseRootlessInfo(t *testing.T) {
	out := "host:\n  security:\n    rootless: true\n"
	rootless, ok := parseRootlessInfo(out)
	if !ok || !rootless {
		t.Fatalf("parseRootlessInfo = %t/%t, want true/true", rootless, ok)
	}
	if _, ok := parseRootlessInfo("no field here"); ok {
		t.Fatal("parseRootlessInfo found missing field")
	}
}

func TestInspectHelpers(t *testing.T) {
	var inspect ContainerInspect
	inspect.Config.Env = []string{"FOO=bar", "RELIK_VNC_PASSWORD=secretpw"}
	inspect.NetworkSettings.Ports = map[string][]PortBinding{
		"6080/tcp": {{HostIP: "0.0.0.0", HostPort: "49152"}},
	}
	inspect.Mounts = []ContainerMount{
		{Source: "/host/logs", Destination: "/var/log/relik", Mode: "rw", RW: true},
		{Source: "/host/res", Destination: "/opt/relik/resources", Mode: "ro", RW: false},
	}
	if got := inspect.EnvValue("RELIK_VNC_PASSWORD"); got != "secretpw" {
		t.Errorf("EnvValue = %q, want secretpw", got)
	}
	if got := inspect.EnvValue("MISSING"); got != "" {
		t.Errorf("EnvValue missing = %q, want empty", got)
	}
	host, port, ok := inspect.PublishedPort("6080")
	if !ok || host != "127.0.0.1" || port != "49152" {
		t.Errorf("PublishedPort = %q/%q/%t, want 127.0.0.1/49152/true", host, port, ok)
	}
	if _, _, ok := inspect.PublishedPort("9999"); ok {
		t.Error("PublishedPort for unpublished port = true")
	}
	if !inspect.HasMount("/var/log/relik") || inspect.HasMount("/missing") {
		t.Error("HasMount returned wrong result")
	}
	if got := inspect.Mounts[0].VolumeSpec(); got != "/host/logs:/var/log/relik:rw" {
		t.Errorf("VolumeSpec rw = %q", got)
	}
	if got := inspect.Mounts[1].VolumeSpec(); got != "/host/res:/opt/relik/resources:ro" {
		t.Errorf("VolumeSpec ro = %q", got)
	}
}
