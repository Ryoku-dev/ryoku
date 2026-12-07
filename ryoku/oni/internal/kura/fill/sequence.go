package fill

import (
	"errors"
	"fmt"
)

// Step is one action of a fill: either Text to type or a Key to press.
type Step struct {
	Text []byte
	Key  string
}

// Sequence returns the steps that fill field. The steps share the given
// slices rather than copying them, so the caller's clear reaches every copy.
func Sequence(field string, username, password, code []byte) ([]Step, error) {
	need := func(value []byte, what string) error {
		if len(value) == 0 {
			return fmt.Errorf("This login has no %s to type.", what)
		}
		return nil
	}
	switch field {
	case "username":
		if err := need(username, "username"); err != nil {
			return nil, err
		}
		return []Step{{Text: username}}, nil
	case "password":
		if err := need(password, "password"); err != nil {
			return nil, err
		}
		return []Step{{Text: password}}, nil
	case "code":
		if err := need(code, "one-time code"); err != nil {
			return nil, err
		}
		return []Step{{Text: code}}, nil
	case "both":
		if err := need(username, "username"); err != nil {
			return nil, err
		}
		if err := need(password, "password"); err != nil {
			return nil, err
		}
		return []Step{{Text: username}, {Key: "Tab"}, {Text: password}}, nil
	}
	return nil, errors.New("A login field is username, password, code or both.")
}
