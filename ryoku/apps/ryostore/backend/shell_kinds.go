package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// componentKind is one row of the shell's components.json, the only list of
// the part kinds an item can provide and a user can select.
type componentKind struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Family string `json:"family"`
	Select struct {
		File string `json:"file"`
		Key  string `json:"key"`
	} `json:"select"`
	// Builtin is the selection meaning Ryoku's own; an empty selection means it too.
	Builtin string `json:"builtin"`
	Route   string `json:"route"`
	// Owns is the Ryoku surface a selected contribution of this kind replaces.
	Owns     string `json:"owns"`
	HubPage  string `json:"hubPage"`
	Contract int    `json:"contract"`
}

var componentKindIDPattern = regexp.MustCompile(`^[a-z][A-Za-z0-9]*$`)

var componentFamilies = map[string]bool{
	"bar": true, "surface": true, "controller": true, "widgets": true, "lock": true, "data": true,
}

var componentSelectFiles = map[string]bool{"shell": true, "launcher": true, "widgets": true, "none": true}

func componentKindsPath() string {
	return filepath.Join(shellConfigRoot(), "components.json")
}

// loadComponentKinds reads components.json from the shell config root, the
// same way the launcher catalogue is read, and checks every row.
func loadComponentKinds() ([]componentKind, error) {
	raw, err := os.ReadFile(componentKindsPath())
	if err != nil {
		return nil, fmt.Errorf("read component kinds: %w", err)
	}
	var kinds []componentKind
	if err := decodeOneJSON(raw, &kinds); err != nil || kinds == nil {
		if err == nil {
			err = fmt.Errorf("expected an array")
		}
		return nil, fmt.Errorf("components.json: %w", err)
	}
	seen := map[string]bool{}
	for _, kind := range kinds {
		switch {
		case !componentKindIDPattern.MatchString(kind.ID) || seen[kind.ID]:
			return nil, fmt.Errorf("components.json: invalid kind id %q", kind.ID)
		case !componentFamilies[kind.Family]:
			return nil, fmt.Errorf("components.json: kind %s has invalid family %q", kind.ID, kind.Family)
		case !componentSelectFiles[kind.Select.File]:
			return nil, fmt.Errorf("components.json: kind %s has invalid select file %q", kind.ID, kind.Select.File)
		case (kind.Select.File == "shell" || kind.Select.File == "launcher") && (kind.Select.Key == "" || strings.Count(kind.Select.Key, ".") > 1):
			return nil, fmt.Errorf("components.json: kind %s has invalid select key %q", kind.ID, kind.Select.Key)
		case kind.Owns != "" && !shellOwnedSurfaces[kind.Owns]:
			return nil, fmt.Errorf("components.json: kind %s owns unknown surface %q", kind.ID, kind.Owns)
		}
		seen[kind.ID] = true
	}
	return kinds, nil
}

func componentKindsByID(kinds []componentKind) map[string]componentKind {
	byID := make(map[string]componentKind, len(kinds))
	for _, kind := range kinds {
		byID[kind.ID] = kind
	}
	return byID
}

// selection is the one setting a kind is chosen by, false for kinds chosen
// per widget (widgets) or never chosen (data). The fallback is the builtin.
func (kind componentKind) selection() (productSelection, bool) {
	var path func() string
	switch kind.Select.File {
	case "shell":
		path = defaultShellConfigPath
	case "launcher":
		path = defaultLauncherConfigPath
	default:
		return productSelection{}, false
	}
	setting := productSelection{path: path, key: kind.Select.Key, fallback: kind.Builtin}
	if object, key, nested := strings.Cut(kind.Select.Key, "."); nested {
		setting.object, setting.key = object, key
	}
	return setting, true
}

// requirementName is how shells-require names the kind's setting: the
// shell.json key, the other file's name and key, or the kind id.
func (kind componentKind) requirementName() string {
	switch kind.Select.File {
	case "shell":
		return kind.Select.Key
	case "launcher":
		return kind.Select.File + "." + kind.Select.Key
	}
	return kind.ID
}

// validateShellContributions checks every [[provides.<kind>]] row against the
// kinds table and [shell.preset] against what the item provides.
func validateShellContributions(label string, shell ShellManifest) error {
	if len(shell.Provides) == 0 && len(shell.Preset) == 0 {
		return nil
	}
	kinds, err := loadComponentKinds()
	if err != nil {
		return fmt.Errorf("%s: %w", label, err)
	}
	byID := componentKindsByID(kinds)
	seen := map[string]bool{}
	for kindID, rows := range shell.Provides {
		kind, known := byID[kindID]
		if !known {
			return fmt.Errorf("%s: unknown contribution kind %q", label, kindID)
		}
		if kind.Family == "bar" {
			return fmt.Errorf("%s: a bar is the item's [shell] entry, not a %s contribution", label, kindID)
		}
		for _, row := range rows {
			if err := validateShellScreenshots(label, row.Screenshots); err != nil {
				return err
			}
			if !productIDPattern.MatchString(row.ID) || seen[kindID+"/"+row.ID] || !validShellContribution(kind, row) {
				return fmt.Errorf("%s: invalid %s contribution %q", label, kindID, row.ID)
			}
			seen[kindID+"/"+row.ID] = true
		}
	}
	for kindID, id := range shell.Preset {
		_, selectable := byID[kindID].selection()
		if !selectable || !seen[kindID+"/"+id] {
			return fmt.Errorf("%s: preset %s %q is not provided by this item", label, kindID, id)
		}
	}
	return nil
}

func validShellContribution(kind componentKind, row ShellContribution) bool {
	optional := func(value string) bool { return value == "" || validProductPath(value) }
	if !optional(row.Preview) || !optional(row.Options) || !optional(row.Roster) || !validPartGate(row.WindowManager, row.Paths) {
		return false
	}
	switch kind.Family {
	case "widgets":
		return validProductPath(row.Widget) && row.Entry == "" && row.File == ""
	case "data":
		// a declarative file under data/, or (settings) an embedded page entry
		if row.File != "" {
			return row.Entry == "" && validProductPath(row.File) && strings.HasPrefix(row.File, "data/")
		}
		return validProductPath(row.Entry)
	}
	if row.Options != "" && (!strings.HasPrefix(row.Options, "qml/") || !strings.HasSuffix(row.Options, ".qml")) {
		return false
	}
	return row.Name != "" && validProductPath(row.Entry) && row.File == "" && row.Widget == "" && row.Roster == ""
}
