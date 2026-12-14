package design

import (
	"strconv"
	"strings"
)

// For returns everything s says, shared and read only; an unknown style is Lithic.
func For(s Style) *Spec {
	if int(s) < len(specs) {
		return &specs[s]
	}
	return &specs[Lithic]
}

// Part holds a part's corner to half its shorter side (Lithic.partCorner): 999 in a style
// file makes a pill.
func Part(corner, width, height float32) float32 {
	return min(corner, max(0, min(width, height))/2)
}

// Paint reads one paint of a Spec for dark or light: the role it names and its alpha. A
// paint reads "role", "role@alpha", "none" (an empty role) or "dark|light" of those.
func Paint(paint string, dark bool) (role string, alpha float32) {
	if night, day, ok := strings.Cut(paint, "|"); ok {
		paint = night
		if !dark {
			paint = day
		}
	}
	role, share, ok := strings.Cut(paint, "@")
	if role == "none" {
		return "", 0
	}
	if !ok {
		return role, 1
	}
	value, _ := strconv.ParseFloat(share, 32)
	return role, float32(value)
}
