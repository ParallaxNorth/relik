// Package display detects the host's primary or focused monitor resolution
// and HiDPI characteristics.
package display

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

var runCommand = func(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).Output()
}

// Info describes the active host display.
type Info struct {
	Width    int
	Height   int
	Scale    float64 // logical compositor scale, 0 if unknown
	WidthMM  float64 // physical width in millimeters, 0 if unknown
	HeightMM float64 // physical height in millimeters, 0 if unknown
}

// DefaultScale recommends a NoVNC desktop scale for the display: 2 for 4K or
// similar HiDPI monitors, and 1 otherwise.
func (i Info) DefaultScale() int {
	if i.Scale >= 1.5 {
		return 2
	}
	if i.WidthMM > 0 && i.HeightMM > 0 {
		diagPX := math.Hypot(float64(i.Width), float64(i.Height))
		diagMM := math.Hypot(i.WidthMM, i.HeightMM)
		if diagMM > 0 {
			ppi := diagPX / (diagMM / 25.4)
			if ppi >= 140 {
				return 2
			}
		}
	}
	if i.Width >= 3840 && i.Height >= 2160 {
		return 2
	}
	return 1
}

// Detect returns information about the focused or primary host display. It
// supports Hyprland, Sway, wlr-randr, and XRandR (including XWayland).
// Detection is best-effort and returns an error when no supported display
// server can be queried.
func Detect() (Info, error) {
	detectors := []struct {
		name string
		fn   func() (Info, error)
	}{
		{"hyprland", detectHyprland},
		{"sway", detectSway},
		{"wlr-randr", detectWlrRandr},
		{"xrandr", detectXrandr},
	}
	var errs []string
	for _, d := range detectors {
		info, err := d.fn()
		if err == nil && validSize(info.Width, info.Height) {
			return info, nil
		}
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", d.name, err))
		}
	}
	return Info{}, fmt.Errorf("no supported display server found (%s)", strings.Join(errs, "; "))
}

type hyprMonitor struct {
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	PhysicalWidth  float64 `json:"physicalWidth"`
	PhysicalHeight float64 `json:"physicalHeight"`
	Scale          float64 `json:"scale"`
	Focused        bool    `json:"focused"`
	Disabled       bool    `json:"disabled"`
	MirrorOf       string  `json:"mirrorOf"`
}

func (m hyprMonitor) info() Info {
	return Info{
		Width:    m.Width,
		Height:   m.Height,
		Scale:    m.Scale,
		WidthMM:  m.PhysicalWidth,
		HeightMM: m.PhysicalHeight,
	}
}

func detectHyprland() (Info, error) {
	out, err := runCommand("hyprctl", "monitors", "-j")
	if err != nil {
		return Info{}, err
	}
	return parseHyprland(out)
}

func parseHyprland(data []byte) (Info, error) {
	var monitors []hyprMonitor
	if err := json.Unmarshal(data, &monitors); err != nil {
		return Info{}, fmt.Errorf("parse hyprctl monitors: %w", err)
	}
	for _, m := range monitors {
		if m.Focused && !m.Disabled && validSize(m.Width, m.Height) {
			return m.info(), nil
		}
	}
	for _, m := range monitors {
		if !m.Disabled && (m.MirrorOf == "" || m.MirrorOf == "none") && validSize(m.Width, m.Height) {
			return m.info(), nil
		}
	}
	for _, m := range monitors {
		if !m.Disabled && validSize(m.Width, m.Height) {
			return m.info(), nil
		}
	}
	return Info{}, errors.New("no active monitor in hyprctl output")
}

type swayOutput struct {
	Name        string  `json:"name"`
	Active      bool    `json:"active"`
	Focused     bool    `json:"focused"`
	Scale       float64 `json:"scale"`
	CurrentMode *struct {
		Width  int `json:"width"`
		Height int `json:"height"`
	} `json:"current_mode"`
	Rect struct {
		Width  int `json:"width"`
		Height int `json:"height"`
	} `json:"rect"`
}

func (o swayOutput) info() (Info, bool) {
	info := Info{Scale: o.Scale}
	if o.CurrentMode != nil && validSize(o.CurrentMode.Width, o.CurrentMode.Height) {
		info.Width = o.CurrentMode.Width
		info.Height = o.CurrentMode.Height
		return info, true
	}
	if validSize(o.Rect.Width, o.Rect.Height) {
		info.Width = o.Rect.Width
		info.Height = o.Rect.Height
		return info, true
	}
	return Info{}, false
}

func detectSway() (Info, error) {
	out, err := runCommand("swaymsg", "-t", "get_outputs")
	if err != nil {
		return Info{}, err
	}
	return parseSway(out)
}

func parseSway(data []byte) (Info, error) {
	var outputs []swayOutput
	if err := json.Unmarshal(data, &outputs); err != nil {
		return Info{}, fmt.Errorf("parse sway outputs: %w", err)
	}
	for _, o := range outputs {
		if o.Active && o.Focused {
			if info, ok := o.info(); ok {
				return info, nil
			}
		}
	}
	for _, o := range outputs {
		if o.Active {
			if info, ok := o.info(); ok {
				return info, nil
			}
		}
	}
	return Info{}, errors.New("no active output in sway output")
}

type wlrOutput struct {
	Name        string  `json:"name"`
	Enabled     bool    `json:"enabled"`
	Scale       float64 `json:"scale"`
	CurrentMode *struct {
		Width  int `json:"width"`
		Height int `json:"height"`
	} `json:"current_mode"`
	Modes []struct {
		Width     int  `json:"width"`
		Height    int  `json:"height"`
		Preferred bool `json:"preferred"`
	} `json:"modes"`
}

func (o wlrOutput) info() (Info, bool) {
	info := Info{Scale: o.Scale}
	if o.CurrentMode != nil && validSize(o.CurrentMode.Width, o.CurrentMode.Height) {
		info.Width = o.CurrentMode.Width
		info.Height = o.CurrentMode.Height
		return info, true
	}
	for _, m := range o.Modes {
		if m.Preferred && validSize(m.Width, m.Height) {
			info.Width = m.Width
			info.Height = m.Height
			return info, true
		}
	}
	return Info{}, false
}

func detectWlrRandr() (Info, error) {
	out, err := runCommand("wlr-randr", "--json")
	if err != nil {
		return Info{}, err
	}
	return parseWlrRandr(out)
}

func parseWlrRandr(data []byte) (Info, error) {
	var outputs []wlrOutput
	if err := json.Unmarshal(data, &outputs); err != nil {
		return Info{}, fmt.Errorf("parse wlr-randr output: %w", err)
	}
	for _, o := range outputs {
		if o.Enabled {
			if info, ok := o.info(); ok {
				return info, nil
			}
		}
	}
	return Info{}, errors.New("no enabled output in wlr-randr output")
}

var (
	xrandrConnectedLineRE = regexp.MustCompile(`(?m)^(\S+)\s+connected\s+(primary\s+)?(\d+)x(\d+)\+\d+\+\d+[^\n]*`)
	xrandrPhysicalRE      = regexp.MustCompile(`(\d+)mm\s+x\s+(\d+)mm`)
	xrandrScreenRE        = regexp.MustCompile(`current\s+(\d+)\s*x\s*(\d+)`)
)

func detectXrandr() (Info, error) {
	out, err := runCommand("xrandr", "--current")
	if err != nil {
		return Info{}, err
	}
	return parseXrandr(out)
}

func parseXrandr(data []byte) (Info, error) {
	matches := xrandrConnectedLineRE.FindAllStringSubmatch(string(data), -1)
	var first Info
	found := false
	for _, m := range matches {
		w, errW := strconv.Atoi(m[3])
		h, errH := strconv.Atoi(m[4])
		if errW != nil || errH != nil || !validSize(w, h) {
			continue
		}
		info := Info{Width: w, Height: h}
		if mm := xrandrPhysicalRE.FindStringSubmatch(m[0]); len(mm) == 3 {
			info.WidthMM, _ = strconv.ParseFloat(mm[1], 64)
			info.HeightMM, _ = strconv.ParseFloat(mm[2], 64)
		}
		if strings.TrimSpace(m[2]) == "primary" {
			return info, nil
		}
		if !found {
			first = info
			found = true
		}
	}
	if found {
		return first, nil
	}
	if m := xrandrScreenRE.FindStringSubmatch(string(data)); len(m) == 3 {
		w, errW := strconv.Atoi(m[1])
		h, errH := strconv.Atoi(m[2])
		if errW == nil && errH == nil && validSize(w, h) {
			return Info{Width: w, Height: h}, nil
		}
	}
	return Info{}, errors.New("no active mode in xrandr output")
}

func validSize(w, h int) bool {
	return w >= 320 && h >= 320 && w <= 16384 && h <= 16384
}
