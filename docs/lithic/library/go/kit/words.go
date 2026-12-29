package kit

import "strings"

// Words is the app's translator, set once before its first frame. Nil keeps
// every word as written.
var Words func(string) string

func word(english string) string {
	if Words != nil {
		if translated := Words(english); translated != "" {
			return translated
		}
	}
	return english
}

// wordf fills the one %s by hand: a value may hold a percent sign, and a
// translation may have lost its place.
func wordf(format, value string) string {
	filled := word(format)
	if !strings.Contains(filled, "%s") {
		filled = format
	}
	return strings.Replace(filled, "%s", value, 1)
}
