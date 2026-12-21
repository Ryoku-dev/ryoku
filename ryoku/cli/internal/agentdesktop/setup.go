package agentdesktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// `ryoku agent setup <harness>` registers Ryoku's MCP servers with an agent
// harness. It prints the change by default; --write makes it, leaving every
// other setting in the file alone.

type mcpServer struct {
	name, command string
	args          []string
}

// servers are the desktop and Card Studio, which `ryoku-hub` serves
var servers = []mcpServer{
	{"ryoku", "ryoku", []string{"agent", "mcp"}},
	{"ryoku-studio", "ryoku-hub", []string{"studio", "mcp"}},
}

type harness struct {
	name, file string
	// where the servers go inside the file's JSON, and one server's entry
	key   []string
	entry func(mcpServer) any
	// a profile that setup writes into only once it exists
	needs string
}

func harnesses() []harness {
	home, _ := os.UserHomeDir()
	stdio := func(s mcpServer) any { return map[string]any{"command": s.command, "args": s.args} }
	typed := func(s mcpServer) any { return map[string]any{"type": "stdio", "command": s.command, "args": s.args} }
	ryoni := filepath.Join(home, ".omp", "profiles", "ryoni", "agent")
	return []harness{
		{name: "claude"},
		{name: "codex", file: filepath.Join(home, ".codex", "config.toml")},
		{name: "omp", file: filepath.Join(home, ".omp", "agent", "mcp.json"), key: []string{"mcpServers"}, entry: typed},
		{name: "omp-ryoni", file: filepath.Join(ryoni, "mcp.json"), key: []string{"mcpServers"}, entry: typed, needs: ryoni},
		{name: "pi", file: filepath.Join(home, ".pi", "agent", "mcp.json"), key: []string{"mcpServers"}, entry: stdio},
		{name: "opencode", file: filepath.Join(home, ".config", "opencode", "opencode.json"), key: []string{"mcp"},
			entry: func(s mcpServer) any {
				return map[string]any{"type": "local", "command": append([]string{s.command}, s.args...), "enabled": true}
			}},
		{name: "cursor", file: filepath.Join(home, ".cursor", "mcp.json"), key: []string{"mcpServers"}, entry: stdio},
		{name: "gemini", file: filepath.Join(home, ".gemini", "settings.json"), key: []string{"mcpServers"}, entry: stdio},
	}
}

func codexBlock(s mcpServer) string {
	args := []string{}
	for _, arg := range s.args {
		args = append(args, strconv.Quote(arg))
	}
	return fmt.Sprintf("[mcp_servers.%s]\ncommand = %q\nargs = [%s]\n", s.name, s.command, strings.Join(args, ", "))
}

// codexNamed finds a server config.toml names other than by its own table: inline under
// [mcp_servers], as a dotted key or quoted. A key of that name in another table matches too, and
// setup then leaves the file to the owner
func codexNamed(name string) *regexp.Regexp {
	key := `"?` + regexp.QuoteMeta(name) + `"?`
	return regexp.MustCompile(`(?m)^\s*(\[\s*mcp_servers\s*\.\s*` + key + `\s*[.\]]|(mcp_servers\s*\.\s*)?` + key + `\s*[.=])`)
}

func runSetup(args []string, out io.Writer) error {
	write := slices.Contains(args, "--write")
	args = slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "--write" })
	names := []string{}
	for _, h := range harnesses() {
		names = append(names, h.name)
	}
	if len(args) != 1 {
		return fmt.Errorf("use ryoku agent setup <%s> [--write]", strings.Join(names, "|"))
	}
	index := slices.IndexFunc(harnesses(), func(h harness) bool { return h.name == args[0] })
	if index < 0 {
		return fmt.Errorf("unknown harness %q; choose %s", args[0], strings.Join(names, ", "))
	}
	h := harnesses()[index]
	switch h.name {
	case "claude":
		// each server on its own, so one Claude Code already has does not stop the other
		var failed []error
		for _, s := range servers {
			command := append([]string{"claude", "mcp", "add", "--scope", "user", s.name, "--", s.command}, s.args...)
			if !write {
				if _, err := fmt.Fprintln(out, strings.Join(command, " ")); err != nil {
					return err
				}
				continue
			}
			cmd := exec.Command(command[0], command[1:]...)
			cmd.Stdout, cmd.Stderr = out, os.Stderr
			if err := cmd.Run(); err != nil {
				failed = append(failed, fmt.Errorf("%s: %w", s.name, err))
			}
		}
		return errors.Join(failed...)
	case "codex":
		if !write {
			blocks := []string{}
			for _, s := range servers {
				blocks = append(blocks, codexBlock(s))
			}
			_, err := fmt.Fprintf(out, "Add to %s:\n\n%s", h.file, strings.Join(blocks, "\n"))
			return err
		}
		body, err := os.ReadFile(h.file)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if len(body) > 0 && !strings.HasSuffix(string(body), "\n") {
			body = append(body, '\n')
		}
		added, other, blocks := []string{}, []string{}, ""
		for _, s := range servers {
			switch {
			case strings.Contains(string(body), "[mcp_servers."+s.name+"]"):
			case codexNamed(s.name).Match(body):
				other = append(other, s.name)
			default:
				added, blocks = append(added, s.name), blocks+"\n"+codexBlock(s)
			}
		}
		switch {
		case len(added) == 0:
			_, err := fmt.Fprintln(out, "Codex already has the ryoku and ryoku-studio servers.")
			return err
		case len(other) > 0:
			// a server Codex has some other way may sit in an inline mcp_servers, which no table can
			// join: a table added beside it would stop Codex loading the file
			return fmt.Errorf("%s already names %s in a form setup does not edit, so it was left alone. Add %s by hand, in that form:\n%s", h.file, strings.Join(other, " and "), strings.Join(added, " and "), blocks)
		}
		return writeSetup(h.file, append(body, blocks...), added, out)
	}
	entries := map[string]any{}
	for _, s := range servers {
		entries[s.name] = h.entry(s)
	}
	if !write {
		snippet, _ := json.MarshalIndent(nest(h.key, entries), "", "  ")
		_, err := fmt.Fprintf(out, "Merge into %s:\n\n%s\n", h.file, snippet)
		return err
	}
	if h.needs != "" && !isDir(h.needs) {
		return fmt.Errorf("%s is not there: Ryoni makes it when it runs OMP with its own profile", h.needs)
	}
	config := map[string]any{}
	if body, err := os.ReadFile(h.file); err == nil && len(strings.TrimSpace(string(body))) > 0 {
		if err := json.Unmarshal(body, &config); err != nil {
			return fmt.Errorf("%s is not plain JSON, so it was left alone. Run without --write and add the entry by hand", h.file)
		}
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	node := config
	for _, key := range h.key {
		child, ok := node[key].(map[string]any)
		if !ok {
			if node[key] != nil {
				return fmt.Errorf("%s has an unexpected %q value, so it was left alone", h.file, key)
			}
			child = map[string]any{}
			node[key] = child
		}
		node = child
	}
	for name, entry := range entries {
		node[name] = entry
	}
	body, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	return writeSetup(h.file, append(body, '\n'), []string{"ryoku", "ryoku-studio"}, out)
}

func nest(keys []string, value any) any {
	for i := len(keys) - 1; i >= 0; i-- {
		value = map[string]any{keys[i]: value}
	}
	return value
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func writeSetup(path string, body []byte, names []string, out io.Writer) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// a harness config can hold keys: a new one is the owner's alone, an old one keeps its mode
	mode := os.FileMode(0o600)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	tmp := path + ".ryoku-tmp"
	if err := os.WriteFile(tmp, body, mode); err != nil {
		return err
	}
	err := os.Chmod(tmp, mode)
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(tmp))
	}
	_, err = fmt.Fprintf(out, "Added %s to %s. Restart the harness to load it.\n", strings.Join(names, " and "), path)
	return err
}
