package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Dictation is Ryoku's own voice typing daemon (`ryoku-dictate`), reached over
// its unix socket. This file owns three things: the socket client, the
// `dictation` bus topic that the desktop renders, and the surface open/close
// that used to be Voxtype's.
//
// The daemon is started on demand and exits its model when idle, so nothing
// here assumes it is already up.

const (
	dictateService   = "ryoku-dictate"
	dictateIdleClose = 1500 * time.Millisecond
)

type dictationFrame struct {
	State   string  `json:"state"`
	Level   float64 `json:"level"`
	Peak    float64 `json:"peak"`
	Elapsed int64   `json:"elapsedMs"`
	Text    string  `json:"text,omitempty"`
	Error   string  `json:"error,omitempty"`
	Backend string  `json:"backend,omitempty"`
	Model   string  `json:"model,omitempty"`
	TookMs  int64   `json:"tookMs,omitempty"`
	Enabled bool    `json:"enabled"`
	// a tap that could not dictate: the card flashes this for a moment
	AttentionMs int64  `json:"attentionMs,omitempty"`
	Notice      string `json:"notice,omitempty"`
	// the engine's own automatic stop, so the card can measure against it
	MaxDurationSecs int64  `json:"maxDurationSecs,omitempty"`
	Device          string `json:"device,omitempty"`
	Mode            string `json:"mode,omitempty"`
	Language        string `json:"language,omitempty"`
	GPU             string `json:"gpu,omitempty"`
	// voice control: Action is "control" while Super+` listens for a command,
	// then Working holds the card open until Ryoku's Reply arrives
	Action  string `json:"action,omitempty"`
	Working bool   `json:"working,omitempty"`
	Reply   string `json:"reply,omitempty"`
	ReplyOK bool   `json:"replyOk,omitempty"`
	// where the typed words will land, so the card sits under it
	Caret *dictationCaret `json:"caret,omitempty"`
	// the wake word while a quiet capture listens for it, so the shell can
	// show that the microphone is open; Action is "wake" during that capture
	Wake string `json:"wake,omitempty"`
}

// dictationCaret is the focused field's caret, or the field when its app
// cannot say where the caret is, in output-local logical pixels.
type dictationCaret struct {
	Output string `json:"output"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	H      int    `json:"h"`
}

// lookupCaret asks `ryoku agent caret`, which reads only the position from
// the accessibility tree; tests swap it.
var lookupCaret = func(ctx context.Context) *dictationCaret {
	out, err := exec.CommandContext(ctx, "ryoku", "agent", "caret").Output()
	var spot dictationCaret
	if err != nil || json.Unmarshal(out, &spot) != nil || spot.Output == "" {
		return nil
	}
	return &spot
}

// placeCard puts the caret into this capture's frame once it is known, and
// never into a later capture's.
func (d *daemon) placeCard(turn int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	spot := lookupCaret(ctx)
	if spot == nil || d.voiceTurn.Load() != turn {
		return
	}
	d.changeDictation(func(frame *dictationFrame) {
		if d.voiceTurn.Load() == turn {
			frame.Caret = spot
		}
	})
}

type dictateConn struct {
	mu   sync.Mutex
	conn net.Conn
}

func dictateSocket() string {
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if runtime == "" {
		return filepath.Join(os.TempDir(), fmt.Sprintf("ryoku-dictate-%d.sock", os.Getuid()))
	}
	return filepath.Join(runtime, "ryoku-dictate.sock")
}

// send writes one command line and returns the reply lines up to "ok" or "end".
//
// The daemon is started on demand and restarts when it is updated, so the
// cached connection is routinely a few seconds stale: the first write into it
// succeeds into the kernel buffer and only the reply then fails. One retry on a
// fresh socket is what turns that into a tap that works rather than a keybind
// that silently does nothing.
func (c *dictateConn) send(line string) ([]string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	replies, err := c.exchange(line)
	var refused engineRefusal
	if err == nil || errors.As(err, &refused) {
		return replies, err
	}
	if c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
	}
	return c.exchange(line)
}

// exchange needs a live connection and runs one command over it.
func (c *dictateConn) exchange(line string) ([]string, error) {
	if c.conn == nil {
		conn, err := net.DialTimeout("unix", dictateSocket(), 400*time.Millisecond)
		if err != nil {
			return nil, err
		}
		c.conn = conn
	}
	conn := c.conn
	_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
	if _, err := conn.Write([]byte(line + "\n")); err != nil {
		return nil, err
	}
	timeout := 2 * time.Second
	if line == "start" || strings.HasPrefix(line, "start ") || line == "toggle" {
		timeout = time.Minute
	}
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	reader := bufio.NewReader(conn)
	var replies []string
	for {
		text, err := reader.ReadString('\n')
		if err != nil {
			return replies, err
		}
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		replies = append(replies, text)
		if text == "ok" || text == "end" {
			return replies, nil
		}
		if reason, ok := strings.CutPrefix(text, "error "); ok {
			return replies, engineRefusal(reason)
		}
	}
}

// engineRefusal is the engine's own "error ..." answer: the command arrived
// and was turned down, so it ends the exchange and is never retried.
type engineRefusal string

func (e engineRefusal) Error() string { return string(e) }

func (c *dictateConn) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
	}
}

func (d *daemon) ensureDictate() error {
	socket := dictateSocket()
	ready := func() bool {
		conn, err := net.DialTimeout("unix", socket, 100*time.Millisecond)
		if err != nil {
			return false
		}
		_ = conn.Close()
		return true
	}
	if ready() {
		return nil
	}
	out, err := exec.Command("ryoku-host", "svc", "--user", "start", dictateService).CombinedOutput()
	if err != nil {
		why := strings.TrimSpace(string(out))
		if why == "" {
			why = err.Error()
		}
		return fmt.Errorf("voice engine could not start: %s", why)
	}
	for range 20 {
		if ready() {
			// the watcher must be listening before the capture's words are
			// broadcast, or a short command is lost on a cold start
			select {
			case d.dictWake <- struct{}{}:
			default:
			}
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return errors.New("voice engine did not open its socket; check the ryoku-dictate service log")
}

// startDictation registers the topic and the calls, then keeps one connection
// open to mirror the daemon's state into the desktop.
func (d *daemon) startDictation() {
	d.dictTopic = d.registerTopic("dictation")
	d.dictConn = &dictateConn{}
	d.dictWake = make(chan struct{}, 1)
	d.dictFrame = dictationFrame{State: "idle", Enabled: d.dictationEnabled(), Device: "auto", Mode: "paste"}

	d.registerCall("dictation.start", func(json.RawMessage) (any, error) {
		return d.dictateCommand("start")
	})
	d.registerCall("dictation.stop", func(json.RawMessage) (any, error) {
		return d.dictateCommand("stop")
	})
	d.registerCall("dictation.cancel", func(json.RawMessage) (any, error) {
		return d.dictateCommand("cancel")
	})
	d.registerCall("dictation.toggle", func(json.RawMessage) (any, error) {
		return d.dictateCommand("toggle")
	})
	d.registerCall("dictation.configure", func(raw json.RawMessage) (any, error) {
		var args struct {
			Device   string `json:"device"`
			Mode     string `json:"mode"`
			Language string `json:"language"`
			Model    string `json:"model"`
		}
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, err
		}
		for key, value := range map[string]string{
			"device": args.Device, "mode": args.Mode,
			"language": args.Language, "model": args.Model,
		} {
			if value == "" {
				continue
			}
			if _, err := d.dictateCommand("set " + key + " " + value); err != nil {
				return nil, err
			}
		}
		return d.dictateStatus()
	})
	d.registerCall("dictation.status", func(json.RawMessage) (any, error) {
		return d.dictateStatus()
	})

	d.publishDictation(d.currentDictation())
	go d.watchDictation()
	go d.wakeLoop(wakeEvery)
}

func (d *daemon) dictateCommand(command string) (any, error) {
	if err := d.ensureDictate(); err != nil {
		return nil, err
	}
	if command == "start" {
		// typing, not a command, even if a lost stream left a capture marked
		d.voiceCapture.Store(false)
	}
	// anything the owner starts takes the microphone from the wake listen,
	// and stops an answer being read so the microphone doesn't hear it
	if strings.HasPrefix(command, "start") || command == "toggle" {
		if d.voiceWake.Swap(false) {
			_, _ = d.dictConn.send("cancel capture")
		}
		if hush := d.voiceHush.Swap(nil); hush != nil {
			(*hush)()
		}
	}
	if _, err := d.dictConn.send(command); err != nil {
		return nil, err
	}
	return "ok", nil
}

// dictateStatus asks the daemon for the values the Hub edits and folds them
// into the topic, so a reload of the Hub needs no separate reader.
func (d *daemon) dictateStatus() (any, error) {
	d.refreshDictationEnabled()
	if _, err := os.Stat(dictateSocket()); os.IsNotExist(err) {
		return d.changeDictation(func(*dictationFrame) {}), nil
	}
	replies, err := d.dictConn.send("status")
	if err != nil {
		return nil, err
	}
	return d.changeDictation(func(frame *dictationFrame) {
		for _, line := range replies {
			key, value, ok := strings.Cut(line, " ")
			if !ok {
				continue
			}
			switch key {
			case "state":
				d.enterState(frame, value, false)
			case "model":
				frame.Model = value
			case "backend":
				frame.Backend = value
			case "device":
				frame.Device = value
			case "mode":
				frame.Mode = value
			case "language":
				frame.Language = value
			case "gpu":
				frame.GPU = value
			case "limit":
				frame.MaxDurationSecs, _ = strconv.ParseInt(value, 10, 64)
			}
		}
	}), nil
}

// enterState moves the frame to the daemon's new state, from the event stream
// or a status pull, whichever sees it first: it plays the listening tones and
// clears what belonged to the last recording.
func (d *daemon) enterState(frame *dictationFrame, value string, stream bool) {
	before := frame.State
	frame.State = value
	if value == before {
		return
	}
	// a quiet capture waiting for the wake word: no card, no tones
	if value == "recording" && d.voiceWake.Load() {
		frame.Action = "wake"
		return
	}
	if value != "recording" && frame.Action == "wake" {
		if stream && (value == "idle" || value == "error") {
			d.voiceWake.Store(false)
		}
		return
	}
	if value == "recording" {
		d.playSound(soundVoiceStart)
		frame.Level, frame.Peak, frame.Text, frame.Error = 0, 0, "", ""
		frame.Notice, frame.AttentionMs = "", 0
		if !d.voiceFollowUp.Swap(false) {
			frame.Reply, frame.ReplyOK = "", false
		}
		frame.Action, frame.Working, frame.Caret = "", false, nil
		if d.voiceCapture.Load() {
			frame.Action = "control"
		}
		turn := d.voiceTurn.Add(1)
		// a command has no caret to follow
		if frame.Action == "" {
			go d.placeCard(turn)
		}
		return
	}
	if before == "recording" {
		d.playSound(soundVoiceStop)
	}
	// a capture that ends without words. Only the stream knows: a status
	// pull can see idle while the capture's words are still queued in it.
	ending := before == "recording" || before == "transcribing" || before == "loading"
	// A fast answer can queue the next capture before this stream reads
	// the previous turn's idle. Recording consumes the follow-up flag.
	if value == "idle" && d.voiceFollowUp.Load() {
		return
	}
	if stream && (value == "idle" || value == "error") && ending && d.voiceCapture.Swap(false) {
		frame.Working = false
	}
}

// changeDictation applies one change to the newest frame and publishes it.
// The event stream, status pulls and voice replies all write the frame, and
// without this lock one writer's stale copy drops the other's fields.
func (d *daemon) changeDictation(change func(*dictationFrame)) dictationFrame {
	d.dictWriteMu.Lock()
	defer d.dictWriteMu.Unlock()
	frame := d.currentDictation()
	change(&frame)
	d.publishDictation(frame)
	return frame
}

func (d *daemon) currentDictation() dictationFrame {
	d.dictateMu.Lock()
	defer d.dictateMu.Unlock()
	return d.dictFrame
}

// publishDictation merges a frame into the topic. Byte-identical frames are
// suppressed by the topic, so a level stream at 25 Hz stays cheap.
func (d *daemon) publishDictation(frame dictationFrame) {
	d.dictateMu.Lock()
	// Keep the fields the event stream does not carry.
	if frame.Device == "" {
		frame.Device = d.dictFrame.Device
	}
	if frame.Mode == "" {
		frame.Mode = d.dictFrame.Mode
	}
	if frame.MaxDurationSecs == 0 {
		frame.MaxDurationSecs = d.dictFrame.MaxDurationSecs
	}
	if frame.Language == "" {
		frame.Language = d.dictFrame.Language
	}
	if frame.GPU == "" {
		frame.GPU = d.dictFrame.GPU
	}
	// audio frames can arrive after the user changes the saved opt-in
	frame.Enabled = d.dictFrame.Enabled
	d.dictFrame = frame
	d.dictateMu.Unlock()

	body, err := json.Marshal(frame)
	if err != nil {
		return
	}
	d.dictTopic.publish(body)
}

// watchDictation mirrors the engine's events. A missing daemon is normal:
// it starts on demand and exits after idling.
func (d *daemon) watchDictation() {
	for {
		select {
		case <-d.quit:
			return
		default:
		}
		conn, err := net.DialTimeout("unix", dictateSocket(), 500*time.Millisecond)
		if err != nil {
			select {
			case <-time.After(700 * time.Millisecond):
			case <-d.dictWake:
			}
			continue
		}
		if _, err := d.dictateStatus(); err != nil {
			_ = conn.Close()
			continue
		}
		d.streamDictation(conn)
		_ = conn.Close()
	}
}

func (d *daemon) streamDictation(conn net.Conn) {
	reader := bufio.NewReader(conn)
	var recordingAt time.Time
	// The engine greets each connection with its state, written before the
	// status watchDictation pulled after dialing. Replaying it could end a
	// capture a tap started in between, so the first state line is dropped.
	greeted := false
	for {
		select {
		case <-d.quit:
			return
		default:
		}
		_ = conn.SetReadDeadline(time.Now().Add(30 * time.Second))
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		key, value, _ := strings.Cut(line, " ")
		if !greeted {
			greeted = true
			if key == "state" {
				continue
			}
		}
		if key == "enabled" {
			d.refreshDictationEnabled()
		}
		if key == "state" && value == "recording" {
			recordingAt = time.Now()
		}
		var run string
		var turn int64
		var listen, drop bool
		d.changeDictation(func(frame *dictationFrame) {
			switch key {
			case "state":
				d.enterState(frame, value, true)
			case "level":
				if frame.Action == "wake" {
					break
				}
				if fields := strings.Fields(value); len(fields) == 2 {
					frame.Level, _ = strconv.ParseFloat(fields[0], 64)
					frame.Peak, _ = strconv.ParseFloat(fields[1], 64)
					if !recordingAt.IsZero() {
						frame.Elapsed = time.Since(recordingAt).Milliseconds()
					}
				}
			case "final":
				if frame.Action == "wake" {
					run, listen = d.wakeHeard(frame, unescapeDictation(value))
					turn = d.voiceTurn.Load()
					break
				}
				frame.Text = unescapeDictation(value)
				frame.Elapsed = 0
				if d.voiceCapture.Swap(false) && strings.TrimSpace(frame.Text) != "" {
					frame.Working, run, turn = true, frame.Text, d.voiceTurn.Load()
					frame.Reply, frame.ReplyOK = "", false
				}
			case "partial":
				// the wake listen's first words say whether to keep reading
				if frame.Action == "wake" {
					drop = notForUs(unescapeDictation(value), frame.Wake)
					break
				}
				// the words so far while the person talks
				if frame.State == "recording" {
					frame.Text = unescapeDictation(value)
				}
			case "took":
				frame.TookMs, _ = strconv.ParseInt(value, 10, 64)
			case "error":
				frame.Error = unescapeDictation(value)
			case "backend":
				frame.Backend = value
			case "model":
				frame.Model = unescapeDictation(value)
			case "gpu":
				frame.GPU = value
			}
		})
		// started after the working frame is out, so its reply comes later
		if run != "" {
			go d.runVoiceCommand(turn, run)
		}
		if listen {
			go d.listenForCommand()
		}
		if drop && d.voiceWake.Load() {
			go func() { _, _ = d.dictConn.send("cancel capture") }()
		}
	}
}

func unescapeDictation(text string) string {
	if !strings.Contains(text, "\\") {
		return text
	}
	var out strings.Builder
	for i := 0; i < len(text); i++ {
		if text[i] != '\\' || i+1 >= len(text) {
			out.WriteByte(text[i])
			continue
		}
		i++
		switch text[i] {
		case 'n':
			out.WriteByte('\n')
		case 'r':
			out.WriteByte('\r')
		case '\\':
			out.WriteByte('\\')
		default:
			// An unknown escape is the engine's own backslash: keep both bytes
			// rather than silently dropping one.
			out.WriteByte('\\')
			out.WriteByte(text[i])
		}
	}
	return out.String()
}

// dictationSetting is the last value of one key in dictation.conf.
func dictationSetting(name string) string {
	body, err := os.ReadFile(filepath.Join(ryokuConfigDir(), "dictation.conf"))
	if err != nil {
		return ""
	}
	found := ""
	for _, line := range strings.Split(string(body), "\n") {
		key, value, ok := strings.Cut(line, "=")
		if ok && strings.TrimSpace(key) == name {
			found = strings.TrimSpace(value)
		}
	}
	return found
}

// The saved opt-in is independent of whether the on-demand engine is running.
func (d *daemon) dictationEnabled() bool {
	value := dictationSetting("enabled")
	return value == "true" || value == "1" || value == "yes" || value == "on"
}

// voiceCommand runs what was said through `ryoku agent voice`, which owns the
// grammar, the TypeSafe and Ryoni fallbacks, and the desktop actions.
var voiceCommand = func(ctx context.Context, text string) ([]byte, error) {
	return exec.CommandContext(ctx, "ryoku", "agent", "voice", "--json", "--", text).Output()
}

func (d *daemon) runVoiceCommand(turn int64, text string) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	var result struct {
		Reply string `json:"reply"`
		OK    bool   `json:"ok"`
		Done  bool   `json:"done"`
	}
	out, err := voiceCommand(ctx, text)
	if err != nil || json.Unmarshal(out, &result) != nil || result.Reply == "" {
		result.Reply, result.OK = "Ryoku could not run that.", false
	}
	if d.voiceTurn.Load() != turn {
		return
	}
	d.changeDictation(func(frame *dictationFrame) {
		frame.Working, frame.Reply, frame.ReplyOK = false, result.Reply, result.OK
	})
	if dictationSetting("speak") == "true" {
		d.speakReply(ctx, result.Reply)
		if d.voiceTurn.Load() != turn {
			return
		}
	}
	// only after a command that worked: noise taken for words fails, and
	// listening on after it kept the microphone open in a loop
	if dictationSetting("follow_up") == "true" && result.OK && !result.Done {
		d.followUp(turn)
	}
}

// speakReply reads the answer aloud and returns when it has been said, so
// a follow-up listen starts after it. A new recording cuts it short.
func (d *daemon) speakReply(ctx context.Context, reply string) {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	d.voiceHush.Store(&stop)
	defer d.voiceHush.CompareAndSwap(&stop, nil)
	if err := readAloud(ctx, reply); err != nil && ctx.Err() == nil {
		log.Printf("ryoku-shell: read answer aloud: %v", err)
	}
}

// wakeEvery is how often the wake listen is checked and reopened.
var wakeEvery = 2 * time.Second

// wakeLoop keeps a quiet capture open while the wake word is on. Each one
// gives up after 30 s without speech and is opened again.
func (d *daemon) wakeLoop(every time.Duration) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-d.quit:
			return
		case <-tick.C:
			d.armWake()
		}
	}
}

// wakeWord is the word that starts a voice command without the shortcut,
// or "" while that is off. English speech models spell "Ryoku" a different
// way each time, so the default is a word they know.
func wakeWord() string {
	if dictationSetting("wake") != "true" || dictationSetting("action") != "control" {
		return ""
	}
	if word := strings.ToLower(dictationSetting("wake_word")); word != "" {
		return word
	}
	return "computer"
}

// ponytail: an utterance runs to max_duration_secs during long talk, such as
// a call; give the wake capture its own limit if that costs too much.
func (d *daemon) armWake() {
	word := ""
	if d.refreshDictationEnabled() && !d.away() {
		word = wakeWord()
	}
	d.voiceMu.Lock()
	defer d.voiceMu.Unlock()
	frame := d.currentDictation()
	if frame.Wake != word {
		frame = d.changeDictation(func(f *dictationFrame) { f.Wake = word })
	}
	if word == "" {
		if d.voiceWake.Swap(false) {
			_, _ = d.dictConn.send("cancel capture")
		}
		return
	}
	if d.voiceWake.Load() || d.voiceCapture.Load() || frame.Working ||
		(frame.State != "idle" && frame.State != "error") || d.ensureDictate() != nil {
		return
	}
	d.voiceWake.Store(true)
	replies, err := d.dictConn.send("start capture 30000 quiet")
	if err != nil || slices.ContainsFunc(replies, func(line string) bool { return strings.HasPrefix(line, "error ") }) {
		d.voiceWake.Store(false)
	}
}

// away: nobody calls the computer at a locked screen or with the displays
// asleep, so the wake listen closes the microphone until they are back.
func (d *daemon) away() bool {
	d.topicsMu.Lock()
	topic := d.topics["presence"]
	d.topicsMu.Unlock()
	if topic == nil {
		return false
	}
	topic.mu.Lock()
	defer topic.mu.Unlock()
	var frame presenceFrame
	return json.Unmarshal(topic.last, &frame) == nil && (frame.Locked || frame.DisplaysOff)
}

// Speech models write a spoken "Hey" as "A" or "Pay" about half the time,
// so those count too; a sentence that starts "A computer" then wakes it.
var wakeStart = regexp.MustCompile(`^(?i)\W*(?:(?:hey|hi|hay|a|pay|okay|ok)\W+)?([\p{L}']+)\W*`)

// wakeCommand finds the wake word at the start of what was heard and returns
// what followed it. Anywhere else the word is only part of a sentence.
func wakeCommand(text, word string) (string, bool) {
	m := wakeStart.FindStringSubmatchIndex(text)
	if m == nil || !strings.EqualFold(text[m[2]:m[3]], word) {
		return "", false
	}
	return strings.TrimSpace(text[m[1]:]), true
}

// notForUs: the first whole word after an optional greeting is not the wake
// word, so the rest of what is said is not read at all
func notForUs(text, word string) bool {
	fields := strings.Fields(text)
	first := 0
	if len(fields) > 0 && greeting.MatchString(fields[0]) {
		first = 1
	}
	if len(fields) < first+2 {
		return false
	}
	_, ok := wakeCommand(text, word)
	return !ok
}

var greeting = regexp.MustCompile(`^(?i)\W*(?:hey|hi|hay|a|pay|okay|ok)\W*$`)

// wakeHeard decides what a wake capture's words do. Speech that was not for
// Ryoku is dropped unread; the word alone opens a command capture.
func (d *daemon) wakeHeard(frame *dictationFrame, text string) (run string, listen bool) {
	d.voiceWake.Store(false)
	command, ok := wakeCommand(text, frame.Wake)
	switch {
	case !ok:
		return "", false
	case command == "":
		return "", true
	}
	d.playSound(soundVoiceStart)
	frame.Action, frame.Text, frame.Working = "control", command, true
	frame.Reply, frame.ReplyOK, frame.Error = "", false, ""
	return command, false
}

// listenForCommand follows the wake word said on its own, like a tap.
func (d *daemon) listenForCommand() {
	d.voiceMu.Lock()
	defer d.voiceMu.Unlock()
	d.voiceCapture.Store(true)
	if _, err := d.dictateCommand("start capture 8000"); err != nil {
		d.voiceCapture.Store(false)
		log.Printf("ryoku-shell: dictation wake: %v", err)
	}
}

// followUp listens once more after an answer, so the next command needs no
// shortcut. The engine closes the microphone if nobody speaks for 5 s.
func (d *daemon) followUp(turn int64) {
	d.voiceMu.Lock()
	defer d.voiceMu.Unlock()
	// a tap since the answer started its own capture
	if d.voiceTurn.Load() != turn {
		return
	}
	d.voiceFollowUp.Store(true)
	d.voiceCapture.Store(true)
	if _, err := d.dictateCommand("start capture 5000"); err != nil {
		d.voiceCapture.Store(false)
		d.voiceFollowUp.Store(false)
		log.Printf("ryoku-shell: dictation follow-up: %v", err)
	}
}

func (d *daemon) refreshDictationEnabled() bool {
	d.dictateMu.Lock()
	defer d.dictateMu.Unlock()
	d.dictFrame.Enabled = d.dictationEnabled()
	if d.dictFrame.Enabled && d.dictFrame.Notice == "off" {
		d.dictFrame.Notice, d.dictFrame.AttentionMs = "", 0
	}
	return d.dictFrame.Enabled
}

// openVoiceSetup shows Settings > Voice and agents, whose guide walks a press
// that found voice off or broken through the engine, a model and the
// microphone, as a Mac asks to turn dictation on. Tests swap it.
var openVoiceSetup = func(d *daemon) { d.hub([]string{"open", "voice-typing"}) }

// voice is the Super+` tap. The card opens on the daemon's own "recording"
// event, so a dictation started from the Hub shows the same surface as a tap.
func (d *daemon) voice() string {
	d.voiceMu.Lock()
	defer d.voiceMu.Unlock()
	if !d.refreshDictationEnabled() {
		// the card is driven by the topic, so a refused tap says so through the
		// topic rather than opening a surface the bar may not own
		d.changeDictation(func(frame *dictationFrame) {
			frame.Notice = "off"
			frame.AttentionMs = time.Now().UnixMilli()
		})
		go openVoiceSetup(d)
		return "ok"
	}
	err := d.ensureDictate()
	if err == nil {
		_, err = d.dictateStatus()
	}
	state := d.currentDictation().State
	if d.voiceWake.Load() {
		// the wake listen gives way: dictateCommand cancels it
		state = "idle"
	}
	// dictation.conf action=control makes the tap listen for a command
	// instead of typing; only a capture this tap started runs as one
	var command string
	switch {
	case state == "recording" && d.voiceCapture.Load():
		command = "stop capture"
	case state == "recording":
		command = "stop"
	case dictationSetting("action") == "control":
		command = "start capture"
		d.voiceCapture.Store(true)
	default:
		command = "start"
	}
	if err == nil {
		_, err = d.dictateCommand(command)
		var refused engineRefusal
		if command == "stop capture" && errors.As(err, &refused) {
			// what it records is not a capture of ours: stop it as typing
			d.voiceCapture.Store(false)
			_, err = d.dictateCommand("stop")
		}
	}
	if err != nil && command == "start capture" {
		d.voiceCapture.Store(false)
	}
	if err != nil {
		log.Printf("ryoku-shell: dictation %s: %v", command, err)
		d.changeDictation(func(frame *dictationFrame) {
			frame.State = "error"
			frame.Error = err.Error()
		})
		if strings.HasPrefix(command, "start") {
			go openVoiceSetup(d)
		}
		return "ok"
	}
	if strings.HasPrefix(command, "start") && d.currentDictation().State != "recording" {
		// The event connection had not caught the transition yet (it is a long
		// lived connection that can be mid-reconnect); pull the state so the
		// card appears with the first syllable rather than a second later.
		if _, err := d.dictateStatus(); err != nil {
			log.Printf("ryoku-shell: dictation status: %v", err)
		}
	}
	return "ok"
}
