package cli

import (
	"fmt"
	"strings"

	"github.com/ParallaxNorth/relik/internal/relik"
	"github.com/spf13/cobra"
)

type cellStyle func(string) string

func padRight(s string, width int) string {
	if len(s) >= width {
		return s
	}
	return s + strings.Repeat(" ", width-len(s))
}

func (a *App) printHeader(widths []int, cells []string) {
	styles := make([]cellStyle, len(cells))
	for i := range styles {
		styles[i] = a.UI.Header
	}
	a.printRow(widths, cells, styles)
}

func (a *App) printRow(widths []int, cells []string, styles []cellStyle) {
	parts := make([]string, len(cells))
	for i, cell := range cells {
		if i < len(widths) && widths[i] > 0 {
			cell = padRight(cell, widths[i])
		}
		if i < len(styles) && styles[i] != nil {
			cell = styles[i](cell)
		}
		parts[i] = cell
	}
	a.UI.Printf("%s", strings.Join(parts, " "))
}

func newImagesCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:     "images",
		Aliases: []string{"list-images"},
		Short:   "List clone images",
		Args:    atMostArgs(0, "relik images"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.listCloneImages()
		},
	}
}

func newImageCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "image <list|rm|prune> ...",
		Short: "Manage clone images",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return fmt.Errorf("usage: relik image <list|rm|prune> ...")
			}
			return fmt.Errorf("unknown image command '%s' (try 'relik help')", args[0])
		},
	}

	listCmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List clone images",
		Args:    atMostArgs(0, "relik image list"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.listCloneImages()
		},
	}
	rmCmd := &cobra.Command{
		Use:     "rm <NAME|IMAGE>",
		Aliases: []string{"delete", "remove"},
		Short:   "Remove a clone image",
		Args:    exactArgs(1, "relik image rm <NAME|IMAGE>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.removeCloneImage(args[0])
		},
	}
	pruneCmd := &cobra.Command{
		Use:   "prune",
		Short: "Remove unused clone images",
		Args:  atMostArgs(0, "relik image prune"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.pruneCloneImages()
		},
	}
	cmd.AddCommand(listCmd, rmCmd, pruneCmd)
	return cmd
}

func newRMICmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "rmi <NAME|IMAGE>",
		Short: "Remove a clone image",
		Args:  exactArgs(1, "relik rmi <NAME|IMAGE>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.removeCloneImage(args[0])
		},
	}
}

func newPruneCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "prune",
		Short: "Remove unused clone images",
		Args:  atMostArgs(0, "relik prune"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.pruneCloneImages()
		},
	}
}

func (a *App) listCloneImages() error {
	client, err := a.client()
	if err != nil {
		return err
	}
	ids, err := client.ListCloneImageIDs()
	if err != nil {
		return dockerFailure("failed to list clone images", err)
	}
	if len(ids) == 0 {
		a.UI.Printf("No relik clone images.")
		return nil
	}
	widths := []int{30, 14, 14, 9, 0}
	a.printHeader(widths, []string{"IMAGE", "CLONE OF", "CONTAINER", "SIZE", "CREATED"})
	for _, id := range ids {
		tags := client.ImageRepoTags(id)
		tagsDisplay := "<none>"
		if len(tags) > 0 {
			tagsDisplay = strings.Join(tags, ", ")
		}
		source := client.ImageInspectField(id,
			`{{with .Config.Labels}}{{index . "relik.clone.source"}}{{end}}`)
		if source == "" {
			source = "unknown"
		}
		container := client.ImageInspectField(id,
			`{{with .Config.Labels}}{{index . "relik.clone.container"}}{{end}}`)
		if container == "" {
			container = "-"
		}
		sizeDisplay := "?"
		if size, ok := client.ImageSize(id); ok {
			sizeDisplay = relik.HumanSize(size)
		}
		created := relik.FormatCreated(client.ImageInspectField(id, "{{.Created}}"))
		a.printRow(widths,
			[]string{tagsDisplay, source, container, sizeDisplay, created},
			[]cellStyle{a.UI.Accent, nil, nil, nil, nil})
	}
	return nil
}

func parseCloneImageInput(input string) (string, error) {
	switch {
	case relik.IsCloneImageRef(input):
		return input, nil
	case strings.Contains(input, ":") || strings.Contains(input, "/"):
		return "", fmt.Errorf("not a relik clone image: %s", input)
	default:
		if err := relik.ValidateName(input); err != nil {
			return "", err
		}
		return relik.CloneImageRef(input), nil
	}
}

func (a *App) removeCloneImage(input string) error {
	ref, err := parseCloneImageInput(input)
	if err != nil {
		return err
	}
	client, err := a.client()
	if err != nil {
		return err
	}
	if !client.ImageExists(ref) {
		return fmt.Errorf("no such clone image: %s", input)
	}
	users, _ := client.ContainersUsingImage(ref)
	if len(users) > 0 {
		return fmt.Errorf("clone image '%s' is used by container(s): %s", ref, strings.Join(users, ", "))
	}
	if err := client.RemoveImage(ref); err != nil {
		return dockerFailure(
			fmt.Sprintf("failed to remove clone image '%s' (it may have dependent clone images)", ref), err)
	}
	a.UI.Successf("Removed clone image '%s'.", ref)
	return nil
}

func splitTags(raw string) []string {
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

func canonicalImageID(id string) string {
	return strings.TrimPrefix(strings.TrimSpace(id), "sha256:")
}

func shortImageID(id string) string {
	short := canonicalImageID(id)
	if len(short) > 12 {
		short = short[:12]
	}
	return short
}

func (a *App) pruneCloneImages() error {
	client, err := a.client()
	if err != nil {
		return err
	}
	ids, err := client.ListCloneImageIDs()
	if err != nil {
		return dockerFailure("failed to list clone images", err)
	}
	if len(ids) == 0 {
		a.UI.Printf("No clone images to prune.")
		return nil
	}
	used, err := client.AllContainerImageIDs()
	if err != nil {
		return dockerFailure("failed to list containers", err)
	}

	usedCanonical := make(map[string]bool, len(used))
	for id := range used {
		usedCanonical[canonicalImageID(id)] = true
	}

	removed, skipped := 0, 0
	for _, id := range ids {
		if used[id] || usedCanonical[canonicalImageID(id)] {
			continue
		}
		tags := splitTags(client.ImageInspectField(id, `{{range .RepoTags}}{{.}}|{{end}}`))
		var cloneRefs []string
		for _, tag := range tags {
			if relik.IsCloneImageRef(tag) {
				cloneRefs = append(cloneRefs, tag)
			}
		}
		shortID := shortImageID(id)
		if len(cloneRefs) > 0 {
			if err := client.RemoveImage(cloneRefs...); err == nil {
				a.UI.Successf("Removed clone image tag(s): %s", strings.Join(cloneRefs, " "))
				removed++
			} else {
				a.UI.Warnf("Skipped %s (in use or has dependent images).", strings.Join(cloneRefs, " "))
				skipped++
			}
		} else if len(tags) == 0 {
			if err := client.RemoveImage(id); err == nil {
				a.UI.Successf("Removed dangling clone image %s.", shortID)
				removed++
			} else {
				a.UI.Warnf("Skipped dangling clone image %s (in use or has dependent images).", shortID)
				skipped++
			}
		}
	}

	if removed == 0 && skipped == 0 {
		a.UI.Printf("No unused clone images to remove.")
	}
	if skipped > 0 {
		a.UI.Warnf("%d clone image(s) could not be removed.", skipped)
	}
	return nil
}
