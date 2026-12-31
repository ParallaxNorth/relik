package cli

import (
	"fmt"
	"time"

	"github.com/ParallaxNorth/relik/internal/buildinfo"
	"github.com/ParallaxNorth/relik/internal/docker"
	"github.com/ParallaxNorth/relik/internal/relik"
	"github.com/spf13/cobra"
)

func atMostArgs(max int, usage string) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) > max {
			return fmt.Errorf("usage: %s", usage)
		}
		return nil
	}
}

func exactArgs(n int, usage string) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) != n {
			return fmt.Errorf("usage: %s", usage)
		}
		return nil
	}
}

func newEnterCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:     "enter [NAME]",
		Aliases: []string{"shell"},
		Short:   "Enter a container, creating/starting it if needed",
		Args:    atMostArgs(1, "relik enter [NAME]"),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := relik.DefaultName
			if len(args) == 1 {
				name = args[0]
			}
			return app.enterContainer(name)
		},
	}
}

func newStartCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:     "start [NAME]",
		Aliases: []string{"create", "up"},
		Short:   "Create if needed and start a container",
		Args:    atMostArgs(1, "relik start [NAME]"),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := relik.DefaultName
			if len(args) == 1 {
				name = args[0]
			}
			return app.startContainer(name)
		},
	}
}

func newStopCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "stop [NAME]",
		Short: "Stop a container",
		Args:  atMostArgs(1, "relik stop [NAME]"),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := relik.DefaultName
			if len(args) == 1 {
				name = args[0]
			}
			return app.stopContainer(name)
		},
	}
}

func newRemoveCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:     "rm [NAME]",
		Aliases: []string{"delete", "remove", "destroy"},
		Short:   "Delete a container",
		Args:    atMostArgs(1, "relik rm [NAME]"),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := relik.DefaultName
			if len(args) == 1 {
				name = args[0]
			}
			return app.removeContainer(name)
		},
	}
}

func newCloneCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "clone <SRC> <NEW>",
		Short: "Clone a container into a new stopped container",
		Args:  exactArgs(2, "relik clone <container> <new_container>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.cloneContainer(args[0], args[1])
		},
	}
}

func newListCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls", "ps"},
		Short:   "List relik containers",
		Args:    atMostArgs(0, "relik list"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.listContainers(false)
		},
	}
}

func newClonesCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:     "clones",
		Aliases: []string{"list-clones"},
		Short:   "List only clone containers",
		Args:    atMostArgs(0, "relik clones"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return app.listContainers(true)
		},
	}
}

func newVersionCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			app.UI.Printf("%s", buildinfo.Long())
			app.UI.Printf("Default image: %s", buildinfo.DefaultImage)
			return nil
		},
	}
}

func (a *App) startContainer(name string) error {
	if err := relik.ValidateName(name); err != nil {
		return err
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
	if client.ContainerExists(cname) {
		a.warnMountsIgnored(name)
		if client.ContainerRunning(cname) {
			a.UI.Successf("Container '%s' is already running.", name)
		} else {
			if err := client.StartContainer(cname); err != nil {
				return dockerFailure(fmt.Sprintf("failed to start container '%s'", cname), err)
			}
			a.UI.Successf("Started '%s'.", name)
		}
		if a.loggingSet {
			inspect, inspectErr := client.InspectContainer(cname)
			if inspectErr != nil {
				a.UI.Warnf("Could not update logging setting for '%s': %v", name, inspectErr)
			} else {
				a.persistContainerLogging(name, inspect, a.logging)
			}
		}
	} else {
		if err := a.createContainer(client, name, "", true, mounts, nil); err != nil {
			return err
		}
		a.UI.Successf("Created and started '%s'.", name)
	}
	if inspect, inspectErr := client.InspectContainer(cname); inspectErr == nil {
		a.notifyImageUpdate(inspect.Config.Image)
	}
	a.UI.Infof("Use 'relik enter %s' to enter it.", name)
	return nil
}

func (a *App) stopContainer(name string) error {
	if err := relik.ValidateName(name); err != nil {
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
	if client.ContainerRunning(cname) {
		if err := client.StopContainer(cname); err != nil {
			return dockerFailure(fmt.Sprintf("failed to stop container '%s'", cname), err)
		}
		a.UI.Successf("Stopped '%s'.", name)
	} else {
		a.UI.Printf("Container '%s' is already stopped.", name)
	}
	return nil
}

func (a *App) removeContainer(name string) error {
	if err := relik.ValidateName(name); err != nil {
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

	var cloneImage string
	if inspect, inspectErr := client.InspectContainer(cname); inspectErr == nil {
		cloneImage = inspect.Config.Labels["relik.clone.image"]
		if cloneImage == "" && relik.IsCloneImageRef(inspect.Config.Image) {
			cloneImage = inspect.Config.Image
		}
	}

	if err := client.RemoveContainer(cname); err != nil {
		return dockerFailure(fmt.Sprintf("failed to remove container '%s'", cname), err)
	}
	if err := relik.RemoveContainerInfo(relik.InfoPath(name)); err != nil {
		a.UI.Warnf("Could not remove container info file: %v", err)
	}
	a.UI.Successf("Removed '%s'.", name)
	if cloneImage != "" && client.ImageExists(cloneImage) {
		a.UI.Infof("Clone image '%s' still exists; remove with 'relik image rm %s'.", cloneImage, cloneImage)
	}
	return nil
}

func (a *App) cloneContainer(sourceName, newName string) error {
	if err := relik.ValidateName(sourceName); err != nil {
		return err
	}
	if err := relik.ValidateName(newName); err != nil {
		return err
	}
	if sourceName == newName {
		return fmt.Errorf("source and new container names must differ")
	}
	mounts, err := a.parseMounts()
	if err != nil {
		return err
	}
	if err := validateMountHosts(mounts); err != nil {
		return err
	}
	client, err := a.client()
	if err != nil {
		return err
	}
	sourceCname := relik.ContainerName(sourceName)
	newCname := relik.ContainerName(newName)
	if !client.ContainerExists(sourceCname) {
		return fmt.Errorf("no such container: %s", sourceName)
	}
	if client.ContainerExists(newCname) {
		return fmt.Errorf("container already exists: %s", newName)
	}

	image := client.CloneImageRef(newName)
	created := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	changes := []string{
		"LABEL relik.clone=true",
		"LABEL relik.clone.source=" + sourceName,
		"LABEL relik.clone.container=" + newName,
		"LABEL relik.clone.image=" + image,
		"LABEL relik.clone.created=" + created,
	}
	if err := client.CommitContainer(sourceCname, image, changes); err != nil {
		return dockerFailure(fmt.Sprintf("failed to clone container '%s'", sourceName), err)
	}
	labels := []docker.Label{
		{Key: "relik.clone", Value: "true"},
		{Key: "relik.clone.source", Value: sourceName},
		{Key: "relik.clone.image", Value: image},
		{Key: "relik.clone.created", Value: created},
	}
	if err := a.createContainer(client, newName, image, false, mounts, labels); err != nil {
		return fmt.Errorf("created clone image '%s' but %v", image, err)
	}
	a.UI.Successf("Cloned '%s' to '%s' (stopped).", sourceName, newName)
	a.UI.Infof("Use 'relik enter %s' to start and enter it.", newName)
	return nil
}

type containerRow struct {
	name    string
	image   string
	state   string
	status  string
	isClone bool
	source  string
	created string
}

func (a *App) listContainers(clonesOnly bool) error {
	client, err := a.client()
	if err != nil {
		return err
	}
	containers, err := client.ListContainers()
	if err != nil {
		return dockerFailure("failed to list containers", err)
	}
	var rows []containerRow
	for _, c := range containers {
		isClone := c.CloneFlag == "true" || relik.IsCloneImageRef(c.Image)
		if clonesOnly && !isClone {
			continue
		}
		source := "-"
		if isClone {
			source = c.CloneSource
			if source == "" {
				source = "unknown"
			}
		}
		rows = append(rows, containerRow{
			name:    relik.ShortName(c.FullName),
			image:   c.Image,
			state:   c.State,
			status:  c.Status,
			isClone: isClone,
			source:  source,
			created: relik.FormatCreated(c.CreatedAt),
		})
	}

	if clonesOnly {
		if len(rows) == 0 {
			a.UI.Printf("No relik clone containers.")
			return nil
		}
		widths := []int{18, 14, 9, 19, 26, 0}
		a.printHeader(widths, []string{"NAME", "CLONE OF", "STATE", "CREATED", "IMAGE", "STATUS"})
		for _, r := range rows {
			a.printRow(widths, []string{r.name, r.source, r.state, r.created, r.image, r.status}, []cellStyle{
				a.UI.Accent, nil, a.stateStyle(r.state), nil, nil, nil,
			})
		}
		return nil
	}

	if len(rows) == 0 {
		a.UI.Printf("No relik containers.")
		a.notifyImageUpdate(a.image)
		return nil
	}
	widths := []int{18, 7, 14, 26, 9, 0}
	a.printHeader(widths, []string{"NAME", "TYPE", "CLONE OF", "IMAGE", "STATE", "STATUS"})
	var images []string
	for _, r := range rows {
		kind := "base"
		if r.isClone {
			kind = "clone"
		} else {
			images = append(images, r.image)
		}
		a.printRow(widths, []string{r.name, kind, r.source, r.image, r.state, r.status}, []cellStyle{
			a.UI.Accent, a.kindStyle(r.isClone), nil, nil, a.stateStyle(r.state), nil,
		})
	}
	if len(images) == 0 {
		images = append(images, a.image)
	}
	a.notifyImageUpdate(images...)
	return nil
}

func (a *App) kindStyle(isClone bool) func(string) string {
	if isClone {
		return a.UI.Bold
	}
	return a.UI.Dim
}

func (a *App) stateStyle(state string) func(string) string {
	switch state {
	case "running":
		return a.UI.Success
	case "exited", "created", "stopped":
		return a.UI.Dim
	default:
		return a.UI.Warn
	}
}
