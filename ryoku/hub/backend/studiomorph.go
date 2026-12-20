package main

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

var studioMorphNumber = regexp.MustCompile(`^[+-]?(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:[Ee][+-]?[0-9]+)?`)

// A morph samples one continuous outline. Multiple move commands would join
// disconnected contours with a visible line. Leave ordinary SVG layers alone.
func studioMorphContour(data string) bool {
	if len(data) > studioPathLimit || !studioPathPattern.MatchString(data) {
		return false
	}
	sizes := map[byte]int{'M': 2, 'L': 2, 'H': 1, 'V': 1, 'C': 6, 'S': 4, 'Q': 4, 'T': 2, 'A': 7}
	rest := strings.TrimSpace(strings.ToUpper(data))
	values := 0
	for rest != "" {
		cmd := rest[0]
		rest = strings.TrimSpace(rest[1:])
		if cmd == 'Z' {
			return rest == "" && values > 2
		}
		size := sizes[cmd]
		if size == 0 || cmd == 'M' && values != 0 {
			return false
		}
		n := 0
		for rest != "" {
			token := studioMorphNumber.FindString(rest)
			if token == "" {
				break
			}
			if cmd == 'A' && (n%7 == 3 || n%7 == 4) {
				// SVG permits adjacent arc flags, as in "0 01-5".
				if token[0] != '0' && token[0] != '1' {
					return false
				}
				token = token[:1]
			}
			v, err := strconv.ParseFloat(token, 64)
			if err != nil || math.Abs(v) > 1e6 {
				return false
			}
			n++
			rest = strings.TrimSpace(rest[len(token):])
			if strings.HasPrefix(rest, ",") {
				rest = strings.TrimSpace(rest[1:])
				if !studioMorphNumber.MatchString(rest) {
					return false
				}
			}
		}
		if n == 0 || n%size != 0 {
			return false
		}
		values += n
	}
	return values > 2
}

func studioMorphClosed(data string) bool {
	return strings.HasSuffix(strings.TrimSpace(strings.ToUpper(data)), "Z")
}
