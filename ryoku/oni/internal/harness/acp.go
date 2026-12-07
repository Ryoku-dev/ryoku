package harness

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// The picker reads a harness's real capabilities over the Agent Client
// Protocol instead of scraping its config files. omp ships a native ACP server
// (`omp acp`); a short initialize + session/new handshake returns the session's
// configOptions: the model selector (every model the harness can actually use,
// with friendly names), plus thinking, mode and speed selectors.

// acpChoice is one value of a select config option.
type acpChoice struct {
	Value       string `json:"value"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// acpOption is one session config option as ACP reports it.
type acpOption struct {
	ID           string      `json:"id"`
	Name         string      `json:"name"`
	Category     string      `json:"category"`
	Type         string      `json:"type"`
	CurrentValue string      `json:"currentValue"`
	Options      []acpChoice `json:"options"`
}

var errACPNoConfig = errors.New("ACP session reported no configuration")

// acpConfigOptions starts the harness's ACP server, completes initialization,
// opens one session in cwd (the temporary folder by default) and returns its
// configOptions. The whole process group goes when it returns; the picker
// only reads what the harness offers.
func acpConfigOptions(ctx context.Context, argv []string, cwd string) ([]acpOption, error) {
	if cwd == "" {
		cwd = os.TempDir()
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	killGroup(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	defer func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Wait()
	}()

	send := func(id int, method string, params any) error {
		body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
		if err != nil {
			return err
		}
		_, err = in.Write(append(body, '\n'))
		return err
	}

	// readFor scans until a response with this id arrives, skipping the
	// notifications (session/update) that share the stream.
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 256*1024), 8*1024*1024)
	readFor := func(id int) (map[string]any, error) {
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			var msg map[string]any
			if json.Unmarshal([]byte(line), &msg) != nil {
				continue
			}
			if rid, ok := msg["id"].(float64); ok && int(rid) == id {
				if e, ok := msg["error"].(map[string]any); ok {
					return nil, errors.New(asString(e["message"]))
				}
				res, _ := msg["result"].(map[string]any)
				return res, nil
			}
		}
		if err := sc.Err(); err != nil {
			return nil, err
		}
		return nil, ctx.Err()
	}

	if err := send(0, "initialize", map[string]any{"protocolVersion": 1, "clientCapabilities": map[string]any{}}); err != nil {
		return nil, err
	}
	if _, err := readFor(0); err != nil {
		return nil, err
	}
	if err := send(1, "session/new", map[string]any{"cwd": cwd, "mcpServers": []any{}}); err != nil {
		return nil, err
	}
	res, err := readFor(1)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(res["configOptions"])
	if err != nil || string(raw) == "" || string(raw) == "null" {
		return nil, errACPNoConfig
	}
	var opts []acpOption
	if json.Unmarshal(raw, &opts) != nil {
		return nil, errACPNoConfig
	}
	return opts, nil
}

func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return "ACP request failed"
}

// acpProvider splits omp/pi's "provider/id" model value into its provider.
func acpProvider(value string) string {
	if i := strings.Index(value, "/"); i > 0 {
		return value[:i]
	}
	return ""
}
