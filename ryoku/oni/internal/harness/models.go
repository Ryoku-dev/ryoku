package harness

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"

	"ryoku/oni/wire"
)

// splitCommandLine splits a command line the way a POSIX shell splits
// words, with single quotes, double quotes and backslashes, and nothing else:
// no variables, globs or command substitution.
func splitCommandLine(line string) ([]string, error) {
	var words []string
	var cur strings.Builder
	inWord := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case c == '\'':
			end := strings.IndexByte(line[i+1:], '\'')
			if end < 0 {
				return nil, errors.New("a single quote is not closed")
			}
			cur.WriteString(line[i+1 : i+1+end])
			i += end + 1
			inWord = true
		case c == '"':
			i++
			for ; i < len(line) && line[i] != '"'; i++ {
				if line[i] == '\\' && i+1 < len(line) && strings.IndexByte("\"\\$`", line[i+1]) >= 0 {
					i++
				}
				cur.WriteByte(line[i])
			}
			if i >= len(line) {
				return nil, errors.New("a double quote is not closed")
			}
			inWord = true
		case c == '\\':
			if i+1 < len(line) {
				i++
				cur.WriteByte(line[i])
			}
			inWord = true
		case c == ' ' || c == '\t' || c == '\n':
			if inWord {
				words = append(words, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteByte(c)
			inWord = true
		}
	}
	if inWord {
		words = append(words, cur.String())
	}
	return words, nil
}

// runModelCommand runs a harness's model command. It reads JSON
// ({"options":[{"id","name","provider"}]}) or a table whose first two
// columns are provider and model, as pi --list-models prints.
func runModelCommand(ctx context.Context, cmdline string) ([]wire.ModelOption, error) {
	argv, err := splitCommandLine(cmdline)
	if err != nil {
		return nil, err
	}
	if len(argv) == 0 {
		return nil, errors.New("the model command is empty")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	killGroup(cmd)
	var out OutputBuffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, errors.New("the model command failed")
	}
	var doc struct {
		Options []struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Provider string `json:"provider"`
		} `json:"options"`
	}
	if json.Unmarshal(out.Bytes(), &doc) == nil && len(doc.Options) > 0 {
		opts := make([]wire.ModelOption, 0, len(doc.Options))
		for _, o := range doc.Options {
			name := o.Name
			if name == "" {
				name = o.ID
			}
			opts = append(opts, wire.ModelOption{ID: o.ID, Name: name, Provider: o.Provider})
		}
		return opts, nil
	}
	return parseModelTable(out.Bytes()), nil
}

// parseModelTable reads provider and model columns. The id is the full
// provider/model selector, which is what the harness takes back.
func parseModelTable(out []byte) []wire.ModelOption {
	var opts []wire.ModelOption
	seen := map[string]bool{}
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 2 || f[0] == "provider" {
			continue
		}
		id := f[0] + "/" + f[1]
		if seen[id] {
			continue
		}
		seen[id] = true
		opts = append(opts, wire.ModelOption{ID: id, Name: f[1], Provider: f[0]})
	}
	return opts
}

// hermesModels reads the current model and each provider's models from a
// Hermes config.yaml with a line scan, which is all Oni needs from it.
func hermesModels(path string) []wire.ModelOption {
	data, err := os.ReadFile(path)
	if err != nil || len(data) > maxConfigFile {
		return nil
	}
	var current wire.ModelOption
	var options []wire.ModelOption
	section, provider := "", ""
	for _, l := range splitLines(data) {
		line := l.text
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " "))
		key, value, _ := strings.Cut(t, ":")
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		switch {
		case indent == 0:
			section, provider = key, ""
		case section == "model" && key == "provider":
			current.Provider = value
		case section == "model" && key == "default":
			current.ID = value
		case section == "providers" && strings.HasSuffix(t, ":") && value == "":
			if provider == "" || indent <= 2 {
				provider = key
			}
		case section == "providers" && strings.HasPrefix(t, "- ") && provider != "":
			m := strings.Trim(strings.TrimSpace(strings.TrimPrefix(t, "- ")), `"'`)
			if m != "" && !strings.Contains(m, ":") {
				options = append(options, wire.ModelOption{ID: m, Name: m, Provider: provider})
			}
		}
	}
	if current.ID != "" {
		current.Name = current.ID
		current.Note = "current"
		options = append([]wire.ModelOption{current}, options...)
	}
	return options
}
