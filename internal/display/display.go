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
	"runtime"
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
// supports Hyprland, Sway, wlr-randr, and XRandR (including XWayland) on
// Linux, system_profiler on macOS, and PowerShell/CIM on Windows. Detection is
// best-effort and returns an error when no supported display server can be
// queried.
func Detect() (Info, error) {
	type detector struct {
		name string
		fn   func() (Info, error)
	}
	var detectors []detector
	switch runtime.GOOS {
	case "darwin":
		detectors = []detector{
			{"macos", detectMacOS},
		}
	case "windows":
		detectors = []detector{
			{"windows", detectWindows},
		}
	default:
		detectors = []detector{
			{"hyprland", detectHyprland},
			{"sway", detectSway},
			{"wlr-randr", detectWlrRandr},
			{"xrandr", detectXrandr},
		}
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
	dimensionsRE     = regexp.MustCompile(`(\d+)\s*[xX]\s*(\d+)`)
	macDisplayBounds = regexp.MustCompile(`(-?\d+)\s*,\s*(-?\d+)\s*,\s*(-?\d+)\s*,\s*(-?\d+)`)
)

type macDisplay struct {
	Name            string `json:"_name"`
	Main            string `json:"spdisplays_main"`
	Online          string `json:"spdisplays_online"`
	Resolution      string `json:"spdisplays_resolution"`
	AltResolution   string `json:"_spdisplays_resolution"`
	PixelResolution string `json:"spdisplays_pixelresolution"`
	Pixels          string `json:"_spdisplays_pixels"`
	Retina          string `json:"spdisplays_retina"`
}

type macGPU struct {
	Displays []macDisplay `json:"spdisplays_ndrvs"`
}

type macProfiler struct {
	GPUs []macGPU `json:"SPDisplaysDataType"`
}

func (d macDisplay) info() (Info, bool) {
	logicalW, logicalH := parseDimensions(d.Resolution)
	if !validSize(logicalW, logicalH) {
		logicalW, logicalH = parseDimensions(d.AltResolution)
	}
	pixelW, pixelH := parseDimensions(d.PixelResolution)
	if !validSize(pixelW, pixelH) {
		pixelW, pixelH = parseDimensions(d.Pixels)
	}
	retina := isYes(d.Retina)
	if !validSize(pixelW, pixelH) && !validSize(logicalW, logicalH) {
		return Info{}, false
	}
	info := Info{}
	switch {
	case validSize(pixelW, pixelH):
		info.Width, info.Height = pixelW, pixelH
		if validSize(logicalW, logicalH) {
			if scale := float64(pixelW) / float64(logicalW); scale >= 1 {
				info.Scale = scale
			}
		} else if retina {
			info.Scale = 2
		}
	case validSize(logicalW, logicalH):
		info.Width, info.Height = logicalW, logicalH
		if retina {
			info.Scale = 2
		} else {
			info.Scale = 1
		}
	}
	return info, true
}

func parseDimensions(s string) (int, int) {
	m := dimensionsRE.FindStringSubmatch(s)
	if len(m) != 3 {
		return 0, 0
	}
	w, errW := strconv.Atoi(m[1])
	h, errH := strconv.Atoi(m[2])
	if errW != nil || errH != nil {
		return 0, 0
	}
	return w, h
}

func isYes(s string) bool {
	s = strings.TrimSpace(s)
	return strings.EqualFold(s, "yes") || strings.EqualFold(s, "true") || strings.EqualFold(s, "spdisplays_yes")
}

func isNo(s string) bool {
	s = strings.TrimSpace(s)
	return strings.EqualFold(s, "no") || strings.EqualFold(s, "false") || strings.EqualFold(s, "spdisplays_no")
}

func selectMacDisplay(displays []macDisplay) (Info, error) {
	// Prefer the main display, then any online display, then any display with
	// usable dimensions. Explicitly offline displays are skipped.
	for pass := 0; pass < 3; pass++ {
		for _, d := range displays {
			if isNo(d.Online) {
				continue
			}
			if pass == 0 && !isYes(d.Main) {
				continue
			}
			if pass == 1 && isYes(d.Main) {
				continue
			}
			if info, ok := d.info(); ok {
				return info, nil
			}
		}
	}
	return Info{}, errors.New("no active display in system_profiler output")
}

func parseMacOSJSON(data []byte) ([]macDisplay, error) {
	var displays []macDisplay
	var profiler macProfiler
	if err := json.Unmarshal(data, &profiler); err == nil {
		for _, gpu := range profiler.GPUs {
			displays = append(displays, gpu.Displays...)
		}
	} else if err := json.Unmarshal(data, &displays); err != nil {
		var gpus []macGPU
		if err2 := json.Unmarshal(data, &gpus); err2 != nil {
			return nil, err
		}
		for _, gpu := range gpus {
			displays = append(displays, gpu.Displays...)
		}
	}
	if len(displays) == 0 {
		return nil, errors.New("no displays in system_profiler output")
	}
	return displays, nil
}

func parseMacOSTextDisplays(data []byte) []macDisplay {
	var displays []macDisplay
	var current macDisplay
	haveBlock := false
	flush := func() {
		if haveBlock {
			displays = append(displays, current)
			current = macDisplay{}
			haveBlock = false
		}
	}
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasSuffix(trimmed, ":") {
			flush()
			continue
		}
		key, value, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		switch key {
		case "main display":
			current.Main = value
			haveBlock = true
		case "online":
			current.Online = value
			haveBlock = true
		case "resolution":
			current.PixelResolution = value
			if strings.Contains(strings.ToLower(value), "retina") {
				current.Retina = "yes"
			}
			haveBlock = true
		case "ui looks like":
			current.Resolution = value
			haveBlock = true
		case "display type":
			if strings.Contains(strings.ToLower(value), "retina") {
				current.Retina = "yes"
			}
			haveBlock = true
		}
	}
	flush()
	return displays
}

func parseMacOS(data []byte) (Info, error) {
	displays, jsonErr := parseMacOSJSON(data)
	if jsonErr == nil {
		info, err := selectMacDisplay(displays)
		if err == nil {
			return info, nil
		}
		jsonErr = err
	}
	if textDisplays := parseMacOSTextDisplays(data); len(textDisplays) > 0 {
		info, err := selectMacDisplay(textDisplays)
		if err == nil {
			return info, nil
		}
		jsonErr = err
	}
	return Info{}, fmt.Errorf("parse system_profiler display output: %w", jsonErr)
}

func detectMacOS() (Info, error) {
	var spErr error
	if out, err := runCommand("system_profiler", "SPDisplaysDataType", "-json"); err != nil {
		spErr = err
	} else if info, err := parseMacOS(out); err != nil {
		spErr = err
	} else {
		return info, nil
	}

	// Fall back to Finder's logical desktop bounds if system_profiler is
	// unavailable or its output cannot be parsed.
	out, err := runCommand("osascript", "-e", `tell application "Finder" to get bounds of window of desktop`)
	if err != nil {
		return Info{}, fmt.Errorf("system_profiler: %v; osascript: %v", spErr, err)
	}
	info, err := parseMacOSBounds(out)
	if err != nil {
		return Info{}, fmt.Errorf("system_profiler: %v; osascript: %v", spErr, err)
	}
	return info, nil
}

func parseMacOSBounds(data []byte) (Info, error) {
	m := macDisplayBounds.FindStringSubmatch(string(data))
	if len(m) != 5 {
		return Info{}, errors.New("parse desktop bounds: expected four coordinates")
	}
	values := make([]int, 4)
	for i := range values {
		v, err := strconv.Atoi(m[i+1])
		if err != nil {
			return Info{}, fmt.Errorf("parse desktop bounds: %w", err)
		}
		values[i] = v
	}
	w := values[2] - values[0]
	h := values[3] - values[1]
	if !validSize(w, h) {
		return Info{}, fmt.Errorf("parse desktop bounds: invalid size %dx%d", w, h)
	}
	return Info{Width: w, Height: h, Scale: 1}, nil
}

const windowsDisplayScript = `$ErrorActionPreference = 'Stop'
$vc = Get-CimInstance Win32_VideoController -ErrorAction SilentlyContinue | Where-Object { $_.CurrentHorizontalResolution -gt 0 -and $_.CurrentVerticalResolution -gt 0 } | Select-Object -First 1
if ($null -eq $vc) { exit 1 }
$dpi = 0
try { $dpi = [double](Get-ItemProperty 'HKCU:\Control Panel\Desktop\WindowMetrics' -Name AppliedDPI -ErrorAction Stop).AppliedDPI } catch {}
if (-not $dpi -or $dpi -le 0) {
  try { $dpi = [double](Get-ItemProperty 'HKCU:\Control Panel\Desktop' -Name LogPixels -ErrorAction Stop).LogPixels } catch {}
}
if (-not $dpi -or $dpi -le 0) { $dpi = 96 }
[pscustomobject]@{ width = [int]$vc.CurrentHorizontalResolution; height = [int]$vc.CurrentVerticalResolution; dpi = $dpi } | ConvertTo-Json -Compress`

type windowsDisplay struct {
	Width  int     `json:"width"`
	Height int     `json:"height"`
	DPI    float64 `json:"dpi"`
	Scale  float64 `json:"scale"`
}

func parseWindows(data []byte) (Info, error) {
	trimmed := strings.TrimSpace(strings.TrimPrefix(string(data), "\ufeff"))
	if !strings.HasPrefix(trimmed, "{") && !strings.HasPrefix(trimmed, "[") {
		if idx := strings.Index(trimmed, "{"); idx >= 0 {
			trimmed = trimmed[idx:]
		}
	}
	var raw windowsDisplay
	if err := json.Unmarshal([]byte(trimmed), &raw); err != nil {
		var list []windowsDisplay
		if errList := json.Unmarshal([]byte(trimmed), &list); errList != nil {
			return Info{}, fmt.Errorf("parse Windows display output: %w", err)
		}
		found := false
		for _, item := range list {
			if validSize(item.Width, item.Height) {
				raw = item
				found = true
				break
			}
		}
		if !found {
			return Info{}, errors.New("no active display in Windows display output")
		}
	}
	if !validSize(raw.Width, raw.Height) {
		return Info{}, fmt.Errorf("invalid Windows display size %dx%d", raw.Width, raw.Height)
	}
	scale := raw.Scale
	if scale <= 0 && raw.DPI > 0 {
		scale = raw.DPI / 96
	}
	if scale < 0 {
		scale = 0
	}
	return Info{Width: raw.Width, Height: raw.Height, Scale: scale}, nil
}

func detectWindows() (Info, error) {
	var errs []string
	for _, shell := range []string{"powershell", "powershell.exe", "pwsh"} {
		out, err := runCommand(shell, "-NoProfile", "-NonInteractive", "-Command", windowsDisplayScript)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", shell, err))
			continue
		}
		info, err := parseWindows(out)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", shell, err))
			continue
		}
		return info, nil
	}
	return Info{}, errors.New(strings.Join(errs, "; "))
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
