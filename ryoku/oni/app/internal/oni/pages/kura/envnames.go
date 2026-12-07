package kura

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"ryoku-i18n"
)

// envFileMax is the largest file the page reads as a .env file. The keeper
// takes less per value; a file past this is not a .env file.
const envFileMax = 512 << 10

var itemNameRE = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,63}$`)

// envNames reads the names a .env file sets, the way the keeper reads the
// file on import, so the preview and the import agree. It keeps no value:
// the names are all the page shows. A failure names the line, never what
// the line holds.
func envNames(text string) ([]string, error) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var names []string
	seen := map[string]int{}
	for i := 0; i < len(lines); i++ {
		number := i + 1
		line := strings.TrimLeft(lines[i], " \t")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if rest, ok := strings.CutPrefix(line, "export"); ok && rest != "" && (rest[0] == ' ' || rest[0] == '\t') {
			line = strings.TrimLeft(rest, " \t")
		}
		name, rest, ok := strings.Cut(line, "=")
		name = strings.TrimRight(name, " \t")
		switch {
		case !ok:
			return nil, errors.New(i18n.Tf("Line %d is not NAME=value.", number))
		case !itemNameRE.MatchString(name):
			return nil, errors.New(i18n.Tf("Line %d: a name uses capitals, digits and underscores, and starts with a capital.", number))
		}
		if first, again := seen[name]; again {
			return nil, errors.New(i18n.Tf("Line %d sets %s again; line %d already set it.", number, name, first))
		}
		used, closed := envSpan(strings.TrimLeft(rest, " \t"), lines[i+1:])
		if !closed {
			return nil, errors.New(i18n.Tf("Line %d (%s): its quote is never closed.", number, name))
		}
		seen[name] = number
		names = append(names, name)
		i += used
	}
	return names, nil
}

// envSpan reports how many further lines a value takes while its quote is
// open, and whether the quote closes at all.
func envSpan(rest string, more []string) (used int, closed bool) {
	if rest == "" || rest[0] != '"' && rest[0] != '\'' {
		return 0, true
	}
	quote := rest[0]
	text := rest[1:]
	for {
		for j := 0; j < len(text); j++ {
			if text[j] == '\\' && quote == '"' {
				j++
				continue
			}
			if text[j] == quote {
				return used, true
			}
		}
		if used == len(more) {
			return 0, false
		}
		text = more[used]
		used++
	}
}

// readEnvFile reads the file at a path the reader typed. ~ stands for the
// home folder, as a shell would take it.
func readEnvFile(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", errors.New(i18n.T("Give the file's path first, such as ~/Work/site/.env."))
	}
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", errors.New(i18n.T("The home folder could not be found, so give the file's full path."))
		}
		path = filepath.Join(home, rest)
	}
	if !filepath.IsAbs(path) {
		return "", errors.New(i18n.T("Give the file's full path, starting with / or ~/."))
	}
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return "", errors.New(i18n.Tf("There is no file at %s.", path))
	case err != nil:
		return "", errors.New(i18n.Tf("The file at %s could not be read.", path))
	case info.IsDir():
		return "", errors.New(i18n.Tf("%s is a folder. Give the .env file inside it.", path))
	case info.Size() > envFileMax:
		return "", errors.New(i18n.T("That file is larger than 512 KB, which is more than a .env file holds."))
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", errors.New(i18n.Tf("The file at %s could not be read.", path))
	}
	return string(raw), nil
}
