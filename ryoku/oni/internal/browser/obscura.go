package browser

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"ryoku/oni/wire"
)

// The light engine is Obscura run as `obscura mcp`: a child that speaks
// MCP (JSON-RPC, one message per line) on its standard input and output,
// so it opens no port. It gets a minimal environment, a working folder and
// home of Oni's own in the runtime folder, and no profile: Obscura keeps
// cookies in memory only. Its default refusal of addresses on this machine
// and the private network stays on: Oni never passes
// --allow-private-network or OBSCURA_ALLOW_PRIVATE_NETWORK.
//
// The typed verbs map onto Obscura's tools:
//
//	open           browser_navigate {url, waitUntil: load}
//	snapshot       browser_snapshot {max_chars}; --interactive: browser_interactive_elements
//	click          browser_click {ref}
//	fill           browser_fill {ref, value}
//	type           browser_type {ref, text}
//	press          browser_press_key {key}
//	select         browser_fill_form {fields: [{ref, value, type: select}]}
//	check/uncheck  browser_fill_form {fields: [{ref, type: check|uncheck}]}
//	scroll         browser_scroll {direction, amount}
//	wait --text    browser_wait_for_text {text, timeout}
//	wait --url     browser_wait_for_function {function: a fixed RegExp test of location.href}
//	wait --load    browser_wait_for_function {function: a fixed document.readyState test}
//	tab list       browser_tab_list (Obscura's tab-N shows as tN)
//	tab new        browser_tab_new {url}
//	tab switch     browser_tab_switch {tab_id}
//	tab close      browser_tab_close {tab_id}
//	screenshot     browser_screenshot (the PNG is written to the runtime folder)
//	get url        browser_evaluate location.href
//	get title      browser_evaluate document.title
//	get text       browser_evaluate the body's or the ref's innerText
//
// browser_evaluate only ever runs the fixed expressions above, with the
// agent's operands passed as JSON string literals; no other Obscura tool
// is called. Snapshot options other than --interactive and annotated
// screenshots exist only in the full engine.

// lightTools are the Obscura tools Oni calls; a build without one of them
// is refused at start.
var lightTools = []string{
	"browser_navigate", "browser_snapshot", "browser_interactive_elements", "browser_click",
	"browser_fill", "browser_type", "browser_press_key", "browser_fill_form", "browser_scroll",
	"browser_wait_for_text", "browser_wait_for_function", "browser_tab_list", "browser_tab_new",
	"browser_tab_switch", "browser_tab_close", "browser_screenshot", "browser_evaluate",
}

// maxLightLine is the longest message Oni reads from Obscura; a screenshot
// comes as one base64 line.
const maxLightLine = 64 << 20

var (
	errNeedsFull   = errors.New("the page needs the full browser")
	errLightOption = wire.NewError(wire.CodeUnsupported, "Oni's light browser takes only --interactive for a snapshot and no --annotate for a screenshot. Leave the option out, or ask for the full browser with --engine full.")
	errPrivateNet  = wire.NewError(wire.CodeDenied, "Oni's light browser does not open pages on this machine or on the private network.")
	errNoViewport  = wire.NewError(wire.CodeUnsupported, "Oni's light browser cannot draw this page. Ask for the full browser with --engine full.")
	errStaleRef    = wire.NewError(wire.CodeNotFound, "That element is not on the page any more. Take a new snapshot and use its refs.")
	errNoTab       = wire.NewError(wire.CodeNotFound, "There is no such tab. List the tabs to see their ids.")
	errLoad        = wire.NewError(wire.CodeUnavailable, "The page could not be loaded.")
	errSlowPage    = wire.NewError(wire.CodeTimeout, "The page did not get there in time.")
)

// lightProc is one running `obscura mcp`.
type lightProc struct {
	cmd  *exec.Cmd
	in   io.WriteCloser
	done chan struct{}
	tail *tailBuffer

	// write keeps requests and the replies to Obscura's own requests whole.
	write sync.Mutex
	// msgs carries every message Obscura sends that answers a request;
	// it closes when its output ends.
	msgs chan mcpMessage
	next int64
}

type mcpMessage struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// mcpContent is one part of a tool result.
type mcpContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
	Data string `json:"data"`
}

// lightFailure is a tool result Obscura marked as an error. Its text may
// quote the page, so it goes to the log only.
type lightFailure struct{ text string }

func (f *lightFailure) Error() string { return f.text }

// lightEnv is Obscura's whole environment.
func lightEnv(home string) []string {
	env := []string{
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"XDG_CACHE_HOME=" + filepath.Join(home, ".cache"),
		"XDG_DATA_HOME=" + filepath.Join(home, ".local", "share"),
		"PATH=/usr/bin:/bin",
	}
	for _, name := range []string{"LANG", "LANGUAGE", "LC_ALL", "LC_CTYPE", "LC_MESSAGES", "TZ"} {
		if v, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+v)
		}
	}
	return env
}

// startLight runs exe mcp and returns once it answered initialize and
// listed every tool Oni calls.
func startLight(ctx context.Context, exe string, lay layout, timeout time.Duration) (*lightProc, error) {
	cmd := exec.Command(exe, "mcp")
	cmd.Dir = lay.light()
	cmd.Env = lightEnv(lay.light())
	tail := &tailBuffer{limit: 8 << 10}
	cmd.Stderr = tail
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	// a pipe of Oni's own, which Wait leaves to the reader
	out, outW, err := os.Pipe()
	if err != nil {
		in.Close()
		return nil, err
	}
	cmd.Stdout = outW
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	err = cmd.Start()
	outW.Close()
	if err != nil {
		out.Close()
		return nil, err
	}
	p := &lightProc{cmd: cmd, in: in, done: make(chan struct{}), tail: tail, msgs: make(chan mcpMessage, 4)}
	go p.read(out)
	go func() {
		cmd.Wait()
		close(p.done)
	}()
	sctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if err := p.handshake(sctx); err != nil {
		p.stop()
		return nil, fmt.Errorf("%w: %s", err, tail.String())
	}
	return p, nil
}

func (p *lightProc) handshake(ctx context.Context) error {
	init := map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]string{"name": "onid", "version": "1"},
	}
	if _, err := p.request(ctx, "initialize", init); err != nil {
		return err
	}
	if err := p.send(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}); err != nil {
		return err
	}
	raw, err := p.request(ctx, "tools/list", map[string]any{})
	if err != nil {
		return err
	}
	var list struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return err
	}
	have := map[string]bool{}
	for _, t := range list.Tools {
		have[t.Name] = true
	}
	for _, name := range lightTools {
		if !have[name] {
			return fmt.Errorf("obscura has no %s tool", name)
		}
	}
	return nil
}

// read passes on replies and answers Obscura's own requests: ping with an
// empty result, anything else with method not found.
func (p *lightProc) read(out io.ReadCloser) {
	defer close(p.msgs)
	defer out.Close()
	s := bufio.NewScanner(out)
	s.Buffer(make([]byte, 0, 64<<10), maxLightLine)
	for s.Scan() {
		var msg mcpMessage
		if json.Unmarshal(s.Bytes(), &msg) != nil {
			continue
		}
		switch {
		case msg.Method != "" && len(msg.ID) > 0:
			reply := map[string]any{"jsonrpc": "2.0", "id": msg.ID}
			if msg.Method == "ping" {
				reply["result"] = map[string]any{}
			} else {
				reply["error"] = map[string]any{"code": -32601, "message": "method not found"}
			}
			p.send(reply)
		case len(msg.ID) > 0:
			select {
			case p.msgs <- msg:
			case <-p.done:
				return
			}
		}
	}
	if err := s.Err(); err != nil {
		fmt.Fprintf(p.tail, "\nOni stopped reading Obscura: %v", err)
		syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL)
	}
}

func (p *lightProc) send(msg any) error {
	b, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	p.write.Lock()
	defer p.write.Unlock()
	_, err = p.in.Write(append(b, '\n'))
	return err
}

// request sends one request and waits for its reply. Replies to requests
// given up on earlier are skipped.
func (p *lightProc) request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	p.next++
	id := p.next
	if err := p.send(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
		return nil, err
	}
	for {
		select {
		case msg, ok := <-p.msgs:
			if !ok {
				return nil, errors.New("obscura ended")
			}
			if string(msg.ID) != strconv.FormatInt(id, 10) {
				continue
			}
			if msg.Error != nil {
				return nil, fmt.Errorf("obscura refused %s: %d %s", method, msg.Error.Code, msg.Error.Message)
			}
			return msg.Result, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// tool calls one Obscura tool. A result marked as an error is a
// *lightFailure.
func (p *lightProc) tool(ctx context.Context, name string, args map[string]any) ([]mcpContent, error) {
	if args == nil {
		args = map[string]any{}
	}
	raw, err := p.request(ctx, "tools/call", map[string]any{"name": name, "arguments": args})
	if err != nil {
		return nil, err
	}
	var res struct {
		Content []mcpContent `json:"content"`
		IsError bool         `json:"isError"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, err
	}
	if res.IsError {
		var text []string
		for _, c := range res.Content {
			text = append(text, c.Text)
		}
		return nil, &lightFailure{text: strings.Join(text, "\n")}
	}
	return res.Content, nil
}

// stop closes Obscura's input, which ends it, then kills what is left of
// its process group.
func (p *lightProc) stop() {
	if p == nil {
		return
	}
	p.in.Close()
	pgid := p.cmd.Process.Pid
	select {
	case <-p.done:
	case <-time.After(2 * time.Second):
		syscall.Kill(-pgid, syscall.SIGTERM)
		select {
		case <-p.done:
		case <-time.After(2 * time.Second):
			syscall.Kill(-pgid, syscall.SIGKILL)
			<-p.done
		}
	}
	syscall.Kill(-pgid, syscall.SIGKILL)
}

func (p *lightProc) alive() bool {
	select {
	case <-p.done:
		return false
	default:
		return true
	}
}

// lightCall runs one tool with the call timeout and turns a failure into a
// fixed sentence; the raw text goes to the log.
func (r *run) lightCall(ctx context.Context, name string, args map[string]any) ([]mcpContent, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	content, err := r.inst.light.tool(ctx, name, args)
	if err == nil {
		return content, nil
	}
	if ctx.Err() != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, errTimedOut
		}
		return nil, ctx.Err()
	}
	var f *lightFailure
	if errors.As(err, &f) {
		r.m.logf("%s: %s", name, f.text)
		return nil, err
	}
	r.m.logf("%s: %v: %s", name, err, r.inst.light.tail.String())
	return nil, errReply
}

// lightError is the fixed sentence for an Obscura failure.
func lightError(err error) error {
	var f *lightFailure
	if !errors.As(err, &f) {
		return err
	}
	switch msg := f.text; {
	case strings.Contains(msg, "unknown ref"):
		return errStaleRef
	case strings.Contains(msg, "No such tab"):
		return errNoTab
	case strings.Contains(msg, "private/internal IP") || strings.Contains(msg, "SSRF"):
		return errPrivateNet
	case strings.Contains(msg, "Timeout") || strings.Contains(msg, "timed out"):
		return errSlowPage
	case strings.Contains(msg, "Network error"):
		return errLoad
	case strings.Contains(msg, "no renderable viewport"):
		return errNoViewport
	}
	return errBrowser
}

// engineFailed reports whether a navigation failed in Obscura itself rather
// than on the network, the address guard or the clock.
func engineFailed(err error) bool {
	var f *lightFailure
	if !errors.As(err, &f) {
		return false
	}
	for _, s := range []string{"Network error", "private/internal IP", "SSRF", "Timeout", "timed out"} {
		if strings.Contains(f.text, s) {
			return false
		}
	}
	return true
}

func text(content []mcpContent) string {
	var b strings.Builder
	for _, c := range content {
		if c.Type == "text" {
			b.WriteString(c.Text)
		}
	}
	return b.String()
}

// eval runs one of Oni's fixed expressions and decodes its JSON value.
func (r *run) eval(ctx context.Context, expr string, v any) error {
	content, err := r.lightCall(ctx, "browser_evaluate", map[string]any{"expression": "JSON.stringify((" + expr + ") ?? null)"})
	if err != nil {
		return lightError(err)
	}
	if json.Unmarshal([]byte(text(content)), v) != nil {
		r.m.logf("browser_evaluate: unreadable value")
		return errReply
	}
	return nil
}

func (r *run) lightURL(ctx context.Context) (string, error) {
	var url string
	err := r.eval(ctx, "location.href", &url)
	return url, err
}

// jsString is s as a JavaScript string literal.
func jsString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// lightRef is a ref as Obscura names it, without the @.
func lightRef(ref string) string { return strings.TrimPrefix(ref, "@") }

// Obscura names tabs tab-N; agents see tN, as with the full engine.
func toLightTab(tab string) string   { return "tab-" + strings.TrimPrefix(tab, "t") }
func fromLightTab(tab string) string { return "t" + strings.TrimPrefix(tab, "tab-") }

var (
	tabLine    = regexp.MustCompile(`^([* ]) (tab-[0-9]+)  (\S*)  (".*")$`)
	openedTab  = regexp.MustCompile(`\btab-([0-9]+)\b`)
	elementRef = regexp.MustCompile(`^ref=(e[0-9]+-[0-9]+) \S+ ("(?:[^"\\]|\\.)*")(.*)$`)
	roleWord   = regexp.MustCompile(`\brole=(\S+)`)
)

// blankPage is the light engine's empty page and the page a refused
// navigation is left for.
const blankPage = "about:blank"

// lightNavigate runs a verb that loads url after approving its site, then
// approves the site the page ended on; a page that went somewhere refused
// is left for a blank one. It returns the address and its site.
func (r *run) lightNavigate(ctx context.Context, url, tool string, args map[string]any) ([]mcpContent, string, string, error) {
	if err := r.visit(ctx, site(url)); err != nil {
		return nil, "", "", err
	}
	content, err := r.lightCall(ctx, tool, args)
	if err != nil {
		if r.handOver && engineFailed(err) {
			return nil, "", "", errNeedsFull
		}
		var f *lightFailure
		if errors.As(err, &f) {
			// Obscura keeps the address it failed to load
			r.lightCall(context.WithoutCancel(ctx), "browser_navigate", map[string]any{"url": blankPage})
		}
		return nil, "", "", lightError(err)
	}
	end, err := r.lightURL(ctx)
	if err != nil {
		return nil, "", "", err
	}
	s, err := r.gate(ctx, end)
	if err != nil {
		r.lightCall(context.WithoutCancel(ctx), "browser_navigate", map[string]any{"url": blankPage})
		return nil, "", "", err
	}
	if r.handOver && r.looksEmpty(ctx) {
		return nil, "", "", errNeedsFull
	}
	return content, end, s, nil
}

// looksEmpty reports a page with neither text nor anything to click or
// type in: what a page Obscura could not run looks like.
func (r *run) looksEmpty(ctx context.Context) bool {
	var n [2]int
	err := r.eval(ctx, `[document.body ? document.body.innerText.trim().length : 0, document.querySelectorAll("a[href],button,input,select,textarea,[role],[onclick],[tabindex]").length]`, &n)
	return err == nil && n[0] == 0 && n[1] == 0
}

// doLight runs c on the light engine.
func (r *run) doLight(ctx context.Context, c Command) (any, error) {
	switch c.Verb {
	case VerbOpen:
		_, end, s, err := r.lightNavigate(ctx, c.URL, "browser_navigate", map[string]any{"url": c.URL, "waitUntil": "load"})
		if err != nil {
			return nil, err
		}
		p := r.page(s)
		if err := r.eval(ctx, "document.title", &p.Title); err != nil {
			return nil, err
		}
		return OpenResult{URL: end, Page: p, Engine: wire.BrowserEngineLight}, nil
	case VerbTabNew:
		var content []mcpContent
		var err error
		if c.URL != "" {
			content, _, _, err = r.lightNavigate(ctx, c.URL, "browser_tab_new", map[string]any{"url": c.URL})
		} else {
			content, err = r.lightCall(ctx, "browser_tab_new", nil)
			err = lightError(err)
		}
		if err != nil {
			return nil, err
		}
		url, err := r.lightURL(ctx)
		if err != nil {
			return nil, err
		}
		tab := ""
		if m := openedTab.FindStringSubmatch(text(content)); m != nil {
			tab = "t" + m[1]
		}
		return TabResult{Tab: tab, URL: url}, nil
	case VerbTabList:
		content, err := r.lightCall(ctx, "browser_tab_list", nil)
		if err != nil {
			return nil, lightError(err)
		}
		return r.lightTabs(text(content)), nil
	case VerbTabSwitch:
		if _, err := r.lightCall(ctx, "browser_tab_switch", map[string]any{"tab_id": toLightTab(c.Tab)}); err != nil {
			return nil, lightError(err)
		}
		url, err := r.lightURL(ctx)
		if err != nil {
			return nil, err
		}
		if _, err := r.gate(ctx, url); err != nil {
			return nil, err
		}
		return TabResult{Tab: c.Tab, URL: url}, nil
	case VerbTabClose:
		if _, err := r.lightCall(ctx, "browser_tab_close", map[string]any{"tab_id": toLightTab(c.Tab)}); err != nil {
			return nil, lightError(err)
		}
		return ClosedResult{Closed: c.Tab}, nil
	case VerbGetURL:
		url, err := r.lightURL(ctx)
		if err != nil {
			return nil, err
		}
		return URLResult{URL: url}, nil
	case VerbSnapshot:
		if c.Compact || c.URLs || c.Delta || c.Depth > 0 || c.Selector != "" {
			return nil, errLightOption
		}
	case VerbScreenshot:
		if c.Annotate {
			return nil, errLightOption
		}
	}
	url, err := r.lightURL(ctx)
	if err != nil {
		return nil, err
	}
	s, err := r.gate(ctx, url)
	if err != nil {
		return nil, err
	}
	switch c.Verb {
	case VerbSnapshot:
		tool, args := "browser_snapshot", map[string]any{"max_chars": maxOutput}
		if c.Interactive {
			tool, args = "browser_interactive_elements", map[string]any{"limit": 500}
		}
		content, err := r.lightCall(ctx, tool, args)
		if err != nil {
			return nil, lightError(err)
		}
		p := r.page(s)
		var lines string
		p.Title, lines = splitSnapshot(text(content))
		if c.Interactive {
			if err := r.eval(ctx, "document.title", &p.Title); err != nil {
				return nil, err
			}
		}
		p.Snapshot, _ = json.Marshal(lines)
		p.Refs = snapshotRefs(lines)
		return PageResult{URL: url, Page: p}, nil
	case VerbGetText:
		expr := `document.body ? document.body.innerText : ""`
		if c.Ref != "" {
			expr = `((e) => e ? e.innerText : null)(document.querySelector('[data-obscura-ref=' + ` + jsString(lightRef(c.Ref)) + ` + ']'))`
		}
		var t *string
		if err := r.eval(ctx, expr, &t); err != nil {
			return nil, err
		}
		if t == nil {
			return nil, errStaleRef
		}
		p := r.page(s)
		p.Text = truncate(*t, maxOutput)
		return PageResult{URL: url, Page: p}, nil
	case VerbGetTitle:
		p := r.page(s)
		if err := r.eval(ctx, "document.title", &p.Title); err != nil {
			return nil, err
		}
		return PageResult{URL: url, Page: p}, nil
	case VerbScreenshot:
		content, err := r.lightCall(ctx, "browser_screenshot", nil)
		if err != nil {
			return nil, lightError(err)
		}
		var png []byte
		for _, part := range content {
			if part.Type == "image" {
				png, err = base64.StdEncoding.DecodeString(part.Data)
				break
			}
		}
		if err != nil || len(png) == 0 {
			r.m.logf("browser_screenshot: no image in the answer")
			return nil, errReply
		}
		path := r.m.shotPath()
		if err := os.WriteFile(path, png, 0o600); err != nil {
			return nil, err
		}
		r.m.keepShot(r.inst, path)
		return ScreenshotResult{Path: path, URL: url}, nil
	case VerbWait:
		var tool string
		var args map[string]any
		waited := "load"
		switch {
		case c.Text != "":
			waited = "text"
			tool, args = "browser_wait_for_text", map[string]any{"text": c.Text, "timeout": waitTimeout / 1000}
		case c.URL != "":
			waited = "url"
			tool, args = "browser_wait_for_function", map[string]any{"function": "new RegExp(" + jsString(globRegexp(c.URL)) + ").test(location.href)", "timeout": waitTimeout}
		case c.Load == "domcontentloaded":
			tool, args = "browser_wait_for_function", map[string]any{"function": `document.readyState !== "loading"`, "timeout": waitTimeout}
		default:
			tool, args = "browser_wait_for_function", map[string]any{"function": `document.readyState === "complete"`, "timeout": waitTimeout}
		}
		if _, err := r.lightCall(ctx, tool, args); err != nil {
			return nil, lightError(err)
		}
		after, err := r.lightURL(ctx)
		if err != nil {
			return nil, err
		}
		return WaitResult{Waited: waited, URL: after}, nil
	}
	var tool string
	var args map[string]any
	ref := lightRef(c.Ref)
	switch c.Verb {
	case VerbClick:
		tool, args = "browser_click", map[string]any{"ref": ref}
	case VerbFill:
		tool, args = "browser_fill", map[string]any{"ref": ref, "value": c.Text}
	case VerbType:
		tool, args = "browser_type", map[string]any{"ref": ref, "text": c.Text}
	case VerbPress:
		tool, args = "browser_press_key", map[string]any{"key": c.Key}
	case VerbCheck, VerbUncheck:
		tool, args = "browser_fill_form", map[string]any{"fields": []map[string]any{{"ref": ref, "value": "", "type": c.Verb}}}
	case VerbSelect:
		fields := make([]map[string]any, 0, len(c.Values))
		for _, v := range c.Values {
			fields = append(fields, map[string]any{"ref": ref, "value": v, "type": "select"})
		}
		tool, args = "browser_fill_form", map[string]any{"fields": fields}
	case VerbScroll:
		tool, args = "browser_scroll", map[string]any{"direction": c.Direction, "amount": c.Amount}
	default:
		return nil, invalid("That is not a browser verb.")
	}
	if _, err := r.lightCall(ctx, tool, args); err != nil {
		return nil, lightError(err)
	}
	after, err := r.lightURL(ctx)
	if err != nil {
		return nil, err
	}
	return ActionResult{Done: c.Verb, Ref: c.Ref, URL: after}, nil
}

// splitSnapshot takes Obscura's "URL: ...\nTitle: ...\n\n" header off a
// snapshot and returns the title and the rest.
func splitSnapshot(s string) (title, rest string) {
	if strings.HasPrefix(s, "URL: ") {
		head, body, _ := strings.Cut(s, "\n\n")
		for _, line := range strings.Split(head, "\n") {
			if t, ok := strings.CutPrefix(line, "Title: "); ok {
				title = t
			}
		}
		return title, body
	}
	return "", s
}

// snapshotRefs maps each ref of Obscura's element lines to {role, name},
// in the shape the full engine gives.
func snapshotRefs(lines string) json.RawMessage {
	type entry struct {
		Role string `json:"role"`
		Name string `json:"name"`
	}
	refs := map[string]entry{}
	for _, line := range strings.Split(lines, "\n") {
		m := elementRef.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		name, err := strconv.Unquote(m[2])
		if err != nil {
			name = strings.Trim(m[2], `"`)
		}
		e := entry{Name: name}
		if role := roleWord.FindStringSubmatch(m[3]); role != nil {
			e.Role = role[1]
		}
		refs[m[1]] = e
	}
	b, _ := json.Marshal(refs)
	return b
}

// lightTabs lists the tabs, keeping titles only for approved sites.
func (r *run) lightTabs(list string) TabsResult {
	res := TabsResult{Untrusted: UntrustedNotice, Tabs: []Tab{}}
	for _, line := range strings.Split(list, "\n") {
		m := tabLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		tab := Tab{ID: fromLightTab(m[2]), Active: m[1] == "*", URL: m[3], Site: site(m[3])}
		if tab.Site != "" && r.approved(tab.Site) {
			if title, err := strconv.Unquote(m[4]); err == nil {
				tab.Title = title
			} else {
				tab.Title = strings.Trim(m[4], `"`)
			}
		}
		res.Tabs = append(res.Tabs, tab)
	}
	return res
}

// globRegexp turns a URL pattern in which * stands for any text into an
// anchored regular expression.
func globRegexp(pattern string) string {
	parts := strings.Split(pattern, "*")
	for i, p := range parts {
		parts[i] = regexp.QuoteMeta(p)
	}
	return "^" + strings.Join(parts, ".*") + "$"
}

// truncate cuts s to at most n characters.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	i := 0
	for j := range s {
		if i == n {
			return s[:j]
		}
		i++
	}
	return s
}
