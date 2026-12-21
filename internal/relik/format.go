package relik

import (
	"fmt"
	"strings"
)

var sizeUnits = []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}

// HumanSize formats a byte count using IEC units, similar to
// `numfmt --to=iec-i --suffix=B`.
func HumanSize(n int64) string {
	if n < 0 {
		return "?"
	}
	if n < 1024 {
		return fmt.Sprintf("%dB", n)
	}
	value := float64(n)
	unit := 0
	for value >= 1024 && unit < len(sizeUnits)-1 {
		value /= 1024
		unit++
	}
	if value < 10 {
		return fmt.Sprintf("%.1f%s", value, sizeUnits[unit])
	}
	return fmt.Sprintf("%.0f%s", value, sizeUnits[unit])
}

// FormatCreated trims a docker timestamp to "YYYY-MM-DD HH:MM:SS".
func FormatCreated(s string) string {
	if len(s) > 19 {
		s = s[:19]
	}
	return strings.Replace(s, "T", " ", 1)
}
