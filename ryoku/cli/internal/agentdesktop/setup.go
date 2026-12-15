package agentdesktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// `ryoku agent setup <harness>` registers the MCP server with an agent
// harness. It prints the change by default; --write makes it, leaving every
// other setting in the file alone.

type harness struct {
	name, file string
	// the server entry, placed under key inside the file's JSON
	key   []string
	entry any
}

func harnesses() []harness {
	home, _ := os.UserHomeDir()
	stdio := map[string]any{"command": "ryoku", "args": []string{"agent", "mcp"}}
	typed := map[string]any{"type": "stdio", "command": "ryoku", "args": []string{"agent", "mcp"}}
	return []harness{
		{name: "claude"},
		{name: "codex", file: filepath.Join(home, ".codex", "config.toml")},
		{name: "omp", file: filepath.Join(home, ".omp", "agent", "mcp.json"), key: []string{"mcpServers", "ryoku"}, entry: typed},
		{name: "opencode", file: filepath.Join(home, ".config", "opencode", "opencode.json"), key: []string{"mcp", "ryoku"},
			entry: map[string]any{"type": "local", "command": []string{"ryoku", "agent", "mcp"}, "enabled": true}},
		{name: "cursor", file: filepath.Join(home, ".cursor", "mcp.json"), key: []string{"mcpServers", "ryoku"}, entry: stdio},
		{name: "gemini", file: filepath.Join(home, ".gemini", "settings.json"), key: []string{"mcpServers", "ryoku"}, entry: stdio},
	}
}

const codexBlock = "[mcp_servers.ryoku]\ncommand = \"ryoku\"\nargs = [\"agent\", \"mcp\"]\n"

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
		command := []string{"claude", "mcp", "add", "--scope", "user", "ryoku", "--", "ryoku", "agent", "mcp"}
		if !write {
			_, err := fmt.Fprintln(out, strings.Join(command, " "))
			return err
		}
		cmd := exec.Command(command[0], command[1:]...)
		cmd.Stdout, cmd.Stderr = out, os.Stderr
		return cmd.Run()
	case "codex":
		if !write {
			_, err := fmt.Fprintf(out, "Add to %s:\n\n%s", h.file, codexBlock)
			return err
		}
		body, err := os.ReadFile(h.file)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if strings.Contains(string(body), "[mcp_servers.ryoku]") {
			_, err := fmt.Fprintln(out, "Codex already has the ryoku server.")
			return err
		}
		if len(body) > 0 && !strings.HasSuffix(string(body), "\n") {
			body = append(body, '\n')
		}
		return writeSetup(h.file, append(body, []byte("\n"+codexBlock)...), out)
	}
	if !write {
		snippet, _ := json.MarshalIndent(nest(h.key, h.entry), "", "  ")
		_, err := fmt.Fprintf(out, "Merge into %s:\n\n%s\n", h.file, snippet)
		return err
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
	for _, key := range h.key[:len(h.key)-1] {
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
	node[h.key[len(h.key)-1]] = h.entry
	body, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	return writeSetup(h.file, append(body, '\n'), out)
}

func nest(keys []string, value any) any {
	for i := len(keys) - 1; i >= 0; i-- {
		value = map[string]any{keys[i]: value}
	}
	return value
}

func writeSetup(path string, body []byte, out io.Writer) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path+".ryoku-tmp", body, 0o644); err != nil {
		return err
	}
	if err := os.Rename(path+".ryoku-tmp", path); err != nil {
		return errors.Join(err, os.Remove(path+".ryoku-tmp"))
	}
	_, err := fmt.Fprintf(out, "Added the ryoku server to %s. Restart the harness to load it.\n", path)
	return err
}
