// Package logins runs a harness's own sign-in as a Gate provider: Codex
// (its ChatGPT login) and Claude Code (its Claude login) run over the
// Agent Client Protocol in an empty folder of their own, take the
// conversation as one prompt with its pictures, and answer as text. The
// harness signs its own requests the way it always does; Oni never reads,
// copies or forwards the login, and nothing for it goes to Kura. A
// permission the harness asks for is cancelled: it answers, it does not
// act.
package logins

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"ryoku/oni/internal/acp"
	"ryoku/oni/internal/gate/catalog"
	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/llm"
)

// States of a harness sign-in.
const (
	// Ready can answer now.
	Ready = "ready"
	// SignedOut has the harness but no sign-in.
	SignedOut = "signed out"
	// Missing lacks the harness or its ACP program.
	Missing = "not installed"
)

// AuthError is a harness that refused for want of a sign-in.
type AuthError struct{ Message string }

func (e *AuthError) Error() string { return e.Message }

// answerLimit bounds one answer, as harness answers are bounded elsewhere.
const answerLimit = harness.OutputLimit

// ACP is the real runner. Home, when set, replaces the home folder the
// sign-in files are looked for under; tests set it.
type ACP struct {
	Home string
}

// login is what Oni knows of one harness's sign-in.
type login struct {
	// harness is the record id; name the harness as people call it.
	harness, name string
	// signIn says how to sign in, when the sign-in file is missing.
	signIn string
	// files are where the harness keeps its sign-in, under its own
	// folder: the first of env, else home/dir.
	env, dir string
	files    []string
	// modes are the session modes to pick when the harness offers them,
	// best first: the one that only reads.
	modes []string
}

var known = map[string]login{
	"codex": {
		harness: "codex", name: "Codex", signIn: "Run codex once and sign in with ChatGPT, then try again.",
		env: "CODEX_HOME", dir: ".codex", files: []string{"auth.json"},
		modes: []string{"read-only", "readonly", "read_only"},
	},
	"claude": {
		harness: "claude", name: "Claude Code", signIn: "Run claude once and sign in with your Claude account, then try again.",
		env: "CLAUDE_CONFIG_DIR", dir: ".claude", files: []string{".credentials.json"},
		modes: []string{"default"},
	},
}

func (a ACP) home() string {
	if a.Home != "" {
		return a.Home
	}
	home, _ := os.UserHomeDir()
	return home
}

// signedIn says the harness's sign-in file is there. Only its presence is
// looked at, never what it holds.
func (a ACP) signedIn(l login) bool {
	dir := os.Getenv(l.env)
	if dir == "" {
		dir = filepath.Join(a.home(), l.dir)
	}
	for _, f := range l.files {
		if info, err := os.Stat(filepath.Join(dir, f)); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
			return true
		}
	}
	return false
}

// State says whether the harness of sign-in id can answer, and what to do
// when it cannot.
func (a ACP) State(id string) (string, string) {
	l, ok := known[id]
	if !ok {
		return Missing, fmt.Sprintf("Oni knows no sign-in %s.", id)
	}
	rec, err := harness.Lookup(l.harness)
	if err != nil {
		return Missing, fmt.Sprintf("%s is not among Oni's harnesses; add it back in Ryoni's Harnesses page.", l.name)
	}
	if _, err := exec.LookPath(rec.Command); err != nil {
		return Missing, fmt.Sprintf("Install %s (the %s command), then sign in to it once.", l.name, rec.Command)
	}
	if _, err := harness.ACPCommand(rec); err != nil {
		return Missing, err.Error()
	}
	if !a.signedIn(l) {
		return SignedOut, fmt.Sprintf("%s is not signed in. %s", l.name, l.signIn)
	}
	return Ready, ""
}

// session is one harness started for a sign-in, in an empty folder of
// its own.
type session struct {
	client *acp.Client
	init   acp.InitializeResult
	id     string
	opts   []acp.ConfigOption
	dir    string
	h      *answer
}

func (s *session) close() {
	s.client.Close()
	_ = os.RemoveAll(s.dir)
}

// start starts the harness of sign-in id and opens a session.
func (a ACP) start(ctx context.Context, id string) (*session, error) {
	l, ok := known[id]
	if !ok {
		return nil, fmt.Errorf("Oni knows no sign-in %s.", id)
	}
	if state, why := a.State(id); state != Ready {
		if state == SignedOut {
			return nil, &AuthError{why}
		}
		return nil, errors.New(why)
	}
	rec, err := harness.Lookup(l.harness)
	if err != nil {
		return nil, err
	}
	launch, err := harness.ACPCommand(rec)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "oni-login-")
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(launch.Argv[0], launch.Argv[1:]...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), launch.Env...)
	h := &answer{}
	client, err := acp.Start(cmd, h)
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("Oni could not start %s.", l.name)
	}
	s := &session{client: client, dir: dir, h: h}
	stop := context.AfterFunc(ctx, client.Close)
	defer stop()
	if s.init, err = client.Initialize(ctx); err != nil {
		s.close()
		return nil, failure(ctx, l, "Oni could not start %s over ACP.", err)
	}
	res, err := client.NewSession(ctx, dir)
	if err != nil {
		s.close()
		return nil, failure(ctx, l, "%s could not open a session.", err)
	}
	s.id, s.opts = res.SessionID, res.ConfigOptions
	return s, nil
}

// failure is the error of a failed ACP step: a sign-in the harness asks
// for is an *AuthError, an ended context its own error.
func failure(ctx context.Context, l login, format string, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if acp.IsCode(err, acp.CodeAuthRequired) {
		return &AuthError{fmt.Sprintf("%s needs you to sign in. %s", l.name, l.signIn)}
	}
	return fmt.Errorf(format, l.name)
}

// Models are the models the harness's ACP session offers, by the value it
// takes, with its own names; each reads pictures when its prompts take
// images. None calls a request's own tools: the harness answers in text.
func (a ACP) Models(ctx context.Context, id string) ([]catalog.Model, error) {
	s, err := a.start(ctx, id)
	if err != nil {
		return nil, err
	}
	defer s.close()
	vision := s.init.AgentCapabilities.PromptCapabilities.Image
	var models []catalog.Model
	for _, o := range s.opts {
		if o.Category != acp.CategoryModel && o.ID != "model" {
			continue
		}
		for _, v := range o.Options {
			if v.Value == "" {
				continue
			}
			name := strings.TrimSpace(v.Name)
			if name == "" {
				name = v.Value
			}
			models = append(models, catalog.Model{
				ID: v.Value, Name: name, Tools: false, ToolsBy: catalog.ToolsByServer,
				Vision: vision, VisionBy: catalog.VisionByServer,
			})
		}
	}
	if len(models) == 0 {
		return nil, fmt.Errorf("%s offered no models over ACP.", known[id].name)
	}
	return models, nil
}

// Ask runs one prompt: the conversation as text, the last user turn's
// pictures as images, on model when the harness offers it.
func (a ACP) Ask(ctx context.Context, id, model string, req llm.Request, text func(string)) (llm.Usage, error) {
	s, err := a.start(ctx, id)
	if err != nil {
		return llm.Usage{}, err
	}
	defer s.close()
	l := known[id]
	stop := context.AfterFunc(ctx, s.client.Close)
	defer stop()
	if err := s.pick(ctx, model, l); err != nil {
		return llm.Usage{}, err
	}
	blocks := Prompt(req, s.init.AgentCapabilities.PromptCapabilities.Image)
	s.h.start(text)
	res, err := s.client.Prompt(ctx, s.id, blocks)
	if err != nil {
		return llm.Usage{}, failure(ctx, l, "%s could not answer; check its sign-in.", err)
	}
	if s.h.over() {
		return llm.Usage{}, fmt.Errorf("%s answered more than Oni takes.", l.name)
	}
	// a turn that ended otherwise, as when it wanted to act and was
	// refused, still answers with what it said
	if !s.h.said() {
		if res.StopReason != acp.StopEndTurn {
			return llm.Usage{}, fmt.Errorf("%s stopped without answering (%s).", l.name, res.StopReason)
		}
		return llm.Usage{}, fmt.Errorf("%s gave an empty answer.", l.name)
	}
	return llm.Usage{}, nil
}

// pick sets the session's model, and the mode that only reads when the
// harness offers one.
func (s *session) pick(ctx context.Context, model string, l login) error {
	for _, o := range s.opts {
		switch {
		case o.Category == acp.CategoryModel || o.ID == "model":
			if model == "" || o.Current() == model {
				continue
			}
			if !offers(o, model) {
				return fmt.Errorf("%s does not offer the model %s.", l.name, model)
			}
			if _, err := s.client.SetConfigOption(ctx, s.id, o.ID, model); err != nil {
				return failure(ctx, l, "%s could not switch its model.", err)
			}
		case o.Category == acp.CategoryMode || o.ID == "mode":
			for _, mode := range l.modes {
				if offers(o, mode) {
					if o.Current() != mode {
						_, _ = s.client.SetConfigOption(ctx, s.id, o.ID, mode)
					}
					break
				}
			}
		}
	}
	return nil
}

func offers(o acp.ConfigOption, value string) bool {
	for _, v := range o.Options {
		if v.Value == value {
			return true
		}
	}
	return false
}

// guard opens every prompt: the harness is asked as a model, not as an
// agent.
const guard = "Answer as the model behind a chat. Reply with text only: do not run commands, open files or use any tool."

// Prompt is req as one ACP turn: the instructions and the earlier turns
// as text, then the last user turn with its pictures as images when the
// harness takes them. A tool's own turns are left out: the harness calls
// no tools of the request.
func Prompt(req llm.Request, images bool) []acp.ContentBlock {
	var system []string
	var turns []llm.Message
	for _, m := range req.Messages {
		switch m.Role {
		case llm.RoleSystem:
			if t := strings.TrimSpace(m.Content); t != "" {
				system = append(system, t)
			}
		case llm.RoleUser, llm.RoleAssistant:
			turns = append(turns, m)
		}
	}
	var last llm.Message
	if n := len(turns); n > 0 && turns[n-1].Role == llm.RoleUser {
		last, turns = turns[n-1], turns[:n-1]
	}
	var b strings.Builder
	b.WriteString(guard)
	if len(system) > 0 {
		b.WriteString("\n\n<instructions>\n" + strings.Join(system, "\n\n") + "\n</instructions>")
	}
	if len(turns) > 0 {
		b.WriteString("\n\n<conversation>")
		for _, m := range turns {
			who := "User"
			if m.Role == llm.RoleAssistant {
				who = "Assistant"
			}
			fmt.Fprintf(&b, "\n%s: %s", who, strings.TrimSpace(m.Content))
		}
		b.WriteString("\n</conversation>")
	}
	b.WriteString("\n\n" + strings.TrimSpace(last.Content))
	blocks := []acp.ContentBlock{{Type: "text", Text: b.String()}}
	for _, img := range last.Images {
		if images {
			blocks = append(blocks, acp.ContentBlock{Type: "image", MimeType: img.Mime, Data: base64.StdEncoding.EncodeToString(img.Data)})
		}
	}
	return blocks
}

// answer collects the harness's text and passes it on as it comes.
type answer struct {
	mu    sync.Mutex
	text  func(string)
	n     int
	limit bool
}

func (h *answer) start(text func(string)) {
	h.mu.Lock()
	h.text = text
	h.mu.Unlock()
}

func (h *answer) said() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.n > 0
}

func (h *answer) over() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.limit
}

func (h *answer) Update(n acp.SessionNotification) {
	var u struct {
		SessionUpdate string          `json:"sessionUpdate"`
		Content       json.RawMessage `json:"content"`
	}
	if json.Unmarshal(n.Update, &u) != nil || u.SessionUpdate != "agent_message_chunk" {
		return
	}
	var block acp.ContentBlock
	if json.Unmarshal(u.Content, &block) != nil || block.Type != "text" || block.Text == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.text == nil {
		return
	}
	if h.n+len(block.Text) > answerLimit {
		h.limit = true
		return
	}
	h.n += len(block.Text)
	h.text(block.Text)
}

// Permission is cancelled: a sign-in answers, it does not act.
func (h *answer) Permission(p *acp.PermissionCall) { _ = p.Cancel() }
