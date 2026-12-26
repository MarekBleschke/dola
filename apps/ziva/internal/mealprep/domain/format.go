package domain

import (
	"fmt"
	"math"
	"strings"
)

// formatNumber formats a float64 for display with the specified number of
// decimal places. Integer values are rendered without decimals.
func formatNumber(v float64, decimals int) string {
	multiplier := math.Pow(10, float64(decimals))
	rounded := math.Round(v*multiplier) / multiplier
	if rounded == math.Trunc(rounded) {
		return fmt.Sprintf("%d", int(rounded))
	}
	s := fmt.Sprintf("%.*f", decimals, rounded)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	return s
}

// FormatMacro formats nutritional values with 1 decimal place.
func FormatMacro(v float64) string {
	return formatNumber(v, 1)
}

// FormatAmount formats ingredient amounts with 2 decimal places.
func FormatAmount(v float64) string {
	return formatNumber(v, 2)
}

// FormatServings formats serving counts for display.
// Whole numbers are rendered without decimals; fractions use %g with six significant digits.
func FormatServings(f float64) string {
	if f == math.Trunc(f) {
		return fmt.Sprintf("%.0f", f)
	}
	return fmt.Sprintf("%.6g", f)
}
