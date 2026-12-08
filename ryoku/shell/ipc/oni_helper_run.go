package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"strings"
	"time"
	"unicode/utf8"
)

// Answers, read aloud and the rest of what onid does for the helper all go
// through the ryoni CLI, one process per request, as `ryoni action` does.

const (
	oniHelperRunLongest   = 5 * time.Minute
	oniHelperSpeakLongest = 30 * time.Minute
	oniHelperLineMax      = 1 << 20
	oniHelperMenuStale    = time.Minute
)

// oniHelperRunEvent is one line of `ryoni helper run` (wire.HelperEvent).
type oniHelperRunEvent struct {
	Run          string `json:"run"`
	Thread       string `json:"thread"`
	Kind         string `json:"kind"`
	Text         string `json:"text"`
	Model        string `json:"model"`
	Provider     string `json:"provider"`
	ModelName    string `json:"modelName"`
	ProviderName string `json:"providerName"`
	Tokens       int    `json:"tokens"`
	Error        string `json:"error"`
	Code         string `json:"code"`
}

// oniHelperSpeakEvent is one line of `ryoni helper speak` (wire.HelperSpeakEvent).
type oniHelperSpeakEvent struct {
	Run     string `json:"run"`
	Kind    string `json:"kind"`
	Index   int    `json:"index"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
	Voice   string `json:"voice"`
	Stopped bool   `json:"stopped"`
	Error   string `json:"error"`
}

type oniHelperImage struct {
	Mime string `json:"mime"`
	Data string `json:"data"`
}

type oniHelperContext struct {
	App    string `json:"app"`
	URL    string `json:"url"`
	Title  string `json:"title"`
	Mode   string `json:"mode"`
	Source string `json:"source"`
}

// oniHelperRunArgs is wire.HelperRunArgs.
type oniHelperRunArgs struct {
	Action     string           `json:"action"`
	Prompt     string           `json:"prompt"`
	Text       string           `json:"text"`
	Context    oniHelperContext `json:"context"`
	Language   string           `json:"language"`
	Tone       string           `json:"tone"`
	Model      string           `json:"model"`
	Thread     string           `json:"thread"`
	Regenerate bool             `json:"regenerate"`
	Edit       bool             `json:"edit,omitempty"`
	Images     []oniHelperImage `json:"images,omitempty"`
}

// oniHelperRunRequest is what QML sends to oni.helper.run.
type oniHelperRunRequest struct {
	Action   string   `json:"action"`
	Title    string   `json:"title"`
	Prompt   string   `json:"prompt"`
	Language string   `json:"language"`
	Tone     string   `json:"tone"`
	Model    string   `json:"model"`
	Text     string   `json:"text"`
	Copied   bool     `json:"copied"`
	Context  []string `json:"context"`
	Image    string   `json:"image"`
}

// oniHelperCLI runs one ryoni verb and returns its stdout. Only a one-line
// sentence ryoni gives passes through as the error; anything else becomes
// failure.
func oniHelperCLI(ctx context.Context, stdin []byte, failure string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "ryoni", args...)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stdout, stderr oniMachineOutput
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, errors.New(failure)
		}
		return nil, oniHelperSentence(stderr.String(), failure)
	}
	if stdout.overflow {
		return nil, errors.New(failure)
	}
	return stdout.Bytes(), nil
}

// oniHelperSentence takes the first line ryoni wrote as the reason, when it
// reads as a sentence for the person.
func oniHelperSentence(stderr, failure string) error {
	line, _, _ := strings.Cut(strings.TrimSpace(stderr), "\n")
	line = strings.TrimSpace(strings.TrimPrefix(line, "ryoni:"))
	if line == "" || len(line) > 300 || !utf8.ValidString(line) || strings.ContainsAny(line, "\x00\x1b") {
		return errors.New(failure)
	}
	return errors.New(line)
}

// startRun opens a new thread on the selection.
func (h *oniHelper) startRun(req oniHelperRunRequest) (int, error) {
	epoch, err := h.access()
	if err != nil {
		return 0, err
	}
	req.Action = strings.TrimSpace(req.Action)
	req.Prompt = strings.TrimSpace(req.Prompt)
	if req.Action == "" && req.Prompt == "" {
		return 0, errors.New("Choose an action or type a question")
	}
	if req.Action == "" {
		req.Action = "ask"
	}
	if len(req.Prompt) > oniHelperTextMax || len(req.Text) > oniHelperTextMax || !utf8.ValidString(req.Prompt+req.Text+req.Title) {
		return 0, errors.New("Text is too large")
	}
	images, err := h.runImages(req)
	if err != nil {
		return 0, err
	}
	h.mu.Lock()
	if !h.current(epoch) {
		h.mu.Unlock()
		return 0, errOniHelperOff
	}
	text := h.selection.Text
	if req.Text != "" {
		text = req.Text
	} else if req.Copied {
		text = h.copied
	}
	if strings.TrimSpace(text) == "" && req.Prompt == "" && len(images) == 0 {
		h.mu.Unlock()
		return 0, errOniHelperNoText
	}
	sel := h.selection
	args := oniHelperRunArgs{
		Action: req.Action, Prompt: req.Prompt, Text: text, Language: req.Language, Tone: req.Tone, Model: req.Model,
		Context: oniHelperContext{App: sel.App, URL: sel.URL, Title: sel.Title, Mode: oniHelperMode(sel.Mode), Source: sel.Source},
		Images:  images,
	}
	stop := h.runStop
	h.frame.Thread = ""
	h.frame.Pages = nil
	h.frame.Undo = false
	h.undo = nil
	h.first = args
	index := h.beginPageLocked(args, req.Title, 0)
	h.mu.Unlock()
	if stop != nil {
		stop()
	}
	return index, nil
}

func oniHelperMode(mode string) string {
	if mode == "write" {
		return "write"
	}
	return "read"
}

// runImages captures the screen or reads ryoshot's region for the
// composer's chips.
func (h *oniHelper) runImages(req oniHelperRunRequest) ([]oniHelperImage, error) {
	screen := false
	for _, item := range req.Context {
		switch item {
		case "screen":
			screen = true
		case "region", "copied":
		default:
			return nil, errors.New("Choose what to add to the question")
		}
	}
	switch {
	case req.Image != "":
		data, err := oniReadImage(req.Image)
		if err != nil {
			return nil, err
		}
		return []oniHelperImage{{Mime: "image/png", Data: data}}, nil
	case screen:
		h.mu.Lock()
		output := h.frame.Anchor.Output
		capture := h.captureScreen
		h.mu.Unlock()
		if output == "" {
			output = h.focused().Output
		}
		data, err := capture(output)
		if err != nil {
			return nil, err
		}
		return []oniHelperImage{{Mime: "image/png", Data: data}}, nil
	}
	return nil, nil
}

// followup asks about the shown answer in the same thread. With edit it is
// the last question asked again in other words: another answer to the same
// turn. The thread's first question has no earlier turn to keep, so its edit
// starts the thread again on the same selection.
func (h *oniHelper) followup(prompt, model string, edit bool) (int, error) {
	epoch, err := h.access()
	if err != nil {
		return 0, err
	}
	prompt = strings.TrimSpace(prompt)
	if prompt == "" || len(prompt) > oniHelperTextMax || !utf8.ValidString(prompt) {
		return 0, errors.New("Type a follow-up question")
	}
	h.mu.Lock()
	if !h.current(epoch) {
		h.mu.Unlock()
		return 0, errOniHelperOff
	}
	if h.frame.Thread == "" || len(h.frame.Pages) == 0 {
		h.mu.Unlock()
		return 0, errOniHelperNoAnswer
	}
	last := h.frame.Pages[len(h.frame.Pages)-1]
	sel := h.selection
	args := oniHelperRunArgs{Action: "ask", Prompt: prompt, Thread: h.frame.Thread, Model: model,
		Context: oniHelperContext{App: sel.App, URL: sel.URL, Title: sel.Title, Mode: oniHelperMode(sel.Mode), Source: sel.Source}}
	turn := last.Turn + 1
	if edit {
		turn = last.Turn
		switch {
		case last.Prompt == "":
			h.mu.Unlock()
			return 0, errors.New("There is no question to edit")
		case turn == 0:
			if h.first.Prompt == "" {
				h.mu.Unlock()
				return 0, errors.New("There is no question to edit")
			}
			args = h.first
			args.Prompt, args.Model, args.Thread = prompt, model, ""
			h.first.Prompt = prompt
			h.frame.Thread = ""
		default:
			args.Edit = true
		}
	}
	stop := h.runStop
	index := h.beginPageLocked(args, prompt, turn)
	h.mu.Unlock()
	if stop != nil {
		stop()
	}
	return index, nil
}

// regenerate runs the thread's last question again, on another model when
// one is named. Only the last turn can be answered again: the thread holds
// the later turns on its answer.
func (h *oniHelper) regenerate(model string) (int, error) {
	epoch, err := h.access()
	if err != nil {
		return 0, err
	}
	h.mu.Lock()
	if !h.current(epoch) {
		h.mu.Unlock()
		return 0, errOniHelperOff
	}
	if h.frame.Thread == "" || len(h.frame.Pages) == 0 {
		h.mu.Unlock()
		return 0, errOniHelperNoAnswer
	}
	last := h.frame.Pages[len(h.frame.Pages)-1]
	sel := h.selection
	args := oniHelperRunArgs{Action: last.Action, Prompt: last.Prompt, Thread: h.frame.Thread, Model: model, Regenerate: true,
		Context: oniHelperContext{App: sel.App, URL: sel.URL, Title: sel.Title, Mode: oniHelperMode(sel.Mode), Source: sel.Source}}
	stop := h.runStop
	index := h.beginPageLocked(args, last.Title, last.Turn)
	h.mu.Unlock()
	if stop != nil {
		stop()
	}
	return index, nil
}

// beginPageLocked adds a writing page and starts its run. The caller stops
// the run that was writing before, after unlocking.
func (h *oniHelper) beginPageLocked(args oniHelperRunArgs, title string, turn int) int {
	if title == "" {
		title = args.Prompt
		if title == "" {
			title = args.Action
		}
	}
	if len(h.frame.Pages) >= oniHelperPagesMax {
		h.frame.Pages = h.frame.Pages[1:]
	}
	if n := len(h.frame.Pages); n > 0 && h.frame.Pages[n-1].State == "writing" {
		h.frame.Pages[n-1].State = "cancelled"
	}
	h.frame.Pages = append(h.frame.Pages, oniHelperPage{Turn: turn, Action: args.Action, Prompt: args.Prompt, Title: oniHelperPreview(title, 200), State: "writing"})
	index := len(h.frame.Pages) - 1
	h.frame.Page = index
	h.frame.Surface = "window"
	h.frame.Notice = ""
	h.runGen++
	gen := h.runGen
	ctx, stop := context.WithTimeout(context.Background(), oniHelperRunLongest)
	h.runStop = stop
	h.runStart = h.now()
	h.runPage = index
	h.approvals = nil
	input, _ := json.Marshal(args)
	h.publishLocked()
	h.background(func() { h.stream(ctx, stop, gen, input) })
	return index
}

// stream relays `ryoni helper run`'s events into the writing page.
func (h *oniHelper) stream(ctx context.Context, stop context.CancelFunc, gen uint64, input []byte) {
	defer stop()
	cmd := exec.CommandContext(ctx, "ryoni", "helper", "run")
	cmd.Stdin = bytes.NewReader(input)
	var stderr oniMachineOutput
	cmd.Stderr = &stderr
	pipe, err := cmd.StdoutPipe()
	ended := false
	if err == nil {
		err = cmd.Start()
	}
	if err == nil {
		scanner := bufio.NewScanner(pipe)
		scanner.Buffer(make([]byte, 0, 64<<10), oniHelperLineMax)
		for scanner.Scan() {
			var event oniHelperRunEvent
			if json.Unmarshal(scanner.Bytes(), &event) != nil {
				continue
			}
			if h.applyEvent(gen, event) {
				ended = true
			}
		}
		_, _ = io.Copy(io.Discard, pipe)
		err = cmd.Wait()
	}
	if ended {
		return
	}
	exit := 0
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		exit = exitErr.ExitCode()
	}
	switch {
	case ctx.Err() != nil || exit == 3:
		h.endPage(gen, "cancelled", "", "cancelled")
	case err != nil:
		h.endPage(gen, "error", oniHelperSentence(stderr.String(), "Oni could not answer").Error(), "")
	default:
		h.endPage(gen, "error", "Oni could not answer", "")
	}
}

// applyEvent folds one event into the writing page; it reports whether the
// run has ended.
func (h *oniHelper) applyEvent(gen uint64, event oniHelperRunEvent) bool {
	h.mu.Lock()
	if gen != h.runGen || !h.on || h.runPage >= len(h.frame.Pages) {
		h.mu.Unlock()
		return false
	}
	page := &h.frame.Pages[h.runPage]
	if event.Run != "" {
		page.Run = event.Run
	}
	if event.Thread != "" && (h.frame.Thread == "" || h.frame.Thread == event.Thread) {
		h.frame.Thread = event.Thread
	}
	if event.Model != "" {
		page.Model = event.Model
	}
	if event.Provider != "" {
		page.Provider = event.Provider
	}
	if event.ModelName != "" {
		page.ModelName = oniHelperPreview(event.ModelName, 120)
	}
	if event.ProviderName != "" {
		page.ProviderName = oniHelperPreview(event.ProviderName, 80)
	}
	ended, claimChanged, errored := false, false, false
	switch event.Kind {
	case "start":
	case "delta":
		if len(page.Text)+len(event.Text) <= oniHelperAnswerMax && utf8.ValidString(event.Text) {
			page.Text += event.Text
		}
	case "done":
		if event.Text != "" && len(event.Text) <= oniHelperAnswerMax && utf8.ValidString(event.Text) {
			page.Text = event.Text
		}
		page.Tokens = event.Tokens
		page.State = "done"
		ended = true
	case "error":
		page.Error = oniHelperPreview(event.Error, 300)
		page.Code = event.Code
		if event.Code == "cancelled" {
			page.State = "cancelled"
		} else {
			page.State = "error"
			errored = true
			if !h.frame.Status.Ready && h.frame.Status.FixAction != "" {
				page.Fix, page.FixAction = h.frame.Status.Fix, h.frame.Status.FixAction
			}
		}
		ended = true
	case "approval":
		if oniHelperApprovalID(event.Text) {
			if h.approvals == nil {
				h.approvals = map[string]bool{}
			}
			h.approvals[event.Text] = true
			claimChanged = true
		}
	default:
		h.mu.Unlock()
		return false
	}
	if ended {
		h.runStop = nil
		if h.claimed != "" {
			h.claimed = ""
			h.frame.Approval = nil
			claimChanged = true
		}
	}
	epoch := h.epoch
	h.publishLocked()
	h.mu.Unlock()
	if claimChanged {
		h.refreshApprovals()
	}
	if errored {
		h.background(func() { h.refreshStatus(epoch, gen) })
	}
	return ended
}

func oniHelperApprovalID(id string) bool {
	return len(id) == 32 && strings.Trim(id, "0123456789abcdef") == ""
}

// endPage closes a run that ended without an event saying how.
func (h *oniHelper) endPage(gen uint64, state, message, code string) {
	h.mu.Lock()
	if gen != h.runGen || !h.on || h.runPage >= len(h.frame.Pages) {
		h.mu.Unlock()
		return
	}
	page := &h.frame.Pages[h.runPage]
	if page.State != "writing" {
		h.mu.Unlock()
		return
	}
	page.State, page.Error, page.Code = state, message, code
	h.runStop = nil
	claimed := h.claimed != ""
	h.claimed = ""
	h.frame.Approval = nil
	epoch := h.epoch
	h.publishLocked()
	h.mu.Unlock()
	if claimed {
		h.refreshApprovals()
	}
	if state == "error" {
		h.background(func() { h.refreshStatus(epoch, gen) })
	}
}

// cancel stops the writing page; killing ryoni closes its connection and
// onid cancels the run.
func (h *oniHelper) cancel() {
	h.mu.Lock()
	stop := h.runStop
	h.runStop = nil
	gen := h.runGen
	h.mu.Unlock()
	if stop != nil {
		stop()
		h.endPage(gen, "cancelled", "", "cancelled")
	}
}

// refreshStatus reads helper.status, and gives a failed page the fix.
func (h *oniHelper) refreshStatus(epoch, gen uint64) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := oniHelperCLI(ctx, nil, "", "helper", "status")
	var status oniHelperStatus
	if err != nil || json.Unmarshal(out, &status) != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.current(epoch) {
		return
	}
	h.frame.Status = status
	if gen == h.runGen && h.runPage < len(h.frame.Pages) {
		page := &h.frame.Pages[h.runPage]
		if page.State == "error" && !status.Ready && status.FixAction != "" {
			page.Fix, page.FixAction = status.Fix, status.FixAction
		}
	}
	h.publishLocked()
}

// refreshMenu reads the actions, the models and the status when a surface
// opens and what it holds is older than a minute.
func (h *oniHelper) refreshMenu(epoch uint64) {
	h.mu.Lock()
	if !h.current(epoch) || (!h.refresh.IsZero() && h.now().Sub(h.refresh) < oniHelperMenuStale) {
		h.mu.Unlock()
		return
	}
	h.refresh = h.now()
	h.mu.Unlock()
	h.reloadMenu(epoch)
}

func (h *oniHelper) reloadMenu(epoch uint64) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var actions struct {
		Actions json.RawMessage `json:"actions"`
	}
	var status oniHelperStatus
	actionsOut, actionsErr := oniHelperCLI(ctx, nil, "", "helper", "actions")
	modelsOut, modelsErr := oniHelperCLI(ctx, nil, "", "helper", "models")
	statusOut, statusErr := oniHelperCLI(ctx, nil, "", "helper", "status")
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.current(epoch) {
		return
	}
	if actionsErr == nil && json.Unmarshal(actionsOut, &actions) == nil && bytes.HasPrefix(bytes.TrimSpace(actions.Actions), []byte("[")) {
		h.frame.Actions = actions.Actions
	}
	if trimmed := bytes.TrimSpace(modelsOut); modelsErr == nil && json.Valid(trimmed) && bytes.HasPrefix(trimmed, []byte("[")) {
		h.frame.Models = append(json.RawMessage(nil), trimmed...)
	}
	if statusErr == nil && json.Unmarshal(statusOut, &status) == nil {
		h.frame.Status = status
	}
	h.publishLocked()
}

// handOver continues the thread in a Ryoni chat, which ryoni opens.
func (h *oniHelper) handOver() (any, error) {
	if _, err := h.access(); err != nil {
		return nil, err
	}
	h.mu.Lock()
	run := ""
	for i := len(h.frame.Pages) - 1; i >= 0; i-- {
		if h.frame.Pages[i].Run != "" {
			run = h.frame.Pages[i].Run
			break
		}
	}
	h.mu.Unlock()
	if run == "" {
		return nil, errOniHelperNoAnswer
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := oniHelperCLI(ctx, nil, "Oni could not open a chat in Ryoni", "helper", "continue", run)
	if err != nil {
		return nil, err
	}
	var result struct {
		Chat string `json:"chat"`
	}
	if json.Unmarshal(out, &result) != nil || result.Chat == "" {
		return nil, errors.New("Oni could not open a chat in Ryoni")
	}
	return result, nil
}

// keep keeps the selection (or text) as an excerpt in Ryoni.
func (h *oniHelper) keep(text string) error {
	epoch, err := h.access()
	if err != nil {
		return err
	}
	h.mu.Lock()
	sel := h.selection
	h.mu.Unlock()
	if text == "" {
		text = sel.Text
	}
	if strings.TrimSpace(text) == "" || len(text) > oniHelperTextMax || !utf8.ValidString(text) {
		return errors.New("Select some text to keep")
	}
	input, _ := json.Marshal(map[string]any{"text": text, "source": map[string]string{"app": sel.App, "url": sel.URL, "title": sel.Title}})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := oniHelperCLI(ctx, input, "Oni could not keep this excerpt", "helper", "keep"); err != nil {
		return err
	}
	h.notice(epoch, "Kept in Ryoni")
	return nil
}

// saveAction keeps a typed question as a menu row.
func (h *oniHelper) saveAction(title, prompt, mode string) (any, error) {
	epoch, err := h.access()
	if err != nil {
		return nil, err
	}
	title, prompt = strings.TrimSpace(title), strings.TrimSpace(prompt)
	if title == "" || prompt == "" || len(title) > 200 || len(prompt) > 4000 || !utf8.ValidString(title+prompt) {
		return nil, errors.New("Name the action and type its question")
	}
	if mode != "read" && mode != "write" && mode != "both" {
		mode = "both"
	}
	input, _ := json.Marshal(map[string]string{"title": title, "prompt": prompt, "mode": mode})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := oniHelperCLI(ctx, input, "Oni could not save this action", "helper", "action", "save")
	if err != nil {
		return nil, err
	}
	if !json.Valid(out) {
		return nil, errors.New("Oni could not save this action")
	}
	h.reloadMenu(epoch)
	return json.RawMessage(bytes.TrimSpace(out)), nil
}

func (h *oniHelper) removeAction(id string) error {
	epoch, err := h.access()
	if err != nil {
		return err
	}
	if id == "" || len(id) > 128 || strings.ContainsAny(id, " \t\n") {
		return errors.New("Choose a saved action")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := oniHelperCLI(ctx, nil, "Oni could not remove this action", "helper", "action", "remove", id); err != nil {
		return err
	}
	h.reloadMenu(epoch)
	return nil
}

// voices lists the read-aloud voices.
func (h *oniHelper) voices() (any, error) {
	if _, err := h.access(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := oniHelperCLI(ctx, nil, "Oni could not list the voices", "helper", "voices")
	if err != nil {
		return nil, err
	}
	if !json.Valid(out) {
		return nil, errors.New("Oni could not list the voices")
	}
	return json.RawMessage(bytes.TrimSpace(out)), nil
}

// speak reads text (or the shown answer) aloud. A new reading replaces the
// one before; the process runs only while it reads.
func (h *oniHelper) speak(text, voice string, speed float64) error {
	epoch, err := h.access()
	if err != nil {
		return err
	}
	text, err = h.shownAnswer(text)
	if err != nil {
		return err
	}
	if speed < 0 || speed > 4 || len(voice) > 512 {
		return errors.New("Choose a voice and speed")
	}
	input, _ := json.Marshal(map[string]any{"text": text, "voice": voice, "speed": speed})
	h.mu.Lock()
	if !h.current(epoch) {
		h.mu.Unlock()
		return errOniHelperOff
	}
	old := h.speakStop
	h.speakGen++
	gen := h.speakGen
	ctx, stop := context.WithTimeout(context.Background(), oniHelperSpeakLongest)
	h.speakStop = stop
	h.frame.Speak = oniHelperSpeak{State: "starting", Voice: voice, Speed: h.frame.Speak.Speed}
	if speed > 0 {
		h.frame.Speak.Speed = speed
	}
	h.publishLocked()
	h.mu.Unlock()
	if old != nil {
		old()
	}
	h.background(func() { h.readAloud(ctx, stop, gen, input) })
	return nil
}

func (h *oniHelper) readAloud(ctx context.Context, stop context.CancelFunc, gen uint64, input []byte) {
	defer stop()
	cmd := exec.CommandContext(ctx, "ryoni", "helper", "speak", "--json")
	cmd.Stdin = bytes.NewReader(input)
	var stderr oniMachineOutput
	cmd.Stderr = &stderr
	pipe, err := cmd.StdoutPipe()
	ended := false
	if err == nil {
		err = cmd.Start()
	}
	if err == nil {
		scanner := bufio.NewScanner(pipe)
		scanner.Buffer(make([]byte, 0, 4<<10), 64<<10)
		for scanner.Scan() {
			var event oniHelperSpeakEvent
			if json.Unmarshal(scanner.Bytes(), &event) != nil {
				continue
			}
			if h.applySpeak(gen, event) {
				ended = true
			}
		}
		_, _ = io.Copy(io.Discard, pipe)
		err = cmd.Wait()
	}
	if ended {
		return
	}
	var exitErr *exec.ExitError
	switch {
	case ctx.Err() != nil || errors.As(err, &exitErr) && exitErr.ExitCode() == 3:
		h.applySpeak(gen, oniHelperSpeakEvent{Kind: "done", Stopped: true})
	case err != nil:
		h.applySpeak(gen, oniHelperSpeakEvent{Kind: "error", Error: oniHelperSentence(stderr.String(), "Oni could not read this aloud").Error()})
	default:
		h.applySpeak(gen, oniHelperSpeakEvent{Kind: "done"})
	}
}

func (h *oniHelper) applySpeak(gen uint64, event oniHelperSpeakEvent) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if gen != h.speakGen || !h.on {
		return false
	}
	s := &h.frame.Speak
	if event.Run != "" {
		s.Run = event.Run
	}
	if event.Voice != "" {
		s.Voice = event.Voice
	}
	ended := false
	switch event.Kind {
	case "start":
		s.State = "reading"
	case "sentence":
		s.State = "reading"
		s.Index, s.Start, s.End = event.Index, event.Start, event.End
	case "done":
		s.State = "done"
		ended = true
	case "error":
		s.State = "error"
		s.Error = oniHelperPreview(event.Error, 300)
		ended = true
	default:
		return false
	}
	if ended {
		h.speakStop = nil
	}
	h.publishLocked()
	return ended
}

func (h *oniHelper) speakStopNow() {
	h.mu.Lock()
	stop := h.speakStop
	h.speakStop = nil
	gen := h.speakGen
	h.mu.Unlock()
	if stop != nil {
		stop()
		h.applySpeak(gen, oniHelperSpeakEvent{Kind: "done", Stopped: true})
	}
}

// syncApprovals takes, while a page writes, the approval its run named or
// the oldest one raised since it began, so the helper shows it in its own
// window; it returns the ids the separate pop-up must skip. It runs under
// the approval board's lock and never calls back into it.
func (h *oniHelper) syncApprovals(pending []oniMachineApproval) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.on {
		return nil
	}
	writing := h.runStop != nil && h.runPage < len(h.frame.Pages) && h.frame.Pages[h.runPage].State == "writing"
	pick := -1
	if writing {
		for i, approval := range pending {
			if h.approvals[approval.ID] {
				pick = i
				break
			}
		}
		if pick < 0 {
			for i, approval := range pending {
				if !approval.Arrived.Before(h.runStart) {
					pick = i
					break
				}
			}
		}
	}
	if pick < 0 {
		if h.claimed != "" {
			h.claimed = ""
			h.frame.Approval = nil
			h.publishLocked()
		}
		return nil
	}
	chosen := pending[pick]
	if h.claimed != chosen.ID {
		h.claimed = chosen.ID
		h.frame.Approval = chosen.Raw
		h.publishLocked()
	}
	return []string{chosen.ID}
}
