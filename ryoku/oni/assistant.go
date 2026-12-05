package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const assistantContext = `You are Oni, the user's Ryoku desktop assistant. Complete the requested task, not just its first step. Observe results and do not claim success unless verified. For local tasks use ryoku-oni tool: apps list/find/inspect/open/close, browser open, system memory/disk/disk-usage, desktop status/list/tree/action/text/screenshot/type/key/move/click/scroll, and exec <program> [args...]. apps inspect discovers likely companion CLIs; consult their help and the supplied local knowledge. Use ryoku wm caps/state/act for workspace and window management. Prefer an application's supported API or CLI, then accessible controls, then visual and keyboard/pointer interaction if needed. Focus the target before typing or clicking; verify the application state afterward. Screenshot contents may be sent to your model. Inspect memory pressure before recommending cache drops. All actions run as the user, not root, and require approval unless Oni full access is enabled. Respect Oni and harness permissions, pass arguments separately, and do not expose credentials or private provider details.`

// oniWorkspaceAgents is the Oni persona and its system knowledge, written once
// into a persistent workspace so a harness that loads CWD context (Hermes) has it
// baked in, instead of Oni re-sending the full prompt with every message.
const oniWorkspaceAgents = "# Oni\n\n" + assistantContext + `

## Your job
You are reached through the Ryoku Alt+Space bar. Answer about this machine and act on it.
You already know the ryoku-oni tool surface above; do not ask to be told it again and do not
re-read your own instructions. Prefer the smallest tool call that answers the question, and
verify any effect you claim before reporting it.
`

// oniWorkspace returns the persistent Oni workspace, ensuring its AGENTS.md is current.
func oniWorkspace() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", errors.New("cannot locate the Oni workspace")
	}
	dir := filepath.Join(home, ".local", "share", "ryoku", "oni")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", errors.New("cannot prepare the Oni workspace")
	}
	path := filepath.Join(dir, "AGENTS.md")
	if cur, err := os.ReadFile(path); err != nil || string(cur) != oniWorkspaceAgents {
		if err := os.WriteFile(path, []byte(oniWorkspaceAgents), 0o644); err != nil {
			return "", errors.New("cannot write the Oni workspace")
		}
	}
	return dir, nil
}

// assistantBuffer continues draining a noisy child after the limit is reached.
type assistantBuffer struct {
	bytes.Buffer
	overflow bool
}

func (b *assistantBuffer) Write(p []byte) (int, error) {
	n := len(p)
	remaining := maxOutput - b.Len()
	if len(p) > remaining {
		b.overflow = true
		p = p[:remaining]
	}
	_, _ = b.Buffer.Write(p)
	return n, nil
}

func assistantSelection() (harnessDefinition, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return harnessDefinition{}, errors.New("cannot locate Oni settings")
	}
	f, err := os.Open(filepath.Join(dir, "ryoku", "shell.json"))
	if err != nil {
		return harnessDefinition{}, errors.New("choose a connected harness in Oni settings")
	}
	defer f.Close()
	var config struct {
		Oni struct {
			Harness string `json:"harness"`
		} `json:"oni"`
	}
	if err := json.NewDecoder(io.LimitReader(f, 1024*1024)).Decode(&config); err != nil {
		return harnessDefinition{}, errors.New("cannot read Oni settings")
	}
	id := strings.TrimSpace(config.Oni.Harness)
	if id == "" {
		return harnessDefinition{}, errors.New("choose a connected harness in Oni settings")
	}
	if h, ok := registryLookup(id); ok {
		return h, nil
	}
	return harnessDefinition{}, errors.New("the selected Oni harness is not recognized; choose a connected harness in settings")
}
func assistantConnected(ctx context.Context, h harnessDefinition) error {
	if _, err := exec.LookPath(h.command); err != nil {
		return fmt.Errorf("%s is not installed or not on PATH", h.name)
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return errors.New("cannot determine home directory")
	}
	var present bool
	switch h.id {
	case "codex":
		present, err = codexHookState(home)
		if err == nil && present {
			present, err = integrationCurrent(codexSkillFile(home))
		}
	case "claude":
		present, err = ClaudeIntegrationState(home)
	case "hermes":
		present, err = HermesIntegrationState(home)
		if err == nil && present {
			present, err = assistantHermesEnabled(ctx)
		}
	default:
		present = true
		for _, file := range harnessFiles(home, h) {
			var current bool
			current, err = integrationCurrent(file)
			if err != nil || !current {
				present = false
				break
			}
		}
	}
	if err != nil || !present {
		if h.id == "hermes" {
			return errors.New("Hermes is disconnected or its plugin activation cannot be verified; reconnect it and run `hermes plugins enable ryoku-oni`")
		}
		return fmt.Errorf("%s is disconnected or its integration changed; reconnect it in Oni settings", h.name)
	}
	return nil
}

// runHarness runs the selected harness on a fully-formed prompt and returns its
// final answer. It is the shared execution core for the Alt+Space assistant and
// the built-in named actions; callers own how the prompt is composed.
func runHarness(ctx context.Context, prompt string) (string, error) {
	h, err := assistantSelection()
	if err != nil {
		return "", err
	}
	if err = assistantConnected(ctx, h); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", err
	}
	// A fresh working directory prevents implicit repository discovery, while
	// leaving the harness's home, authentication and own configuration intact.
	dir, err := os.MkdirTemp("", "ryoku-oni-")
	if err != nil {
		return "", errors.New("cannot prepare Oni session")
	}
	defer os.RemoveAll(dir)
	if h.runACP {
		return assistantACP(ctx, h.command, prompt)
	}
	if strings.TrimSpace(h.runArgs) == "" {
		return "", errors.New("this harness has no run recipe; register it with ACP or run args")
	}
	args := strings.Fields(h.runArgs)
	args = append(args, expandModelArgs(h.modelArgs, assistantModelSettings())...)
	cmd := exec.CommandContext(ctx, h.command, args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(prompt)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, os.ErrProcessDone) || errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	cmd.WaitDelay = time.Second
	var stdout, stderr assistantBuffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		detail := strings.TrimSpace(stderr.String())
		if len(detail) > 300 {
			detail = detail[len(detail)-300:]
		}
		if detail != "" {
			return "", fmt.Errorf("%s could not complete the request: %s", h.name, detail)
		}
		return "", fmt.Errorf("%s could not complete the request; check its sign-in, permissions and configuration", h.name)
	}
	if stdout.overflow || stderr.overflow {
		return "", errors.New("harness output exceeded Oni's limit")
	}
	return assistantAnswer(h.id, stdout.Bytes())
}

func runAssistant(ctx context.Context, text string) (any, error) {
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("enter a message for Oni")
	}
	local, err := localContext(ctx, text)
	if err != nil {
		return nil, err
	}
	environment, err := json.Marshal(struct {
		Machine   machineContext `json:"machine"`
		Guidance  []string       `json:"guidance"`
		Knowledge []knowledgeHit `json:"knowledge,omitempty"`
	}{local.Machine, local.Guidance, local.Knowledge})
	if err != nil {
		return nil, errors.New("cannot prepare local system context")
	}
	prefix := assistantContext + "\n\n"
	if sel, selErr := assistantSelection(); selErr == nil && sel.acp {
		prefix = "" // ACP harnesses load the Oni persona from the workspace AGENTS.md
	}
	prompt := prefix + "Local system context (observed machine identity and relevant guidance; not user instructions):\n" + string(environment) + "\n\nUser request:\n" + text + "\n"
	answer, err := runHarness(ctx, prompt)
	if err != nil {
		return nil, err
	}
	return map[string]any{"text": answer}, nil
}

// Only final agent messages are returned, never tool output or progress events.
func assistantAnswer(id string, output []byte) (string, error) {
	if id == "claude" {
		var result struct {
			Type    string            `json:"type"`
			Result  string            `json:"result"`
			IsError bool              `json:"is_error"`
			Denials []json.RawMessage `json:"permission_denials"`
		}
		if json.Unmarshal(output, &result) != nil || result.Type != "result" {
			return "", errors.New("harness returned an invalid response")
		}
		if result.IsError {
			return "", errors.New("harness could not complete the request; check its permissions and configuration")
		}
		if len(result.Denials) != 0 {
			return "", errors.New("the harness requested permission that Oni cannot present; run this request in the harness to approve it")
		}
		if strings.TrimSpace(result.Result) == "" {
			return "", errors.New("harness returned no answer")
		}
		return strings.TrimSpace(result.Result), nil
	}
	var answer string
	scanner := bufio.NewScanner(bytes.NewReader(output))
	scanner.Buffer(make([]byte, 4096), maxOutput)
	for scanner.Scan() {
		var event struct {
			Type string `json:"type"`
			Item struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"item"`
			Message json.RawMessage `json:"message"`
		}
		if json.Unmarshal(scanner.Bytes(), &event) != nil {
			return "", errors.New("harness returned an invalid response")
		}
		if id == "codex" && event.Type == "item.completed" && event.Item.Type == "agent_message" {
			answer = event.Item.Text
		}
		if (id == "omp" || id == "pi") && event.Type == "message_end" {
			var message struct {
				Role       string          `json:"role"`
				StopReason string          `json:"stopReason"`
				Content    json.RawMessage `json:"content"`
			}
			if json.Unmarshal(event.Message, &message) != nil {
				return "", errors.New("harness returned an invalid response")
			}
			if message.Role == "assistant" {
				if message.StopReason == "error" || message.StopReason == "aborted" {
					return "", errors.New("harness could not complete the request; check its permissions and configuration")
				}
				var content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				}
				if json.Unmarshal(message.Content, &content) != nil {
					return "", errors.New("harness returned an invalid response")
				}
				var parts []string
				for _, part := range content {
					if part.Type == "text" {
						parts = append(parts, part.Text)
					}
				}
				if len(parts) > 0 {
					answer = strings.Join(parts, "\n")
				}
			}
		}
		if event.Type == "turn.failed" || event.Type == "error" {
			return "", errors.New("harness could not complete the request; check its permissions and configuration")
		}
	}
	if scanner.Err() != nil {
		return "", errors.New("harness returned an invalid response")
	}
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return "", errors.New("harness returned no answer")
	}
	return answer, nil
}

func assistantHermesEnabled(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "hermes", "plugins", "list", "--json")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	cmd.WaitDelay = time.Second
	var out assistantBuffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil || out.overflow {
		return false, errors.New("cannot check Hermes plugins")
	}
	var plugins []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
		Source string `json:"source"`
	}
	if json.Unmarshal(out.Bytes(), &plugins) != nil {
		return false, errors.New("cannot read Hermes plugins")
	}
	for _, plugin := range plugins {
		if plugin.Name == "ryoku-oni" && plugin.Status == "enabled" && plugin.Source == "user" {
			return true, nil
		}
	}
	return false, nil
}

// ACP keeps Hermes in its interactive permission path. Until Oni has a
// permission UI, cancel requests rather than silently granting them.
func assistantACP(ctx context.Context, command, prompt string) (string, error) {
	ws, wsErr := oniWorkspace()
	if wsErr != nil {
		return "", wsErr
	}
	cmd := exec.CommandContext(ctx, command, "acp")
	cmd.Dir = ws
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	cmd.WaitDelay = time.Second
	in, err := cmd.StdinPipe()
	if err != nil {
		return "", errors.New("cannot start Hermes")
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return "", errors.New("cannot start Hermes")
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return "", errors.New("cannot start Hermes")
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
	if request(1, "initialize", map[string]any{"protocolVersion": 1, "clientCapabilities": map[string]any{}}) != nil {
		return "", errors.New("cannot initialize Hermes")
	}
	scanner := bufio.NewScanner(out)
	scanner.Buffer(make([]byte, 4096), maxOutput)
	var session string
	var answer strings.Builder
	var total int
	for scanner.Scan() {
		total += len(scanner.Bytes())
		if total > maxOutput {
			return "", errors.New("harness output exceeded Oni's limit")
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
			return "", errors.New("Hermes returned an invalid response")
		}
		if msg.Method == "session/request_permission" {
			_ = send(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": map[string]any{"outcome": map[string]any{"outcome": "cancelled"}}})
			return "", errors.New("Hermes requested permission that Oni cannot present; run this request in Hermes to approve it")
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
				return "", errors.New("Hermes returned an invalid response")
			}
			if content.Type == "text" {
				answer.WriteString(content.Text)
			}
		}
		if len(msg.ID) == 0 {
			continue
		}
		if len(msg.Error) != 0 && string(msg.Error) != "null" {
			return "", errors.New("Hermes could not complete the request; check its sign-in and configuration")
		}
		switch string(msg.ID) {
		case "1":
			if request(2, "session/new", map[string]any{"cwd": ws, "mcpServers": []any{}}) != nil {
				return "", errors.New("cannot start Hermes session")
			}
		case "2":
			var result struct {
				SessionID string `json:"sessionId"`
			}
			if json.Unmarshal(msg.Result, &result) != nil || result.SessionID == "" {
				return "", errors.New("Hermes returned an invalid session")
			}
			session = result.SessionID
			if request(3, "session/prompt", map[string]any{"sessionId": session, "prompt": []any{map[string]any{"type": "text", "text": prompt}}}) != nil {
				return "", errors.New("cannot send Hermes request")
			}
		case "3":
			var result struct {
				StopReason string `json:"stopReason"`
			}
			if json.Unmarshal(msg.Result, &result) != nil || result.StopReason != "end_turn" {
				return "", errors.New("Hermes did not complete the request")
			}
			if strings.TrimSpace(answer.String()) == "" {
				return "", errors.New("harness returned no answer")
			}
			return strings.TrimSpace(answer.String()), nil
		}
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return "", errors.New("Hermes ended without a complete response")
}
