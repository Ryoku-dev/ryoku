package assist

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"syscall"

	"ryoku/oni/internal/harness"
)

// runACP runs one prompt over the Agent Client Protocol. The harness keeps
// its interactive permission path; Oni cannot present a permission
// request, so it cancels it rather than silently granting it.
func runACP(ctx context.Context, rec harness.Record, s Session, prompt string) (string, error) {
	name := rec.Name
	cmd := command(ctx, s)
	in, err := cmd.StdinPipe()
	if err != nil {
		return "", fmt.Errorf("Oni could not start %s.", name)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return "", fmt.Errorf("Oni could not start %s.", name)
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("Oni could not start %s.", name)
	}
	defer func() {
		_ = in.Close()
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Wait()
	}()
	send := func(v any) error { return json.NewEncoder(in).Encode(v) }
	request := func(id int, method string, params any) error {
		return send(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	}
	invalid := fmt.Errorf("%s returned an invalid response.", name)
	if request(1, "initialize", map[string]any{"protocolVersion": 1, "clientCapabilities": map[string]any{}}) != nil {
		return "", fmt.Errorf("Oni could not initialize %s.", name)
	}
	scanner := bufio.NewScanner(out)
	scanner.Buffer(make([]byte, 4096), harness.OutputLimit)
	var answer strings.Builder
	var total int
	for scanner.Scan() {
		total += len(scanner.Bytes())
		if total > harness.OutputLimit {
			return "", errors.New("The harness's output exceeded Oni's limit.")
		}
		var msg struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Result json.RawMessage `json:"result"`
			Error  json.RawMessage `json:"error"`
			Params struct {
				Update struct {
					SessionUpdate string          `json:"sessionUpdate"`
					Content       json.RawMessage `json:"content"`
				} `json:"update"`
			} `json:"params"`
		}
		if json.Unmarshal(scanner.Bytes(), &msg) != nil {
			return "", invalid
		}
		if msg.Method == "session/request_permission" {
			_ = send(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{"outcome": map[string]any{"outcome": "cancelled"}}})
			return "", fmt.Errorf("%s asked for a permission Oni cannot present; run this request in %s to approve it.", name, name)
		}
		if msg.Method != "" && len(msg.ID) != 0 {
			_ = send(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "error": map[string]any{"code": -32601, "message": "unsupported client request"}})
			continue
		}
		if msg.Method == "session/update" && msg.Params.Update.SessionUpdate == "agent_message_chunk" {
			var content struct {
				Type string `json:"type"`
				Text string `json:"text"`
			}
			if json.Unmarshal(msg.Params.Update.Content, &content) != nil {
				return "", invalid
			}
			if content.Type == "text" {
				answer.WriteString(content.Text)
			}
		}
		if len(msg.ID) == 0 {
			continue
		}
		if len(msg.Error) != 0 && string(msg.Error) != "null" {
			return "", fmt.Errorf("%s could not complete the request; check its sign-in and configuration.", name)
		}
		switch string(msg.ID) {
		case "1":
			if request(2, "session/new", map[string]any{"cwd": s.Workspace, "mcpServers": []any{}}) != nil {
				return "", fmt.Errorf("Oni could not start a %s session.", name)
			}
		case "2":
			var result struct {
				SessionID string `json:"sessionId"`
			}
			if json.Unmarshal(msg.Result, &result) != nil || result.SessionID == "" {
				return "", fmt.Errorf("%s returned an invalid session.", name)
			}
			if request(3, "session/prompt", map[string]any{"sessionId": result.SessionID, "prompt": []any{map[string]any{"type": "text", "text": prompt}}}) != nil {
				return "", fmt.Errorf("Oni could not send the request to %s.", name)
			}
		case "3":
			var result struct {
				StopReason string `json:"stopReason"`
			}
			if json.Unmarshal(msg.Result, &result) != nil || result.StopReason != "end_turn" {
				return "", fmt.Errorf("%s did not complete the request.", name)
			}
			if strings.TrimSpace(answer.String()) == "" {
				return "", errors.New("The harness returned no answer.")
			}
			return strings.TrimSpace(answer.String()), nil
		}
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return "", fmt.Errorf("%s ended without a complete response.", name)
}
