package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"github.com/ParallaxNorth/relik/internal/agent"
	"github.com/ParallaxNorth/relik/internal/docker"
	"github.com/ParallaxNorth/relik/internal/relik"
	"github.com/spf13/cobra"
)

type agentRunOptions struct {
	Workdir  string
	SyncAuth bool
	Args     []string
}

func newAgentCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "agent <opencode> [NAME] [-- ARGS...]",
		Short: "Run an AI agent harness inside a container",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return fmt.Errorf("usage: relik agent <opencode> [NAME] [-- ARGS...]")
			}
			return fmt.Errorf("unknown agent '%s' (available: opencode)", args[0])
		},
	}
	cmd.AddCommand(newAgentOpenCodeCmd(app))
	return cmd
}

func newAgentOpenCodeCmd(app *App) *cobra.Command {
	var workdir string
	var syncAuth bool
	cmd := &cobra.Command{
		Use:   "opencode [NAME] [-- OPENCODE_ARGS...]",
		Short: "Run OpenCode inside a container",
		Long: `Run the OpenCode agent harness inside a relik container.

The container is created and started if needed. OpenCode is installed into the
container on first use (cached on the host and copied into the container).
Credentials are imported from the host's OpenCode installation when the
container has no saved credentials, or whenever --sync-auth is set. If the host
OpenCode CLI is unavailable, sign in inside the container with /connect.`,
		Args: func(cmd *cobra.Command, args []string) error {
			dash := cmd.ArgsLenAtDash()
			count := len(args)
			if dash >= 0 {
				count = dash
			}
			if count > 1 {
				return fmt.Errorf("usage: relik agent opencode [NAME] [-- ARGS...]")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			dash := cmd.ArgsLenAtDash()
			name := relik.DefaultName
			var extra []string
			if dash >= 0 {
				if dash == 1 {
					name = args[0]
				}
				extra = args[dash:]
			} else if len(args) == 1 {
				name = args[0]
			}
			return app.runAgentOpenCode(name, agentRunOptions{
				Workdir:  workdir,
				SyncAuth: syncAuth,
				Args:     extra,
			})
		},
	}
	cmd.Flags().StringVarP(&workdir, "workdir", "w", "",
		"working directory inside the container (absolute path)")
	cmd.Flags().BoolVar(&syncAuth, "sync-auth", false,
		"always import OpenCode credentials from the host")
	return cmd
}

func runContainerExec(client *docker.Client, cname string, command []string, stdin io.Reader) (string, string, error) {
	var stdout, stderr bytes.Buffer
	err := client.Exec(cname, command, docker.ExecOptions{}, stdin, &stdout, &stderr)
	return stdout.String(), stderr.String(), err
}

func (a *App) ensureAgentContainer(client *docker.Client, name string, mounts []relik.Mount) (docker.ContainerInspect, error) {
	cname := relik.ContainerName(name)
	inspect, inspectErr := client.InspectContainer(cname)
	if inspectErr != nil {
		if client.ContainerExists(cname) {
			return inspect, dockerFailure(fmt.Sprintf("failed to inspect container '%s'", cname), inspectErr)
		}
		if err := a.createContainer(client, name, "", true, mounts, nil); err != nil {
			return inspect, err
		}
		a.UI.Successf("Created and started '%s'.", name)
		inspect, inspectErr = client.InspectContainer(cname)
		if inspectErr != nil {
			return inspect, dockerFailure(fmt.Sprintf("failed to inspect container '%s'", cname), inspectErr)
		}
		return inspect, nil
	}
	a.warnMountsIgnored(name)
	if !inspect.State.Running {
		if err := client.StartContainer(cname); err != nil {
			return inspect, dockerFailure(fmt.Sprintf("failed to start container '%s'", name), err)
		}
	}
	return inspect, nil
}

const containerHomePrelude = `home="${HOME:-}"; if [ -z "$home" ]; then home="$(getent passwd "$(id -u)" 2>/dev/null | cut -d: -f6)"; fi; if [ -z "$home" ]; then home=/root; fi; `

func (a *App) ensureContainerOpenCode(client *docker.Client, name, cname string) (string, error) {
	probe := containerHomePrelude + `if command -v opencode >/dev/null 2>&1; then command -v opencode; elif [ -x "$home/.local/bin/opencode" ]; then printf '%s\n' "$home/.local/bin/opencode"; fi; exit 0`
	stdout, _, err := runContainerExec(client, cname, []string{"sh", "-c", probe}, nil)
	if err != nil {
		return "", dockerFailure(fmt.Sprintf("failed to check OpenCode in container '%s'", name), err)
	}
	if opencodePath := strings.TrimSpace(stdout); opencodePath != "" {
		return opencodePath, nil
	}

	stdout, _, err = runContainerExec(client, cname, []string{"uname", "-m"}, nil)
	if err != nil {
		return "", dockerFailure(fmt.Sprintf("failed to detect architecture in container '%s'", name), err)
	}
	arch, err := agent.OpenCodeArchFromUname(stdout)
	if err != nil {
		return "", err
	}
	cached, err := agent.EnsureOpenCodeBinary(relik.DataDir(), arch, func(url string) {
		a.UI.Infof("Downloading OpenCode %s for %s...", agent.OpenCodeVersion, arch)
	})
	if err != nil {
		return "", err
	}
	f, err := os.Open(cached)
	if err != nil {
		return "", fmt.Errorf("open cached OpenCode binary: %w", err)
	}
	defer f.Close()

	a.UI.Infof("Installing OpenCode %s into container '%s'...", agent.OpenCodeVersion, name)
	install := containerHomePrelude + `mkdir -p "$home/.local/bin" && cat > "$home/.local/bin/opencode" && chmod 0755 "$home/.local/bin/opencode" && printf '%s\n' "$home/.local/bin/opencode"`
	stdout, stderr, err := runContainerExec(client, cname, []string{"sh", "-c", install}, f)
	if err != nil {
		if detail := strings.TrimSpace(stderr); detail != "" {
			return "", fmt.Errorf("install OpenCode into container '%s': %s", name, detail)
		}
		return "", dockerFailure(fmt.Sprintf("install OpenCode into container '%s'", name), err)
	}
	opencodePath := strings.TrimSpace(stdout)
	if opencodePath == "" {
		return "", fmt.Errorf("install OpenCode into container '%s': install script returned no binary path", name)
	}
	a.UI.Successf("Installed OpenCode %s in container '%s'.", agent.OpenCodeVersion, name)
	return opencodePath, nil
}

func (a *App) hostOpenCodeAuthExport() ([]byte, bool, error) {
	if a.exportOpenCodeAuth != nil {
		return a.exportOpenCodeAuth()
	}
	opencodePath, err := exec.LookPath("opencode")
	if err != nil {
		return nil, false, nil
	}
	cmd := exec.Command(opencodePath, "auth", "export")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, true, fmt.Errorf("opencode auth export failed: %w", err)
	}
	return stdout.Bytes(), true, nil
}

func openCodeAuthEmpty(data []byte) bool {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return true
	}
	var value any
	if err := json.Unmarshal(trimmed, &value); err != nil {
		return false
	}
	switch typed := value.(type) {
	case nil:
		return true
	case []any:
		return len(typed) == 0
	case map[string]any:
		return len(typed) == 0
	default:
		return false
	}
}

func containerHasOpenCodeAuth(client *docker.Client, cname, opencodePath string) bool {
	stdout, _, err := runContainerExec(client, cname, []string{opencodePath, "auth", "list", "--format", "json"}, nil)
	if err != nil {
		return false
	}
	var providers []struct {
		Connections []json.RawMessage `json:"connections"`
	}
	if err := json.Unmarshal([]byte(stdout), &providers); err != nil {
		return false
	}
	for _, provider := range providers {
		if len(provider.Connections) > 0 {
			return true
		}
	}
	return false
}

func (a *App) syncOpenCodeCredentials(client *docker.Client, name, cname, opencodePath string, force bool) {
	if !force && containerHasOpenCodeAuth(client, cname, opencodePath) {
		return
	}
	data, found, err := a.hostOpenCodeAuthExport()
	if err != nil {
		a.UI.Warnf("Could not export OpenCode credentials from the host: %v", err)
		return
	}
	if !found {
		a.UI.Warnf("OpenCode is not installed on the host; sign in inside the container with /connect.")
		return
	}
	if openCodeAuthEmpty(data) {
		a.UI.Warnf("No OpenCode credentials found on the host; sign in inside the container with /connect.")
		return
	}
	_, stderr, err := runContainerExec(client, cname, []string{opencodePath, "auth", "import"}, bytes.NewReader(data))
	if err != nil {
		if detail := strings.TrimSpace(stderr); detail != "" {
			a.UI.Warnf("Could not import OpenCode credentials into container '%s': %s", name, detail)
		} else {
			a.UI.Warnf("Could not import OpenCode credentials into container '%s': %v", name, err)
		}
		return
	}
	a.UI.Infof("Imported OpenCode credentials from the host.")
}

func containerWorkdirForHostCwd(inspect docker.ContainerInspect) string {
	cwd, err := os.Getwd()
	if err != nil || cwd == "" {
		return ""
	}
	bestSource := ""
	bestTarget := ""
	for _, m := range inspect.Mounts {
		if m.Source == "" || m.Destination == "" {
			continue
		}
		rel, err := filepath.Rel(m.Source, cwd)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		if len(m.Source) <= len(bestSource) {
			continue
		}
		target := m.Destination
		if rel != "." {
			target = path.Join(target, filepath.ToSlash(rel))
		}
		bestSource = m.Source
		bestTarget = target
	}
	return bestTarget
}

func (a *App) runAgentOpenCode(name string, opts agentRunOptions) error {
	if err := relik.ValidateName(name); err != nil {
		return err
	}
	if opts.Workdir != "" && !strings.HasPrefix(opts.Workdir, "/") {
		return fmt.Errorf("workdir '%s' must be an absolute container path", opts.Workdir)
	}
	mounts, err := a.parseMounts()
	if err != nil {
		return err
	}
	client, err := a.client()
	if err != nil {
		return err
	}
	cname := relik.ContainerName(name)
	inspect, err := a.ensureAgentContainer(client, name, mounts)
	if err != nil {
		return err
	}
	opencodePath, err := a.ensureContainerOpenCode(client, name, cname)
	if err != nil {
		return err
	}
	a.syncOpenCodeCredentials(client, name, cname, opencodePath, opts.SyncAuth)
	a.notifyImageUpdate(inspect.Config.Image)
	workdir := opts.Workdir
	if workdir == "" {
		workdir = containerWorkdirForHostCwd(inspect)
	}
	execOpts := docker.ExecOptions{
		TTY:     a.execTTY(),
		Workdir: workdir,
	}
	command := append([]string{opencodePath}, opts.Args...)
	if err := client.Exec(cname, command, execOpts, a.input(), a.UI.Out, a.UI.Err); err != nil {
		return a.execFailure(cname, err)
	}
	return nil
}
