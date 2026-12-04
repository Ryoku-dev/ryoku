package main

import (
	"path/filepath"
	"regexp"
	"strings"
)

var semanticHeading = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*#*\s*$`)

// Index metadata is untrusted too: only return passages and heading context
// that can be found in the securely opened, hash-checked source itself.
func semanticEntryInSource(entry semanticEntry, source []byte) bool {
	text := strings.ReplaceAll(strings.ReplaceAll(string(source), "\r\n", "\n"), "\r", "\n")
	for start := 0; start <= len(text); {
		i := strings.Index(text[start:], entry.Text)
		if i < 0 {
			return false
		}
		pos := start + i
		if semanticHeadingAt(text[:pos], entry.Source) == entry.Heading {
			return true
		}
		start = pos + 1
	}
	return false
}

func semanticHeadingAt(prefix, source string) string {
	type heading struct {
		level int
		title string
	}
	var headings []heading
	var fence byte
	var fenceLength int
	for _, line := range strings.Split(prefix, "\n") {
		trimmed := strings.TrimLeft(line, " \t")
		if len(trimmed) >= 3 && (trimmed[0] == '`' || trimmed[0] == '~') {
			n := 0
			for n < len(trimmed) && trimmed[n] == trimmed[0] {
				n++
			}
			if n >= 3 {
				if fence == 0 {
					fence, fenceLength = trimmed[0], n
				} else if fence == trimmed[0] && n >= fenceLength {
					fence = 0
				}
				continue
			}
		}
		if fence != 0 {
			continue
		}
		match := semanticHeading.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		level := len(match[1])
		for len(headings) > 0 && headings[len(headings)-1].level >= level {
			headings = headings[:len(headings)-1]
		}
		headings = append(headings, heading{level, match[2]})
	}
	if len(headings) == 0 {
		return filepath.ToSlash(source)
	}
	parts := make([]string, len(headings))
	for i, h := range headings {
		parts[i] = h.title
	}
	return strings.Join(parts, " > ")
}
