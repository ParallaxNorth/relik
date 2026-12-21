// Package ui provides terminal output helpers with optional ANSI colors.
package ui

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// UI writes styled output to the configured writers.
type UI struct {
	Out      io.Writer
	Err      io.Writer
	renderer *lipgloss.Renderer
	color    bool
}

// New creates a UI with colors disabled until SetColorMode is called.
func New(out, errOut io.Writer) *UI {
	return &UI{
		Out:      out,
		Err:      errOut,
		renderer: lipgloss.NewRenderer(out, termenv.WithProfile(termenv.Ascii)),
	}
}

// SetColorMode configures color output. Supported modes: auto, always, never.
func (u *UI) SetColorMode(mode string) error {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "auto":
		u.color = detectColor(u.Out)
		if u.color {
			u.renderer.SetColorProfile(termenv.ANSI)
		} else {
			u.renderer.SetColorProfile(termenv.Ascii)
		}
	case "always", "yes", "true", "on":
		u.color = true
		u.renderer.SetColorProfile(termenv.ANSI)
	case "never", "no", "false", "off":
		u.color = false
		u.renderer.SetColorProfile(termenv.Ascii)
	default:
		return fmt.Errorf("invalid color mode '%s' (use auto, always, or never)", mode)
	}
	return nil
}

// ColorEnabled reports whether colored output is active.
func (u *UI) ColorEnabled() bool { return u.color }

func detectColor(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	// EnvColorProfile honors NO_COLOR, CLICOLOR_FORCE, and TTY detection.
	return termenv.NewOutput(f).EnvColorProfile() != termenv.Ascii
}

func (u *UI) render(s lipgloss.Style, str string) string {
	if !u.color {
		return str
	}
	return s.Renderer(u.renderer).Render(str)
}

// Bold renders text in bold.
func (u *UI) Bold(s string) string {
	return u.render(lipgloss.NewStyle().Bold(true), s)
}

// Accent renders highlighted text.
func (u *UI) Accent(s string) string {
	return u.render(lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("6")), s)
}

// Header renders table header text.
func (u *UI) Header(s string) string {
	return u.render(lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("6")), s)
}

// Success renders success text in green.
func (u *UI) Success(s string) string {
	return u.render(lipgloss.NewStyle().Foreground(lipgloss.Color("2")), s)
}

// Warn renders warning text in yellow.
func (u *UI) Warn(s string) string {
	return u.render(lipgloss.NewStyle().Foreground(lipgloss.Color("3")), s)
}

// Error renders error text in red bold.
func (u *UI) Error(s string) string {
	return u.render(lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("1")), s)
}

// Info renders informational text in blue.
func (u *UI) Info(s string) string {
	return u.render(lipgloss.NewStyle().Foreground(lipgloss.Color("4")), s)
}

// Dim renders secondary text.
func (u *UI) Dim(s string) string {
	return u.render(lipgloss.NewStyle().Faint(true), s)
}

// Printf writes a line to stdout.
func (u *UI) Printf(format string, args ...any) {
	fmt.Fprintf(u.Out, format+"\n", args...)
}

// Successf prints a green line to stdout.
func (u *UI) Successf(format string, args ...any) {
	fmt.Fprintln(u.Out, u.Success(fmt.Sprintf(format, args...)))
}

// Infof prints a blue line to stdout.
func (u *UI) Infof(format string, args ...any) {
	fmt.Fprintln(u.Out, u.Info(fmt.Sprintf(format, args...)))
}

// Warnf prints a yellow line to stderr.
func (u *UI) Warnf(format string, args ...any) {
	fmt.Fprintln(u.Err, u.Warn(fmt.Sprintf(format, args...)))
}

// Errorf prints a red line to stderr.
func (u *UI) Errorf(format string, args ...any) {
	fmt.Fprintln(u.Err, u.Error(fmt.Sprintf(format, args...)))
}
