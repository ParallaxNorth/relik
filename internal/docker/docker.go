// Package docker wraps the docker CLI for relik.
package docker

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/ParallaxNorth/relik/internal/relik"
)

// ErrNotFound is returned when the docker CLI is not installed.
var ErrNotFound = errors.New("docker CLI not found in PATH; install Docker from https://docs.docker.com/get-docker/")

// CommandError describes a failed docker command.
type CommandError struct {
	Args   []string
	Err    error
	Stderr string
}

func (e *CommandError) Error() string {
	if msg := strings.TrimSpace(e.Stderr); msg != "" {
		return msg
	}
	if e.Err != nil {
		return fmt.Sprintf("docker %s failed: %v", strings.Join(e.Args, " "), e.Err)
	}
	return fmt.Sprintf("docker %s failed", strings.Join(e.Args, " "))
}

// Unwrap returns the underlying process error.
func (e *CommandError) Unwrap() error { return e.Err }

// Detail returns the docker stderr message, if any.
func (e *CommandError) Detail() string {
	if msg := strings.TrimSpace(e.Stderr); msg != "" {
		return msg
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return ""
}

// Client runs docker commands, automatically using sudo when needed on Linux.
type Client struct {
	prefix []string
}

// Detect locates the docker CLI and chooses whether sudo is needed.
func Detect() (*Client, error) {
	dockerPath, err := exec.LookPath("docker")
	if err != nil {
		return nil, ErrNotFound
	}

	// On Linux, users not in the docker group need sudo. Only fall back to
	// sudo when the probe specifically reports a permission problem so that
	// daemon/socket errors are not hidden behind polkit prompts.
	if runtime.GOOS == "linux" && !isRoot() {
		cmd := exec.Command(dockerPath, "info")
		out, infoErr := cmd.CombinedOutput()
		if infoErr != nil && strings.Contains(strings.ToLower(string(out)), "permission denied") {
			if sudoPath, lookErr := exec.LookPath("sudo"); lookErr == nil {
				return &Client{prefix: []string{sudoPath, dockerPath}}, nil
			}
		}
	}

	return &Client{prefix: []string{dockerPath}}, nil
}

// NewWithPrefix creates a client with an explicit command prefix (for tests).
func NewWithPrefix(prefix ...string) *Client {
	return &Client{prefix: append([]string(nil), prefix...)}
}

func (c *Client) execCmd(args ...string) *exec.Cmd {
	full := make([]string, 0, len(c.prefix)+len(args))
	full = append(full, c.prefix...)
	full = append(full, args...)
	return exec.Command(full[0], full[1:]...)
}

func (c *Client) output(args ...string) (string, error) {
	cmd := c.execCmd(args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", &CommandError{Args: args, Err: err, Stderr: stderr.String()}
	}
	return strings.TrimRight(stdout.String(), "\r\n"), nil
}

func (c *Client) outputAllowFail(args ...string) string {
	out, err := c.output(args...)
	if err != nil {
		return ""
	}
	return out
}

// ContainerExists reports whether a container with the given name exists.
func (c *Client) ContainerExists(name string) bool {
	_, err := c.output("container", "inspect", "-f", "{{.Id}}", name)
	return err == nil
}

// ContainerRunning reports whether the named container is running.
func (c *Client) ContainerRunning(name string) bool {
	out, err := c.output("container", "inspect", "-f", "{{.State.Running}}", name)
	return err == nil && out == "true"
}

// ImageExists reports whether an image reference is present locally.
func (c *Client) ImageExists(ref string) bool {
	_, err := c.output("image", "inspect", "-f", "{{.Id}}", ref)
	return err == nil
}

// ImageInspectField returns a formatted field from image inspect, or an
// empty string on error.
func (c *Client) ImageInspectField(id, format string) string {
	return c.outputAllowFail("image", "inspect", "-f", format, id)
}

// ImageIsRelik reports whether the image carries the relik.image label,
// meaning it ships the relik entrypoint and NoVNC startup script.
func (c *Client) ImageIsRelik(ref string) bool {
	return c.ImageInspectField(ref, `{{index .Config.Labels "relik.image"}}`) == "true"
}

// ImageSize returns the image size in bytes.
func (c *Client) ImageSize(id string) (int64, bool) {
	out := c.ImageInspectField(id, "{{.Size}}")
	n, err := strconv.ParseInt(strings.TrimSpace(out), 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

// ImageRepoTags returns the repository tags attached to an image.
func (c *Client) ImageRepoTags(id string) []string {
	raw := c.ImageInspectField(id, "{{range .RepoTags}}{{.}}|{{end}}")
	if raw == "" {
		return nil
	}
	var tags []string
	for _, tag := range strings.Split(raw, "|") {
		if tag != "" {
			tags = append(tags, tag)
		}
	}
	return tags
}

// PullImage pulls an image, streaming progress to the given writers.
func (c *Client) PullImage(ref string, stdout, stderr io.Writer) error {
	args := []string{"pull", ref}
	cmd := c.execCmd(args...)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return &CommandError{Args: args, Err: err}
	}
	return nil
}

// Label is a container/image label key/value pair.
type Label struct {
	Key   string
	Value string
}

// CreateOptions configures container creation.
type CreateOptions struct {
	Name        string // full container name (relik-NAME)
	Hostname    string // short name used as hostname
	Image       string
	Start       bool
	Mounts      []relik.Mount
	ExtraLabels []Label
	Env         []string
	Ports       []string // published ports, e.g. 127.0.0.1::6080
	// Entrypoint overrides the image entrypoint when non-empty. An empty
	// Entrypoint keeps the image's entrypoint.
	Entrypoint string
	// Command is appended after the image reference.
	Command []string
	// DisableTun omits /dev/net/tun, for hosts that cannot provide it.
	DisableTun bool
	// ShmSize sets --shm-size when non-empty, e.g. "1g" for browsers.
	ShmSize string
}

// CreateContainer creates (and optionally starts) a container.
func (c *Client) CreateContainer(opts CreateOptions) error {
	var args []string
	if opts.Start {
		args = append(args, "run", "-dit")
	} else {
		args = append(args, "create", "-it")
	}
	args = append(args,
		"--name", opts.Name,
		"--label", "relik.managed=true",
		"--cap-add", "NET_ADMIN",
	)
	if !opts.DisableTun {
		args = append(args, "--device", "/dev/net/tun")
	}
	args = append(args, "--init")
	if opts.ShmSize != "" {
		args = append(args, "--shm-size", opts.ShmSize)
	}
	args = append(args, "--hostname", opts.Hostname)
	for _, port := range opts.Ports {
		args = append(args, "--publish", port)
	}
	for _, env := range opts.Env {
		args = append(args, "--env", env)
	}
	for _, m := range opts.Mounts {
		args = append(args, "--volume", m.VolumeSpec())
	}
	if opts.Entrypoint != "" {
		args = append(args, "--entrypoint", opts.Entrypoint)
	}
	for _, l := range opts.ExtraLabels {
		args = append(args, "--label", l.Key+"="+l.Value)
	}
	args = append(args, opts.Image)
	args = append(args, opts.Command...)
	_, err := c.output(args...)
	return err
}

// PortBinding is a published port binding from docker inspect.
type PortBinding struct {
	HostIP   string `json:"HostIp"`
	HostPort string `json:"HostPort"`
}

// ContainerMount is a mount entry from docker inspect.
type ContainerMount struct {
	Type        string `json:"Type"`
	Source      string `json:"Source"`
	Destination string `json:"Destination"`
	Mode        string `json:"Mode"`
	RW          bool   `json:"RW"`
}

// VolumeSpec renders the mount as HOST:TARGET[:MODE].
func (m ContainerMount) VolumeSpec() string {
	spec := m.Source + ":" + m.Destination
	mode := m.Mode
	if mode == "" && !m.RW {
		mode = "ro"
	}
	if mode != "" {
		spec += ":" + mode
	}
	return spec
}

// ContainerInspect is the subset of `docker container inspect` JSON used by
// relik.
type ContainerInspect struct {
	ID      string `json:"Id"`
	Name    string `json:"Name"`
	Created string `json:"Created"`
	State   struct {
		Status  string `json:"Status"`
		Running bool   `json:"Running"`
	} `json:"State"`
	Config struct {
		Hostname   string            `json:"Hostname"`
		Image      string            `json:"Image"`
		Env        []string          `json:"Env"`
		Labels     map[string]string `json:"Labels"`
		Entrypoint []string          `json:"Entrypoint"`
		Cmd        []string          `json:"Cmd"`
	} `json:"Config"`
	NetworkSettings struct {
		Ports map[string][]PortBinding `json:"Ports"`
	} `json:"NetworkSettings"`
	Mounts []ContainerMount `json:"Mounts"`
}

// InspectContainer returns parsed `docker container inspect` JSON.
func (c *Client) InspectContainer(name string) (ContainerInspect, error) {
	var inspect ContainerInspect
	out, err := c.output("container", "inspect", name)
	if err != nil {
		return inspect, err
	}
	var list []ContainerInspect
	if err := json.Unmarshal([]byte(out), &list); err != nil {
		return inspect, fmt.Errorf("parse container inspect for '%s': %w", name, err)
	}
	if len(list) == 0 {
		return inspect, fmt.Errorf("container '%s' not found", name)
	}
	return list[0], nil
}

// EnvValue returns the value of an environment variable from inspect data.
func (ci ContainerInspect) EnvValue(key string) string {
	prefix := key + "="
	for _, entry := range ci.Config.Env {
		entry = strings.TrimRight(entry, "\r")
		if strings.HasPrefix(entry, prefix) {
			return strings.TrimPrefix(entry, prefix)
		}
	}
	return ""
}

// HasMount reports whether the container has a mount at dest.
func (ci ContainerInspect) HasMount(dest string) bool {
	for _, m := range ci.Mounts {
		if strings.TrimSpace(m.Destination) == dest {
			return true
		}
	}
	return false
}

// PublishedPort returns the host binding for a container port (e.g. "6080"
// or "6080/tcp").
func (ci ContainerInspect) PublishedPort(containerPort string) (host, port string, ok bool) {
	key := containerPort
	if !strings.Contains(key, "/") {
		key += "/tcp"
	}
	for _, b := range ci.NetworkSettings.Ports[key] {
		if b.HostPort == "" {
			continue
		}
		host = b.HostIP
		if host == "" || host == "0.0.0.0" || host == "::" {
			host = "127.0.0.1"
		}
		return host, b.HostPort, true
	}
	return "", "", false
}

// StartContainer starts an existing container.
func (c *Client) StartContainer(name string) error {
	_, err := c.output("start", name)
	return err
}

// StopContainer stops a running container.
func (c *Client) StopContainer(name string) error {
	_, err := c.output("stop", name)
	return err
}

// RemoveContainer force-removes a container.
func (c *Client) RemoveContainer(name string) error {
	_, err := c.output("rm", "-f", name)
	return err
}

const autoShellCommand = `if command -v zsh >/dev/null 2>&1; then exec zsh; elif command -v bash >/dev/null 2>&1; then exec bash; else exec sh; fi`

func shellCommand(shell string) string {
	switch shell {
	case "", "auto":
		return autoShellCommand
	default:
		return shell
	}
}

func (c *Client) runInteractive(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	cmd := c.execCmd(args...)
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return &CommandError{Args: args, Err: err}
	}
	return nil
}

const defaultDockerDetachKeys = "ctrl-^"

// detachKeys returns the Docker detach-key sequence used for interactive
// exec sessions. Docker's default (ctrl-p,ctrl-q) intercepts Ctrl-P, so use a
// less common sequence by default and allow an environment override.
func detachKeys() string {
	if keys := strings.TrimSpace(os.Getenv("RELIK_DOCKER_DETACH_KEYS")); keys != "" {
		return keys
	}
	return defaultDockerDetachKeys
}

const hostTerminalEnv = "RELIK_HOST_TERMINAL=1"

// ExecInteractive runs an interactive shell inside a container.
func (c *Client) ExecInteractive(container, shell string, stdin io.Reader, stdout, stderr io.Writer) error {
	args := []string{"exec", "-it", "--env", hostTerminalEnv, "--detach-keys", detachKeys(), container}
	if shell == "" || shell == "auto" {
		args = append(args, "sh", "-c", autoShellCommand)
	} else {
		args = append(args, shell)
	}
	return c.runInteractive(args, stdin, stdout, stderr)
}

// ExecInteractiveWithLog runs an interactive shell wrapped in script(1) so
// the full terminal session is written to logPath inside the container.
func (c *Client) ExecInteractiveWithLog(container, shell, logPath string, stdin io.Reader, stdout, stderr io.Writer) error {
	args := []string{"exec", "-it", "--env", hostTerminalEnv, "--detach-keys", detachKeys(), container, "script", "-qefac", shellCommand(shell), logPath}
	return c.runInteractive(args, stdin, stdout, stderr)
}

// CommitContainer commits a container into an image with config changes.
func (c *Client) CommitContainer(source, image string, changes []string) error {
	args := []string{"commit"}
	for _, change := range changes {
		args = append(args, "--change", change)
	}
	args = append(args, source, image)
	_, err := c.output(args...)
	return err
}

// Container is a row from `docker ps` filtered to relik containers.
type Container struct {
	FullName    string
	Image       string
	State       string
	Status      string
	CloneFlag   string
	CloneSource string
	CreatedAt   string
}

// ListContainers lists all relik-managed containers.
func (c *Client) ListContainers() ([]Container, error) {
	const format = `{{.Names}}|{{.Image}}|{{.State}}|{{.Status}}|{{.Label "relik.clone"}}|{{.Label "relik.clone.source"}}|{{.CreatedAt}}`
	out, err := c.output("ps", "-a",
		"--filter", "label=relik.managed=true",
		"--format", format)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(out) == "" {
		return nil, nil
	}
	var containers []Container
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		fields := strings.SplitN(line, "|", 7)
		if len(fields) != 7 {
			return nil, fmt.Errorf("unexpected docker ps output: %q", line)
		}
		containers = append(containers, Container{
			FullName:    fields[0],
			Image:       fields[1],
			State:       fields[2],
			Status:      fields[3],
			CloneFlag:   fields[4],
			CloneSource: fields[5],
			CreatedAt:   fields[6],
		})
	}
	return containers, nil
}

// ListCloneImageIDs returns IDs of clone images, deduplicated and sorted.
func (c *Client) ListCloneImageIDs() ([]string, error) {
	out1, err := c.output("images", "--no-trunc",
		"--filter", "reference="+relik.CloneRepo+":*",
		"--format", "{{.ID}}")
	if err != nil {
		return nil, err
	}
	out2, err := c.output("images", "--no-trunc",
		"--filter", "label=relik.clone=true",
		"--format", "{{.ID}}")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var ids []string
	for _, out := range []string{out1, out2} {
		for _, line := range strings.Split(out, "\n") {
			id := strings.TrimSpace(line)
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids, nil
}

// ContainersUsingImage returns names of containers created from the image.
func (c *Client) ContainersUsingImage(ref string) ([]string, error) {
	out, err := c.output("ps", "-a",
		"--filter", "ancestor="+ref,
		"--format", "{{.Names}}")
	if err != nil {
		return nil, err
	}
	var names []string
	for _, line := range strings.Split(out, "\n") {
		name := strings.TrimSpace(line)
		if name != "" {
			names = append(names, name)
		}
	}
	return names, nil
}

// AllContainerImageIDs returns the set of image IDs referenced by containers.
func (c *Client) AllContainerImageIDs() (map[string]bool, error) {
	out, err := c.output("ps", "-aq")
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, line := range strings.Split(out, "\n") {
		id := strings.TrimSpace(line)
		if id != "" {
			ids = append(ids, id)
		}
	}
	used := map[string]bool{}
	if len(ids) == 0 {
		return used, nil
	}
	args := append([]string{"container", "inspect", "-f", "{{.Image}}"}, ids...)
	imgOut, err := c.output(args...)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(imgOut, "\n") {
		id := strings.TrimSpace(line)
		if id != "" {
			used[id] = true
		}
	}
	return used, nil
}

// RemoveImage removes one or more image references.
func (c *Client) RemoveImage(refs ...string) error {
	args := append([]string{"image", "rm"}, refs...)
	_, err := c.output(args...)
	return err
}
