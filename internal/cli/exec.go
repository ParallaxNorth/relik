package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/ParallaxNorth/relik/internal/docker"
	"github.com/ParallaxNorth/relik/internal/relik"
	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"
)

func newExecCmd(app *App) *cobra.Command {
	var workdir string
	var envs []string
	cmd := &cobra.Command{
		Use:   "exec <NAME> [--] <COMMAND...>",
		Short: "Run a command inside a container",
		Long: `Run a command inside the named relik container.

The container must already exist. A stopped container is started first.
Standard input is attached, and a TTY is allocated when both standard input
and output are terminals. Use '--' before commands that take flags.`,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) < 2 {
				return fmt.Errorf("usage: relik exec <NAME> [--] <COMMAND...>")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.execContainer(args[0], args[1:], workdir, envs)
		},
	}
	cmd.Flags().StringVarP(&workdir, "workdir", "w", "",
		"working directory inside the container (absolute path)")
	cmd.Flags().StringArrayVarP(&envs, "env", "e", nil,
		"set an environment variable inside the container (KEY=VALUE, repeatable)")
	return cmd
}

func normalizeExecEnv(envs []string) ([]string, error) {
	if len(envs) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(envs))
	for i, env := range envs {
		key, _, ok := strings.Cut(env, "=")
		if !ok || key == "" || strings.ContainsAny(key, " \t\r\n") {
			return nil, fmt.Errorf("invalid env #%d (expected KEY=VALUE)", i+1)
		}
		out = append(out, env)
	}
	return out, nil
}

func (a *App) execTTY() bool {
	if !a.isInteractive() {
		return false
	}
	f, ok := a.UI.Out.(*os.File)
	if !ok {
		return false
	}
	return isatty.IsTerminal(f.Fd()) || isatty.IsCygwinTerminal(f.Fd())
}

func (a *App) execContainer(name string, command []string, workdir string, envs []string) error {
	if err := relik.ValidateName(name); err != nil {
		return err
	}
	if len(command) == 0 {
		return fmt.Errorf("command cannot be empty")
	}
	if workdir != "" && !strings.HasPrefix(workdir, "/") {
		return fmt.Errorf("workdir '%s' must be an absolute container path", workdir)
	}
	env, err := normalizeExecEnv(envs)
	if err != nil {
		return err
	}
	client, err := a.client()
	if err != nil {
		return err
	}
	cname := relik.ContainerName(name)
	if !client.ContainerExists(cname) {
		return fmt.Errorf("no such container: %s", name)
	}
	if !client.ContainerRunning(cname) {
		if err := client.StartContainer(cname); err != nil {
			return dockerFailure(fmt.Sprintf("failed to start container '%s'", name), err)
		}
	}
	opts := docker.ExecOptions{
		TTY:     a.execTTY(),
		Workdir: workdir,
		Env:     env,
	}
	if err := client.Exec(cname, command, opts, a.input(), a.UI.Out, a.UI.Err); err != nil {
		return a.execFailure(cname, err)
	}
	return nil
}
