package acp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Handler receives what an agent sends during its sessions. Both methods
// run on the connection's read loop, in order, and must return quickly.
type Handler interface {
	// Update is one session/update notification.
	Update(n SessionNotification)
	// Permission is one session/request_permission. The handler answers it,
	// now or later, with Select or Cancel; an agent whose request is never
	// answered waits forever, so a handler that cannot ask must Cancel.
	Permission(p *PermissionCall)
}

// PermissionCall is one permission request of the agent.
type PermissionCall struct {
	PermissionParams
	in *Incoming
}

// newPermissionCall reads in as a permission request.
func newPermissionCall(in *Incoming) (*PermissionCall, error) {
	p := &PermissionCall{in: in}
	if err := json.Unmarshal(in.Params, &p.PermissionParams); err != nil {
		return nil, err
	}
	return p, nil
}

// Key names the request among the agent's open requests.
func (p *PermissionCall) Key() string { return p.in.Key() }

// Option returns the offered option of kind, preferring the order given.
func (p *PermissionCall) Option(kinds ...string) (PermissionOption, bool) {
	for _, k := range kinds {
		for _, o := range p.Options {
			if o.Kind == k {
				return o, true
			}
		}
	}
	return PermissionOption{}, false
}

// Select answers with one of the offered options.
func (p *PermissionCall) Select(optionID string) error {
	var out permissionOutcome
	out.Outcome.Outcome, out.Outcome.OptionID = "selected", optionID
	return p.in.Reply(out)
}

// Cancel answers that the request was withdrawn: the turn was cancelled,
// or nobody answered. It teaches the agent no refusal.
func (p *PermissionCall) Cancel() error {
	var out permissionOutcome
	out.Outcome.Outcome = "cancelled"
	return p.in.Reply(out)
}

// Client is one started agent process and its ACP connection.
type Client struct {
	cmd    *exec.Cmd
	conn   *Conn
	stdin  io.WriteCloser
	stderr *tail

	closeOnce sync.Once
	exited    chan struct{}
	waitErr   error

	// Info is what initialize returned.
	Info InitializeResult
}

// Start runs cmd as an ACP agent: its standard input and output carry the
// protocol, its standard error is kept (the last few kilobytes) for error
// messages. The process gets a process group of its own, so Close takes
// every program it started along. cmd comes from exec.Command, not
// CommandContext (Close is how it ends), and must not have its standard
// streams or SysProcAttr set.
func Start(cmd *exec.Cmd, h Handler) (*Client, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = time.Second
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	c := &Client{cmd: cmd, stdin: stdin, stderr: &tail{max: 8 << 10}, exited: make(chan struct{})}
	cmd.Stderr = c.stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	c.conn = NewConn(stdout, stdin, Handlers{
		Notify: func(method string, params json.RawMessage) {
			if method != MethodSessionUpdate || h == nil {
				return
			}
			var n SessionNotification
			if json.Unmarshal(params, &n) == nil {
				h.Update(n)
			}
		},
		Request: func(in *Incoming) {
			if in.Method != MethodRequestPermission {
				_ = in.Fail(CodeMethodNotFound, "Oni does not serve "+in.Method+".")
				return
			}
			p, err := newPermissionCall(in)
			if err != nil {
				_ = in.Fail(CodeInvalidParams, "Oni could not read this permission request.")
				return
			}
			if h == nil {
				_ = p.Cancel()
				return
			}
			h.Permission(p)
		},
	})
	go func() {
		c.waitErr = cmd.Wait()
		close(c.exited)
	}()
	return c, nil
}

// Pid is the agent process's id.
func (c *Client) Pid() int { return c.cmd.Process.Pid }

// Done closes when the agent's connection ends, which is when it exits or
// breaks the protocol.
func (c *Client) Done() <-chan struct{} { return c.conn.Done() }

// Stderr is the end of what the agent wrote to its standard error.
func (c *Client) Stderr() string { return c.stderr.String() }

// call fails fast when the agent is gone and says why in its error.
func (c *Client) call(ctx context.Context, method string, params, result any) error {
	err := c.conn.Call(ctx, method, params, result)
	if errors.Is(err, ErrClosed) {
		if why := c.conn.Err(); why != nil && !errors.Is(why, ErrClosed) {
			return why
		}
	}
	return err
}

// Initialize negotiates the protocol and keeps the agent's capabilities.
func (c *Client) Initialize(ctx context.Context) (InitializeResult, error) {
	var res InitializeResult
	err := c.call(ctx, MethodInitialize, InitializeParams{
		ProtocolVersion: ProtocolVersion,
		ClientInfo:      Implementation{Name: "oni", Title: "Oni"},
	}, &res)
	if err != nil {
		return res, err
	}
	// an agent that leaves the version out is read as speaking the one asked
	if res.ProtocolVersion != ProtocolVersion && res.ProtocolVersion != 0 {
		return res, errors.New("the agent speaks another version of the Agent Client Protocol")
	}
	c.Info = res
	return res, nil
}

// NewSession opens a session working in cwd.
func (c *Client) NewSession(ctx context.Context, cwd string) (SessionResult, error) {
	var res SessionResult
	err := c.call(ctx, MethodSessionNew, SessionParams{Cwd: cwd, McpServers: []any{}}, &res)
	if err == nil && res.SessionID == "" {
		err = errors.New("the agent opened a session without a name")
	}
	return res, err
}

// ResumeSession reopens session id without replaying it.
func (c *Client) ResumeSession(ctx context.Context, id, cwd string) (SessionResult, error) {
	var res SessionResult
	err := c.call(ctx, MethodSessionResume, SessionParams{SessionID: id, Cwd: cwd, McpServers: []any{}}, &res)
	res.SessionID = id
	return res, err
}

// LoadSession reopens session id; the agent replays its history as
// updates before it answers.
func (c *Client) LoadSession(ctx context.Context, id, cwd string) (SessionResult, error) {
	var res SessionResult
	err := c.call(ctx, MethodSessionLoad, SessionParams{SessionID: id, Cwd: cwd, McpServers: []any{}}, &res)
	res.SessionID = id
	return res, err
}

// Prompt sends one turn and waits for its end. Cancel stops the turn; a
// context that ends only stops waiting.
func (c *Client) Prompt(ctx context.Context, id string, blocks []ContentBlock) (PromptResult, error) {
	var res PromptResult
	err := c.call(ctx, MethodSessionPrompt, PromptParams{SessionID: id, Prompt: blocks}, &res)
	return res, err
}

// Cancel asks the agent to stop session id's turn.
func (c *Client) Cancel(id string) error {
	return c.conn.Notify(MethodSessionCancel, SessionIDParams{SessionID: id})
}

// SetConfigOption changes one option and returns every option after it.
func (c *Client) SetConfigOption(ctx context.Context, id, option string, value any) ([]ConfigOption, error) {
	var res SetConfigResult
	err := c.call(ctx, MethodSessionSetConfig, SetConfigParams{SessionID: id, ConfigID: option, Value: value}, &res)
	return res.ConfigOptions, err
}

// ErrNoFork is an agent that does not serve session/fork.
var ErrNoFork = errors.New("the agent cannot fork a session")

// ForkSession copies the whole of session id into a new session working in
// cwd and returns the new one, which is open at once. The agent must have
// named session/fork among its capabilities.
func (c *Client) ForkSession(ctx context.Context, id, cwd string) (SessionResult, error) {
	if !c.Info.AgentCapabilities.SessionCapabilities.CanFork() {
		return SessionResult{}, ErrNoFork
	}
	var res SessionResult
	err := c.call(ctx, MethodSessionFork, SessionParams{SessionID: id, Cwd: cwd, McpServers: []any{}}, &res)
	if err == nil && res.SessionID == "" {
		err = errors.New("the agent forked a session without a name")
	}
	return res, err
}

// CloseSession ends session id where the agent serves session/close.
func (c *Client) CloseSession(ctx context.Context, id string) error {
	if !c.Info.AgentCapabilities.SessionCapabilities.CanClose() {
		return nil
	}
	return c.call(ctx, MethodSessionClose, SessionIDParams{SessionID: id}, nil)
}

// Close ends the agent: its input closes, then its whole process group is
// killed. It returns once the process has been reaped.
func (c *Client) Close() {
	c.closeOnce.Do(func() {
		_ = c.stdin.Close()
		if c.cmd.Process != nil {
			_ = syscall.Kill(-c.cmd.Process.Pid, syscall.SIGKILL)
		}
	})
	<-c.exited
}

// Exited closes once the agent process has ended.
func (c *Client) Exited() <-chan struct{} { return c.exited }

// tail keeps the last max bytes written to it.
type tail struct {
	mu  sync.Mutex
	max int
	buf []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if over := len(t.buf) - t.max; over > 0 {
		t.buf = append(t.buf[:0], t.buf[over:]...)
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(t.buf))
}
