package main

// profile get|set|unset: the card's own settings in profile.json, by path, held to the same
// checks an imported profile is.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

func profileRead() (map[string]any, error) {
	raw, err := readProfileFile(profileConfigPath(), maxProfileBytes)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	doc := map[string]any{}
	if err = json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("profile.json is not valid JSON: %w", err)
	}
	return doc, nil
}

func profileGet(path string) (any, error) {
	doc, err := profileRead()
	if err != nil {
		return nil, err
	}
	var at any = doc
	for _, name := range strings.FieldsFunc(path, func(r rune) bool { return r == '.' }) {
		next, ok := studioStep(at, name)
		if !ok {
			return nil, studioNoSetting(path, at)
		}
		at = next
	}
	return at, nil
}

func profileWrite(doc map[string]any) error {
	raw, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	if _, err = validateProfile(raw); err != nil {
		return err
	}
	var pretty bytes.Buffer
	if err = json.Indent(&pretty, raw, "", "  "); err != nil {
		return err
	}
	pretty.WriteByte('\n')
	return atomicWrite(profileConfigPath(), pretty.Bytes(), 0o644)
}

// profileSet takes path=value pairs. A value is JSON where it reads as JSON and words otherwise;
// text stays text, so a name may be a number
func profileSet(pairs []string) error {
	doc, err := profileRead()
	if err != nil {
		return err
	}
	for _, pair := range pairs {
		path, typed, ok := strings.Cut(pair, "=")
		names := strings.Split(path, ".")
		if !ok || len(names) > 2 || path == "" {
			return fmt.Errorf("%q: write settings as path=value, as in hero.zoom=1.4", pair)
		}
		var value any = typed
		list := path == "text.epithets" || path == "text.verse"
		if names[0] != "text" || list {
			var v any
			if json.Unmarshal([]byte(typed), &v) == nil {
				value = v
			} else if list {
				return fmt.Errorf(`%s takes a JSON list, as in ["One","Two"]`, path)
			}
		}
		at := doc
		if len(names) == 2 {
			part, ok := doc[names[0]].(map[string]any)
			if !ok {
				part = map[string]any{}
				doc[names[0]] = part
			}
			at = part
		}
		at[names[len(names)-1]] = value
	}
	return profileWrite(doc)
}

// profileReset returns the card to Ryoku's own choices. The card's settings are the whole
// document, so the stock profile is an empty one, the same the classic editor's Back to stock
// wrote. The picture files stay: undo restores the words and framing, never bytes.
func profileReset() error {
	return profileWrite(map[string]any{})
}

// profileUnset goes back to Ryoku's own choice for a setting
func profileUnset(path string) error {
	doc, err := profileRead()
	if err != nil {
		return err
	}
	if err = studioUnset(doc, path); err != nil {
		return err
	}
	return profileWrite(doc)
}
