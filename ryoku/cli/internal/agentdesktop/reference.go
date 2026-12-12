package agentdesktop

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"ryoku-cli/internal/sys"
)

type referenceGroup struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type referenceCommand struct {
	ID          string   `json:"id"`
	Group       string   `json:"group"`
	Title       string   `json:"title"`
	Command     string   `json:"command"`
	Description string   `json:"description"`
	Tool        string   `json:"tool"`
	Level       string   `json:"level,omitempty"`
	Requires    string   `json:"requires,omitempty"`
	Editions    []string `json:"editions,omitempty"`
	Compositors []string `json:"compositors,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Privileged  bool     `json:"privileged,omitempty"`
	Danger      bool     `json:"danger,omitempty"`
}

type reference struct {
	Groups   []referenceGroup   `json:"groups"`
	Commands []referenceCommand `json:"commands"`
	Total    int                `json:"total"`
}

func runReference(args []string, encoder *json.Encoder) error {
	flags := flag.NewFlagSet("ryoku agent reference", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	all := flags.Bool("all", false, "include every matching entry")
	if err := flags.Parse(args); err != nil {
		return err
	}
	query := strings.Join(flags.Args(), " ")
	if len(query) > 240 {
		return errors.New("use a search query under 240 characters")
	}
	book, err := installedReference()
	if err != nil {
		return err
	}
	return encoder.Encode(book.match(query, *all))
}

func installedReference() (reference, error) {
	const current = "quickshell/shell/modules/kit/sections/commands/catalog"
	const legacy = "quickshell/keys/commands/catalog"
	for _, root := range []string{sys.ConfigHome(), sys.BaseConfigDir()} {
		for _, layout := range []string{current, legacy} {
			book, err := readReference(filepath.Join(root, layout))
			if !errors.Is(err, os.ErrNotExist) {
				return book, err
			}
		}
	}
	return reference{}, errors.New("the Ryoku command reference from Kit is unavailable")
}

func readReference(directory string) (reference, error) {
	var index struct {
		Schema    int `json:"schema"`
		Libraries []struct {
			ID     string           `json:"id"`
			Groups []referenceGroup `json:"groups"`
		} `json:"libraries"`
	}
	book := reference{Groups: []referenceGroup{}, Commands: []referenceCommand{}}
	if err := readCatalogFile(directory, "index.json", &index); err != nil {
		return book, err
	}
	if index.Schema != 1 {
		return book, errors.New("the Kit command reference has an unsupported index")
	}
	groups := make(map[string]bool)
	for _, library := range index.Libraries {
		if library.ID != "ryoku" {
			continue
		}
		for _, group := range library.Groups {
			if group.ID != "" && group.Label != "" && !groups[group.ID] {
				groups[group.ID] = true
				book.Groups = append(book.Groups, group)
			}
		}
	}
	if len(groups) == 0 {
		return book, errors.New("the Kit command reference has no Ryoku groups")
	}
	seen := make(map[string]bool)
	for _, filename := range []string{"ryoku-cli.json", "ryoku-tools.json"} {
		var file struct {
			Schema   int                `json:"schema"`
			Library  string             `json:"library"`
			Commands []referenceCommand `json:"commands"`
		}
		if err := readCatalogFile(directory, filename, &file); err != nil {
			return book, err
		}
		if file.Schema != 1 || file.Library != "ryoku" {
			return book, fmt.Errorf("unsupported Kit command catalog %s", filename)
		}
		for _, row := range file.Commands {
			if !groups[row.Group] || row.ID == "" || row.Title == "" || row.Command == "" || seen[row.ID] {
				continue
			}
			seen[row.ID] = true
			book.Commands = append(book.Commands, row)
		}
	}
	return book, nil
}

func readCatalogFile(directory, filename string, destination any) error {
	file, err := os.Open(filepath.Join(directory, filename))
	if err != nil {
		return err
	}
	defer file.Close()
	const limit = 2 << 20
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return err
	}
	if len(data) > limit {
		return fmt.Errorf("Kit command catalog %s exceeds its size limit", filename)
	}
	if err := json.Unmarshal(data, destination); err != nil {
		return fmt.Errorf("read Kit command catalog %s: %w", filename, err)
	}
	return nil
}

func (book reference) match(query string, all bool) reference {
	words := strings.Fields(strings.ToLower(query))
	names := make(map[string]string, len(book.Groups))
	for _, group := range book.Groups {
		names[group.ID] = group.Label
	}
	result := reference{Groups: book.Groups, Commands: []referenceCommand{}}
	for _, row := range book.Commands {
		text := strings.ToLower(strings.Join([]string{row.Title, row.Command, row.Description, row.Tool, names[row.Group], strings.Join(row.Tags, " ")}, " "))
		matches := true
		for _, word := range words {
			if !strings.Contains(text, word) {
				matches = false
				break
			}
		}
		if matches {
			result.Total++
			if all || len(result.Commands) < 40 {
				result.Commands = append(result.Commands, row)
			}
		}
	}
	return result
}
