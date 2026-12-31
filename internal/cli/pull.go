package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

func newPullCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "pull [IMAGE]",
		Short: "Pull or update the container image",
		Long: `Pull the configured container image, or an explicitly specified image.

The image is always pulled from the registry even when the same tag already
exists locally, so new containers use the latest build. Existing containers
are not modified.`,
		Args: atMostArgs(1, "relik pull [IMAGE]"),
		RunE: func(cmd *cobra.Command, args []string) error {
			image := strings.TrimSpace(app.image)
			if len(args) == 1 {
				image = strings.TrimSpace(args[0])
			}
			return app.pullImage(image)
		},
	}
}

func (a *App) pullImage(image string) error {
	if image == "" {
		return fmt.Errorf("image cannot be empty")
	}
	client, err := a.client()
	if err != nil {
		return err
	}
	a.UI.Infof("Pulling image '%s'...", image)
	if err := client.PullImage(image, a.UI.Out, a.UI.Err); err != nil {
		return dockerFailure(fmt.Sprintf("failed to pull image '%s'", image), err)
	}
	a.UI.Successf("Pulled image '%s'. New containers will use it.", image)
	return nil
}
