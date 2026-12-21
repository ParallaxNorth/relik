package config

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/ParallaxNorth/relik/internal/relik"
)

type prompter struct {
	r   *bufio.Reader
	out io.Writer
}

func newPrompter(in io.Reader, out io.Writer) *prompter {
	return &prompter{r: bufio.NewReader(in), out: out}
}

func (p *prompter) String(label, def string) (string, error) {
	if def != "" {
		fmt.Fprintf(p.out, "%s [%s]: ", label, def)
	} else {
		fmt.Fprintf(p.out, "%s: ", label)
	}
	line, err := p.r.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return def, nil
	}
	return line, nil
}

func (p *prompter) Bool(label string, def bool) (bool, error) {
	hint := "[y/N]"
	if def {
		hint = "[Y/n]"
	}
	for {
		fmt.Fprintf(p.out, "%s %s: ", label, hint)
		line, err := p.r.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return false, err
		}
		switch strings.ToLower(strings.TrimSpace(line)) {
		case "":
			return def, nil
		case "y", "yes":
			return true, nil
		case "n", "no":
			return false, nil
		}
		if errors.Is(err, io.EOF) {
			return def, nil
		}
		fmt.Fprintln(p.out, "Please answer 'y' or 'n'.")
	}
}

// RunWizard interactively collects configuration values, starting from the
// current configuration and offering its values as defaults.
func RunWizard(current Config, in io.Reader, out io.Writer) (Config, error) {
	p := newPrompter(in, out)
	cfg := Normalize(current)
	home, _ := os.UserHomeDir()

	fmt.Fprintln(out, "Press Enter to accept the value shown in brackets.")
	fmt.Fprintln(out)

	image, err := p.String("Container image", cfg.Image)
	if err != nil {
		return cfg, err
	}
	if strings.TrimSpace(image) != "" {
		cfg.Image = strings.TrimSpace(image)
	}

	tzLabel := "Container timezone override (IANA name, blank to use host timezone)"
	if cfg.Timezone != "" {
		tzLabel = "Container timezone override (IANA name, enter 'host' to use host timezone)"
	}
	for {
		tz, err := p.String(tzLabel, cfg.Timezone)
		if err != nil {
			return cfg, err
		}
		tz = strings.TrimSpace(tz)
		if tz == "" || strings.EqualFold(tz, "host") {
			cfg.Timezone = ""
			break
		}
		if err := relik.ValidateTimezone(tz); err != nil {
			fmt.Fprintf(out, "  %v\n", err)
			continue
		}
		cfg.Timezone = tz
		break
	}

	cfg.Logging, err = p.Bool("Log shell sessions by default?", cfg.Logging)
	if err != nil {
		return cfg, err
	}

	cfg.VNC, err = p.Bool("Enable the VNC web desktop automatically for new containers?", cfg.VNC)
	if err != nil {
		return cfg, err
	}

	cfg.Resources.Enabled, err = p.Bool("Mount your resources directory into new containers?", cfg.Resources.Enabled)
	if err != nil {
		return cfg, err
	}
	if cfg.Resources.Enabled {
		dir, err := p.String("Resources directory", cfg.Resources.Dir)
		if err != nil {
			return cfg, err
		}
		if strings.TrimSpace(dir) != "" {
			cfg.Resources.Dir = relik.ExpandHome(strings.TrimSpace(dir))
		}
	}

	if len(cfg.DefaultMounts) > 0 {
		keep, err := p.Bool("Keep existing default mounts ("+strings.Join(cfg.DefaultMounts, ", ")+")?", true)
		if err != nil {
			return cfg, err
		}
		if !keep {
			cfg.DefaultMounts = nil
		}
	}
	if len(cfg.DefaultMounts) == 0 {
		fmt.Fprintln(out, "Default mounts are bind-mounted into every new container.")
		fmt.Fprintln(out, "Format: HOST[:CONTAINER[:MODE]] (mode: ro or rw). Leave blank to finish.")
		for {
			spec, err := p.String("Default mount", "")
			if err != nil {
				return cfg, err
			}
			if strings.TrimSpace(spec) == "" {
				break
			}
			if _, err := relik.ParseMount(spec, home); err != nil {
				fmt.Fprintf(out, "  invalid mount: %v\n", err)
				continue
			}
			cfg.DefaultMounts = append(cfg.DefaultMounts, strings.TrimSpace(spec))
		}
	}

	cfg = Normalize(cfg)
	if err := Validate(cfg); err != nil {
		return cfg, err
	}
	fmt.Fprintln(out)
	fmt.Fprintf(out, "Using image: %s\n", cfg.Image)
	return cfg, nil
}
