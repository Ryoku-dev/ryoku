package store

import (
	"bytes"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Limits on what an item holds.
const (
	MaxValue      = 64 << 10
	maxLabel      = 100
	maxNote       = 200
	maxPath       = 4096
	maxBindings   = 32
	maxTitle      = 200
	maxPrefix     = 64
	maxPathPrefix = 512
	maxSubject    = 256
)

var (
	nameRule      = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,63}$`)
	slugRule      = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	headerRule    = regexp.MustCompile("^[A-Za-z0-9!#$%&'*+.^_`|~-]{1,64}$")
	queryRule     = regexp.MustCompile(`^[A-Za-z0-9._~-]{1,64}$`)
	appIDRule     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,254}$`)
	bindingIDRule = regexp.MustCompile(`^b-[0-9a-f]{16}$`)
	controlChars  = func(r rune) bool { return r < 0x20 || r == 0x7f }
)

// Errors here and everywhere in the store state the rule that was broken,
// never the text that broke it, so nothing a caller sends is echoed back.

// nameRuleText is the rule CheckName enforces.
const nameRuleText = "A name must be 2 to 64 capitals, digits and _, starting with a capital, such as GITHUB_TOKEN."

// CheckName refuses a variable or key name a program could not read as an
// environment name, such as GITHUB_TOKEN.
func CheckName(name string) error {
	if !nameRule.MatchString(name) {
		return invalid(nameRuleText)
	}
	return nil
}

// CheckSetName refuses a set name that could not appear in an oni://set/
// reference.
func CheckSetName(name string) error {
	if !slugRule.MatchString(name) {
		return invalid("A set name must be 1 to 64 lower-case letters, digits, dots, dashes and _, starting with a letter or digit.")
	}
	return nil
}

func checkProvider(id string) error {
	if !slugRule.MatchString(id) {
		return invalid("A provider id must be 1 to 64 lower-case letters, digits, dots, dashes and _, starting with a letter or digit.")
	}
	return nil
}

// oneLine reports text of at most limit characters without a line break or
// another control character.
func oneLine(text string, limit int) bool {
	return utf8.ValidString(text) && utf8.RuneCountInString(text) <= limit && !strings.ContainsFunc(text, controlChars)
}

func checkLabel(label string) error {
	if label == "" || strings.TrimSpace(label) != label || !oneLine(label, maxLabel) {
		return invalid("A login's label must be one line of 1 to %d characters without spaces at its ends.", maxLabel)
	}
	return nil
}

// pasted drops the line break a paste leaves at a value's end.
func pasted(value []byte) []byte { return bytes.TrimRight(value, "\r\n") }

// checkVariableValue keeps what an environment can carry: anything but a
// NUL byte, empty included.
func checkVariableValue(value []byte) error {
	if len(value) > MaxValue {
		return invalid("A value may be at most 64 KiB.")
	}
	if bytes.IndexByte(value, 0) >= 0 {
		return invalid("A variable's value cannot hold a NUL byte.")
	}
	return nil
}

// checkSecretText keeps what a request header or a keyboard can carry: one
// line of text without control characters.
func checkSecretText(value []byte, what string, required bool) error {
	if len(value) == 0 {
		if required {
			return invalid("The %s is empty.", what)
		}
		return nil
	}
	if len(value) > MaxValue {
		return invalid("The %s may be at most 64 KiB.", what)
	}
	if !utf8.Valid(value) || bytes.ContainsFunc(value, controlChars) {
		return invalid("The %s holds a line break or another control character, which cannot be sent or typed.", what)
	}
	return nil
}

// checkSubject keeps a requester, target or session name short and on one
// line, so an event or grant never grows without bound.
func checkSubject(text, what string) error {
	if !oneLine(text, maxSubject) {
		return invalid("The %s must be one line of at most %d characters.", what, maxSubject)
	}
	return nil
}
