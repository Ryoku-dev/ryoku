package main

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// The voice verb and the card are driven entirely by ryoku-dictate's socket, so
// these tests run a fake daemon and assert what the desktop would see: the
// frames on the `dictation` topic, and which command a tap sends.

// fakeDictateServer mirrors the real daemon's split: a command's reply goes to
// the connection that asked, every state event goes to all of them, and a new
// connection is greeted with the current state so a late watcher is never blind.
func fakeDictateServer(t *testing.T) (commands chan string, broadcast func(string)) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.MkdirAll(filepath.Join(dir, "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ryoku", "dictation.conf"), []byte("enabled=true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(dir, "ryoku-dictate.sock")

	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	var mu sync.Mutex
	var peers []net.Conn
	state := "idle"
	capturing := false
	commands = make(chan string, 16)
	broadcast = func(line string) {
		mu.Lock()
		defer mu.Unlock()
		for _, conn := range peers {
			_, _ = conn.Write([]byte(line + "\n"))
		}
	}

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			// like the engine: greet before the first broadcast can reach it
			mu.Lock()
			_, _ = conn.Write([]byte("state " + state + "\n"))
			peers = append(peers, conn)
			mu.Unlock()

			go func(conn net.Conn) {
				defer conn.Close()
				scanner := bufio.NewScanner(conn)
				for scanner.Scan() {
					line := scanner.Text()
					commands <- line
					switch line {
					case "status":
						mu.Lock()
						current := state
						mu.Unlock()
						_, _ = conn.Write([]byte("state " + current + "\nenabled true\nlimit 120\nend\n"))
					case "start", "start capture", "start capture 5000", "start capture 30000 quiet":
						mu.Lock()
						state, capturing = "recording", line != "start"
						mu.Unlock()
						broadcast("state recording")
						_, _ = conn.Write([]byte("ok\n"))
					case "cancel capture":
						mu.Lock()
						state = "idle"
						mu.Unlock()
						broadcast("state idle")
						_, _ = conn.Write([]byte("ok\n"))
					case "stop", "stop capture":
						mu.Lock()
						if state != "recording" || (line == "stop capture" && !capturing) {
							mu.Unlock()
							_, _ = conn.Write([]byte("error voice capture is not active\n"))
							continue
						}
						state = "idle"
						mu.Unlock()
						broadcast("state transcribing")
						broadcast("final And so my fellow Americans\n")
						broadcast("state idle")
						_, _ = conn.Write([]byte("ok\n"))
					default:
						_, _ = conn.Write([]byte("ok\n"))
					}
				}
			}(conn)
		}
	}()
	return commands, broadcast
}

func readFrame(t *testing.T, d *daemon) dictationFrame {
	t.Helper()
	d.topicsMu.Lock()
	topic := d.topics["dictation"]
	d.topicsMu.Unlock()
	topic.mu.Lock()
	defer topic.mu.Unlock()
	var frame dictationFrame
	if len(topic.last) > 0 {
		if err := json.Unmarshal(topic.last, &frame); err != nil {
			t.Fatalf("frame %q: %v", topic.last, err)
		}
	}
	return frame
}

// live text replaces the card's words while the person talks
func TestPartialTextShowsWhileRecording(t *testing.T) {
	d := &daemon{sup: map[string]bool{"shell": true}, activeMon: "DP-1", quit: make(chan struct{})}
	t.Cleanup(func() { close(d.quit) })
	d.dictTopic = d.registerTopic("dictation")
	d.dictFrame = dictationFrame{State: "idle", Enabled: true}
	client, server := net.Pipe()
	go d.streamDictation(client)
	go func() {
		for _, line := range []string{"state ready", "partial too early", "state recording", "partial And so\\nmy"} {
			_, _ = server.Write([]byte(line + "\n"))
			time.Sleep(5 * time.Millisecond)
		}
	}()
	deadline := time.Now().Add(2 * time.Second)
	frame := readFrame(t, d)
	for ; frame.Text != "And so\nmy" && time.Now().Before(deadline); frame = readFrame(t, d) {
		if frame.Text == "too early" {
			t.Fatal("live text arrived outside a recording")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if frame.State != "recording" || frame.Text != "And so\nmy" {
		t.Fatalf("frame = %+v, want the live words while recording", frame)
	}
}

func TestDictationFramesReachTheTopic(t *testing.T) {
	// sup already holds "shell" so the surface open never spawns Quickshell.
	d := &daemon{sup: map[string]bool{"shell": true}, activeMon: "DP-1", quit: make(chan struct{})}
	t.Cleanup(func() { close(d.quit) })
	d.dictTopic = d.registerTopic("dictation")
	d.dictFrame = dictationFrame{State: "idle", Enabled: true, Device: "auto", Mode: "paste",
		MaxDurationSecs: 120}

	client, server := net.Pipe()
	go d.streamDictation(client)
	go func() {
		for _, line := range []string{
			"state loading",
			"backend CPU",
			"state recording",
			"level 0.250000 0.600000",
			"state transcribing",
			"final And so my fellow\\nAmericans",
			"took 184",
			"state idle",
		} {
			_, _ = server.Write([]byte(line + "\n"))
			time.Sleep(5 * time.Millisecond)
		}
	}()

	deadline := time.Now().Add(2 * time.Second)
	var frame dictationFrame
	for time.Now().Before(deadline) {
		frame = readFrame(t, d)
		if frame.State == "idle" && frame.Text != "" && frame.TookMs == 184 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if frame.State != "idle" {
		t.Fatalf("state = %q, want idle after the stream finished", frame.State)
	}
	if frame.Text != "And so my fellow\nAmericans" {
		t.Fatalf("text = %q, want the escaped newline decoded", frame.Text)
	}
	if frame.TookMs != 184 {
		t.Fatalf("tookMs = %d, want 184", frame.TookMs)
	}
	if frame.Backend != "CPU" {
		t.Fatalf("backend = %q, want CPU", frame.Backend)
	}
	// The mode and device the page shows come from the earlier status frame and
	// are never cleared by an event that does not carry them.
	if frame.Mode != "paste" || frame.Device != "auto" {
		t.Fatalf("frame lost its settings: %+v", frame)
	}
	// the card measures the recording against this, so it must survive too
	if frame.MaxDurationSecs != 120 {
		t.Fatalf("MaxDurationSecs = %d, want 120", frame.MaxDurationSecs)
	}
	_ = server.Close()
}

func TestVoiceTapTogglesThroughTheDaemon(t *testing.T) {
	commands, _ := fakeDictateServer(t)

	d := &daemon{sup: map[string]bool{"shell": true}, activeMon: "DP-1", quit: make(chan struct{})}
	// Stop the watcher so no goroutine outlives the test.
	t.Cleanup(func() { close(d.quit) })
	d.startDictation()

	if got := d.dispatch("voice"); got != "ok" {
		t.Fatalf("dispatch(voice) = %q", got)
	}

	// The card opens on the daemon's own recording event, not on the tap.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if readFrame(t, d).State == "recording" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if state := readFrame(t, d).State; state != "recording" {
		t.Fatalf("topic state = %q, want recording", state)
	}
	if got := d.dispatch("voice"); got != "ok" {
		t.Fatalf("second dispatch(voice) = %q", got)
	}
	stopped := false
	for !stopped {
		select {
		case got := <-commands:
			if got == "stop" {
				stopped = true
			}
		case <-time.After(3 * time.Second):
			t.Fatal("a tap while recording never stopped the daemon")
		}
	}

	// Returning to idle on the topic is what unmaps the card.
	for time.Now().Before(deadline) {
		if readFrame(t, d).State == "idle" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the topic never returned to idle: %q", readFrame(t, d).State)
}

// A refused tap must say so on the topic: the card is the shell's own popup and
// reads the refusal there, so no bar surface is involved.
func TestVoiceFallsToTheOffNoteWithoutTheEngine(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir) // no socket: the daemon is not running
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("PATH", dir) // and ryoku-host cannot start it

	calls := make(chan string, 4)
	stubShellIpc(t, calls)
	setup := stubVoiceSetup(t)

	d := &daemon{sup: map[string]bool{"shell": true}, activeMon: "DP-1", quit: make(chan struct{})}
	t.Cleanup(func() { close(d.quit) })
	d.dictTopic = d.registerTopic("dictation")
	d.dictConn = &dictateConn{}
	d.dictFrame = dictationFrame{State: "idle", Enabled: false}

	if got := d.dispatch("voice"); got != "ok" {
		t.Fatalf("dispatch(voice) = %q, want ok", got)
	}
	frame := d.currentDictation()
	if frame.Notice != "off" || frame.AttentionMs == 0 {
		t.Fatalf("a refused tap did not mark the topic: %+v", frame)
	}
	select {
	case got := <-calls:
		t.Fatalf("a refused tap emitted shell IPC %q", got)
	case <-time.After(300 * time.Millisecond):
	}
	select {
	case <-setup:
	default:
		t.Fatal("a press with voice off did not open the voice guide")
	}
}

// stubVoiceSetup records each time a press would open the voice guide.
func stubVoiceSetup(t *testing.T) chan struct{} {
	opened := make(chan struct{}, 4)
	was := openVoiceSetup
	openVoiceSetup = func(*daemon) { opened <- struct{}{} }
	t.Cleanup(func() { openVoiceSetup = was })
	return opened
}

// The card measures the recording against the engine's own automatic stop, so
// the status pull must carry it into the topic: a card without it shows no
// blade at all.
func TestDictateStatusCarriesTheStopLimit(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.MkdirAll(filepath.Join(dir, "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ryoku", "dictation.conf"), []byte("enabled=true\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	replies := "state idle\nmodel /usr/share/ryoku/dictation/models/parakeet.gguf\n" +
		"backend CPU\ndevice auto\nenabled true\nmode paste\nlanguage auto\n" +
		"limit 90\ngpu none\nend\n"
	listener, err := net.Listen("unix", filepath.Join(dir, "ryoku-dictate.sock"))
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				scanner := bufio.NewScanner(conn)
				for scanner.Scan() {
					if scanner.Text() == "status" {
						_, _ = conn.Write([]byte(replies))
					}
				}
			}(conn)
		}
	}()

	d := &daemon{sup: map[string]bool{"shell": true}, quit: make(chan struct{})}
	t.Cleanup(func() { close(d.quit) })
	d.dictTopic = d.registerTopic("dictation")
	d.dictConn = &dictateConn{}

	if _, err := d.dictateStatus(); err != nil {
		t.Fatalf("dictateStatus: %v", err)
	}
	frame := readFrame(t, d)
	if !frame.Enabled {
		t.Fatal("status lost the saved opt-in behind a stale cached off flag")
	}
	if frame.MaxDurationSecs != 90 {
		t.Fatalf("MaxDurationSecs = %d, want 90", frame.MaxDurationSecs)
	}
	if frame.Model == "" || frame.Backend != "CPU" {
		t.Fatalf("status frame lost its engine fields: %+v", frame)
	}
}

func TestDictateSendRetriesOnceOnADeadConnection(t *testing.T) {
	commands := make(chan string, 8)
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	socket := filepath.Join(dir, "ryoku-dictate.sock")

	var mu sync.Mutex
	var peers []net.Conn
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			peers = append(peers, conn)
			mu.Unlock()
			go func(conn net.Conn) {
				scanner := bufio.NewScanner(conn)
				for scanner.Scan() {
					commands <- scanner.Text()
					_, _ = conn.Write([]byte("ok\n"))
				}
			}(conn)
		}
	}()

	c := &dictateConn{}
	if _, err := c.send("status"); err != nil {
		t.Fatalf("first send: %v", err)
	}
	// Kill the daemon's side of the connection, as a package update would.
	mu.Lock()
	for _, peer := range peers {
		_ = peer.Close()
	}
	peers = nil
	mu.Unlock()

	start := time.Now()
	if _, err := c.send("start"); err != nil {
		t.Fatalf("send after the daemon restarted: %v", err)
	}
	if spent := time.Since(start); spent > 2*time.Second {
		t.Errorf("the retry took %v; a dead connection must be replaced, not waited out", spent)
	}
	deadline := time.After(2 * time.Second)
	seen := []string{}
	for len(seen) < 2 {
		select {
		case got := <-commands:
			seen = append(seen, got)
		case <-deadline:
			t.Fatalf("commands after the restart: %v", seen)
		}
	}
	if seen[len(seen)-1] != "start" {
		t.Fatalf("last command = %q, want start (seen %v)", seen[len(seen)-1], seen)
	}
	c.close()
}

func TestUnescapeDictationText(t *testing.T) {
	cases := map[string]string{
		`plain`:                      "plain",
		`two\nlines`:                 "two\nlines",
		`tab\there`:                  `tab\there`,
		`back\\slash`:                `back\slash`,
		`And so my fellow\Americans`: `And so my fellow\Americans`,
		`\n`:                         "\n",
		"":                           "",
		`café \u2014 not escaped`:    "café \\u2014 not escaped",
	}
	for in, want := range cases {
		if got := unescapeDictation(in); got != want {
			t.Errorf("unescapeDictation(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDictationEnableChangesReachTheTopic(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.MkdirAll(filepath.Join(dir, "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}
	d := &daemon{quit: make(chan struct{})}
	d.dictTopic = d.registerTopic("dictation")
	d.dictFrame = dictationFrame{State: "idle"}
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	go d.streamDictation(client)
	for _, step := range []struct {
		line    string
		enabled bool
	}{{"enabled true\n", true}, {"enabled false\n", false}} {
		if err := os.WriteFile(filepath.Join(dir, "ryoku", "dictation.conf"), []byte("enabled="+strconv.FormatBool(step.enabled)+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := server.Write([]byte(step.line)); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(time.Second)
		for readFrame(t, d).Enabled != step.enabled && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		if readFrame(t, d).Enabled != step.enabled {
			t.Fatalf("topic did not reflect %q", step.line)
		}
	}
}

func TestDictationOptInDoesNotDependOnARunningEngine(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	if err := os.MkdirAll(filepath.Join(dir, "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}
	d := &daemon{}
	if d.dictationEnabled() {
		t.Fatal("missing configuration must be off")
	}
	for _, step := range []struct {
		body    string
		enabled bool
	}{{"mode=type\n", false}, {"enabled=true\n", true}, {"enabled=false\n", false}} {
		if err := os.WriteFile(filepath.Join(dir, "ryoku", "dictation.conf"), []byte(step.body), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := d.dictationEnabled(); got != step.enabled {
			t.Fatalf("configuration %q: enabled=%t, want %t", step.body, got, step.enabled)
		}
	}
}

func TestVoiceReportsServiceStartFailure(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("PATH", dir)
	if err := os.MkdirAll(filepath.Join(dir, "ryoku"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ryoku", "dictation.conf"), []byte("enabled=true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	setup := stubVoiceSetup(t)
	failure := "engine executable unavailable"
	if err := os.WriteFile(filepath.Join(dir, "ryoku-host"), []byte("#!/bin/sh\nprintf '%s\\n' '"+failure+"' >&2\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	d := &daemon{quit: make(chan struct{})}
	d.startDictation()
	defer close(d.quit)
	d.voice()
	frame := d.currentDictation()
	if frame.State != "error" || !strings.Contains(frame.Error, failure) {
		t.Fatalf("the voice card lost the startup failure: %+v", frame)
	}
	select {
	case <-setup:
	case <-time.After(time.Second):
		t.Fatal("an engine that cannot start did not open the voice guide")
	}
}

func TestDictationDoesNotTreatAStaleSocketAsReady(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("PATH", dir)
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: dictateSocket(), Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	listener.SetUnlinkOnClose(false)
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ryoku-host"), []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := (&daemon{}).ensureDictate(); err == nil {
		t.Fatal("an abandoned socket suppressed service startup")
	}
}

// With action=control the tap listens without typing, and what was heard runs
// as a voice command whose answer reaches the card.
// The engine refuses with "error ..." instead of "ok". Waiting for an "ok"
// that never comes turned each tap into 4 s and an "i/o timeout" card.
func TestDictateSendReturnsTheEnginesRefusal(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	listener, err := net.Listen("unix", filepath.Join(dir, "ryoku-dictate.sock"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				scanner := bufio.NewScanner(conn)
				for scanner.Scan() {
					_, _ = conn.Write([]byte("level 0.1 0.2\nerror voice capture is not active\n"))
				}
			}(conn)
		}
	}()
	c := &dictateConn{}
	defer c.close()
	start := time.Now()
	_, err = c.send("stop capture")
	if err == nil || err.Error() != "voice capture is not active" {
		t.Fatalf("send = %v, want the engine's refusal", err)
	}
	if spent := time.Since(start); spent > time.Second {
		t.Fatalf("the refusal took %v to arrive", spent)
	}
}

// The engine turns "stop capture" down when what it records is not a capture
// (plain dictation the shell took for one). The tap still stops it, as typing.
func TestStopTapStopsWhatTheEngineRecords(t *testing.T) {
	commands, _ := fakeDictateServer(t)
	conf := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "ryoku", "dictation.conf")
	if err := os.WriteFile(conf, []byte("enabled=true\naction=control\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stubVoiceSetup(t)
	ran := make(chan string, 1)
	original := voiceCommand
	t.Cleanup(func() { voiceCommand = original })
	voiceCommand = func(_ context.Context, text string) ([]byte, error) {
		ran <- text
		return []byte(`{"reply":"x","ok":true}`), nil
	}
	d := &daemon{sup: map[string]bool{"shell": true}, activeMon: "DP-1", quit: make(chan struct{})}
	t.Cleanup(func() { close(d.quit) })
	d.startDictation()
	<-commands
	if _, err := d.dictateCommand("start"); err != nil {
		t.Fatal(err)
	}
	d.voiceCapture.Store(true)
	start := time.Now()
	d.voice()
	if spent := time.Since(start); spent > time.Second {
		t.Fatalf("the tap took %v", spent)
	}
	sent := []string{}
	for len(commands) > 0 {
		sent = append(sent, <-commands)
	}
	if !slices.Contains(sent, "stop") {
		t.Fatalf("commands after the refusal = %v, want a plain stop", sent)
	}
	if frame := readFrame(t, d); frame.Error != "" {
		t.Fatalf("the tap failed: %+v", frame)
	}
	select {
	case text := <-ran:
		t.Fatalf("typed words ran as a command: %q", text)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestVoiceControlRunsWhatWasHeard(t *testing.T) {
	commands, _ := fakeDictateServer(t)
	conf := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "ryoku", "dictation.conf")
	if err := os.WriteFile(conf, []byte("enabled=true\naction=control\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	heard := make(chan string, 1)
	original := voiceCommand
	t.Cleanup(func() { voiceCommand = original })
	voiceCommand = func(_ context.Context, text string) ([]byte, error) {
		heard <- text
		return []byte(`{"heard":"x","reply":"Volume 60%","ok":true}`), nil
	}

	d := &daemon{sup: map[string]bool{"shell": true}, activeMon: "DP-1", quit: make(chan struct{})}
	t.Cleanup(func() { close(d.quit) })
	d.startDictation()
	// the watcher dials, then pulls status: once that pull arrives, every
	// later broadcast reaches it
	select {
	case <-commands:
	case <-time.After(3 * time.Second):
		t.Fatal("the watcher never connected")
	}
	if got := d.dispatch("voice"); got != "ok" {
		t.Fatalf("dispatch(voice) = %q", got)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && readFrame(t, d).State != "recording" {
		time.Sleep(10 * time.Millisecond)
	}
	if frame := readFrame(t, d); frame.State != "recording" || frame.Action != "control" {
		t.Fatalf("listening frame = %+v", frame)
	}
	d.dispatch("voice")
	for sent := ""; sent != "stop capture"; {
		select {
		case sent = <-commands:
			if sent == "start" || sent == "stop" {
				t.Fatalf("voice control sent dictation command %q", sent)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("the second tap never stopped the capture")
		}
	}
	select {
	case text := <-heard:
		if text != "And so my fellow Americans" {
			t.Fatalf("ran %q", text)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("what was heard never ran")
	}
	for time.Now().Before(deadline) {
		if frame := readFrame(t, d); frame.Reply == "Volume 60%" && frame.ReplyOK && !frame.Working {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the reply never reached the card: %+v", readFrame(t, d))
}

func TestPreviousIdleKeepsPendingFollowUp(t *testing.T) {
	d := &daemon{quit: make(chan struct{})}
	defer close(d.quit)
	// A fast answer starts the next capture before the stream drains
	// the previous command's final idle event.
	frame := dictationFrame{State: "transcribing", Reply: "Volume 60%"}
	d.voiceFollowUp.Store(true)
	d.voiceCapture.Store(true)
	d.enterState(&frame, "idle", true)
	d.enterState(&frame, "recording", true)
	if !d.voiceCapture.Load() || frame.Action != "control" || frame.Reply != "Volume 60%" {
		t.Fatalf("previous idle lost the follow-up: %+v", frame)
	}
	d.enterState(&frame, "idle", true)
	if d.voiceCapture.Load() {
		t.Fatal("an empty follow-up kept listening")
	}
}

// follow_up=true listens once more after an answer, without the shortcut,
// and the card keeps the answer up while it listens
func TestFollowUpListensAfterTheAnswer(t *testing.T) {
	commands, _ := fakeDictateServer(t)
	conf := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "ryoku", "dictation.conf")
	if err := os.WriteFile(conf, []byte("enabled=true\naction=control\nfollow_up=true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	original := voiceCommand
	t.Cleanup(func() { voiceCommand = original })
	voiceCommand = func(context.Context, string) ([]byte, error) {
		return []byte(`{"reply":"Volume 60%","ok":true}`), nil
	}
	d := &daemon{sup: map[string]bool{"shell": true}, activeMon: "DP-1", quit: make(chan struct{})}
	t.Cleanup(func() { close(d.quit) })
	d.startDictation()
	<-commands
	d.dispatch("voice")
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && readFrame(t, d).State != "recording" {
		time.Sleep(10 * time.Millisecond)
	}
	d.dispatch("voice")
	for sent := ""; sent != "start capture 5000"; {
		select {
		case sent = <-commands:
		case <-time.After(3 * time.Second):
			t.Fatal("no follow-up listen after the answer")
		}
	}
	for time.Now().Before(deadline) {
		frame := readFrame(t, d)
		if frame.State == "recording" && frame.Action == "control" && frame.Reply == "Volume 60%" && d.voiceCapture.Load() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the follow-up did not listen for a command: %+v", readFrame(t, d))
}

// A command that failed (often noise taken for words) or "that's all" ends the
// conversation: listening on after it is how noise kept the microphone open.
func TestFollowUpStopsAfterAFailureOrAGoodbye(t *testing.T) {
	for _, answer := range []string{`{"reply":"I didn't catch that.","ok":false}`, `{"reply":"Okay","ok":true,"done":true}`} {
		commands, _ := fakeDictateServer(t)
		conf := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "ryoku", "dictation.conf")
		if err := os.WriteFile(conf, []byte("enabled=true\naction=control\nfollow_up=true\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		original := voiceCommand
		voiceCommand = func(context.Context, string) ([]byte, error) { return []byte(answer), nil }
		d := &daemon{sup: map[string]bool{"shell": true}, activeMon: "DP-1", quit: make(chan struct{})}
		d.startDictation()
		<-commands
		d.dispatch("voice")
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) && readFrame(t, d).State != "recording" {
			time.Sleep(10 * time.Millisecond)
		}
		d.dispatch("voice")
		for time.Now().Before(deadline) && readFrame(t, d).Reply == "" {
			time.Sleep(10 * time.Millisecond)
		}
		time.Sleep(100 * time.Millisecond)
		for len(commands) > 0 {
			if sent := <-commands; sent == "start capture 5000" {
				t.Errorf("listened again after %s", answer)
			}
		}
		close(d.quit)
		voiceCommand = original
	}
}

// The engine greets a new event connection with its state, but the watcher has
// pulled a fresher status by the time it reads the greeting. A tap that started
// a capture in between must keep voice control.
func TestStaleGreetingKeepsVoiceControl(t *testing.T) {
	d := &daemon{quit: make(chan struct{})}
	d.dictTopic = d.registerTopic("dictation")
	d.voiceCapture.Store(true)
	frame := dictationFrame{State: "idle"}
	d.enterState(&frame, "recording", true)
	d.publishDictation(frame)

	engine, conn := net.Pipe()
	go func() {
		_, _ = engine.Write([]byte("state idle\nstate recording\n"))
		_ = engine.Close()
	}()
	d.streamDictation(conn)
	if got := readFrame(t, d); got.State != "recording" || got.Action != "control" || !d.voiceCapture.Load() {
		t.Fatalf("the stale greeting ended voice control: %+v capture=%v", got, d.voiceCapture.Load())
	}
}

// the tests never ask the real desktop where its caret is
func init() { lookupCaret = func(context.Context) *dictationCaret { return nil } }

// voice typing puts the card under the field the words will land in; a
// voice command has no caret, and a late answer never moves a newer capture
func TestVoiceTypingCardFollowsTheCaret(t *testing.T) {
	asked := make(chan chan *dictationCaret, 4)
	orig := lookupCaret
	t.Cleanup(func() { lookupCaret = orig })
	lookupCaret = func(context.Context) *dictationCaret {
		answer := make(chan *dictationCaret)
		asked <- answer
		return <-answer
	}
	d := &daemon{quit: make(chan struct{})}
	t.Cleanup(func() { close(d.quit) })
	d.dictTopic = d.registerTopic("dictation")
	d.dictFrame = dictationFrame{State: "idle", Enabled: true}
	field := &dictationCaret{Output: "DP-1", X: 400, Y: 300, H: 30}
	waitCaret := func(want *dictationCaret) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			got := readFrame(t, d).Caret
			if (got == nil) == (want == nil) && (got == nil || *got == *want) {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("caret %+v, want %+v", readFrame(t, d).Caret, want)
	}

	d.changeDictation(func(f *dictationFrame) { d.enterState(f, "recording", true) })
	(<-asked) <- field
	waitCaret(field)

	// a new capture clears it; the first capture's late answer is dropped
	d.changeDictation(func(f *dictationFrame) { d.enterState(f, "idle", true) })
	d.changeDictation(func(f *dictationFrame) { d.enterState(f, "recording", true) })
	stale := <-asked
	d.changeDictation(func(f *dictationFrame) { d.enterState(f, "idle", true) })
	d.changeDictation(func(f *dictationFrame) { d.enterState(f, "recording", true) })
	fresh := <-asked
	stale <- &dictationCaret{Output: "DP-1", X: 1, Y: 1, H: 1}
	waitCaret(nil)
	fresh <- field
	waitCaret(field)

	// voice control asks for no caret
	d.changeDictation(func(f *dictationFrame) { d.enterState(f, "idle", true) })
	d.voiceCapture.Store(true)
	d.changeDictation(func(f *dictationFrame) { d.enterState(f, "recording", true) })
	select {
	case <-asked:
		t.Fatal("voice control asked where the caret is")
	case <-time.After(100 * time.Millisecond):
	}
	if c := readFrame(t, d).Caret; c != nil {
		t.Fatalf("voice control kept a caret: %+v", c)
	}
}

func TestWakeCommandNeedsTheWordFirst(t *testing.T) {
	for _, c := range []struct {
		heard, command string
		ok             bool
	}{
		{"Hey computer, open Firefox.", "open Firefox.", true},
		{"Computer volume 40", "volume 40", true},
		{"OK, computer.", "", true},
		{"hey Computer", "", true},
		{"my computer is slow", "", false},
		{"the computer would be nice", "", false},
		{"A computer Open Firefox.", "Open Firefox.", true},
		{"Pay Computer Next Song.", "Next Song.", true},
		{"computers are fun", "", false},
		{"", "", false},
	} {
		command, ok := wakeCommand(c.heard, "computer")
		if command != c.command || ok != c.ok {
			t.Errorf("wakeCommand(%q) = %q, %v; want %q, %v", c.heard, command, ok, c.command, c.ok)
		}
	}
}

// wake=true keeps a quiet capture open: what was said without the word
// shows nothing, and "Hey computer" runs the rest as a command
// Nobody calls the computer at a locked screen or with the displays asleep,
// so the wake listen closes the microphone until they come back.
func TestWakeListenPausesWhileAway(t *testing.T) {
	commands, _ := fakeDictateServer(t)
	conf := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "ryoku", "dictation.conf")
	if err := os.WriteFile(conf, []byte("enabled=true\naction=control\nwake=true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := &daemon{sup: map[string]bool{"shell": true}, activeMon: "DP-1", quit: make(chan struct{})}
	t.Cleanup(func() { close(d.quit) })
	presence := d.registerTopic("presence")
	presence.publish([]byte(`{"locked":true,"displaysOff":false}`))
	d.startDictation()
	<-commands
	d.armWake()
	if frame := readFrame(t, d); frame.Wake != "" || d.voiceWake.Load() {
		t.Fatalf("listening at a locked screen: %+v", frame)
	}
	presence.publish([]byte(`{"locked":false,"displaysOff":false}`))
	d.armWake()
	if !d.voiceWake.Load() {
		t.Fatal("the wake listen did not come back after unlocking")
	}
	for len(commands) > 0 {
		<-commands
	}
}

// Talk that is not for the computer is dropped from its first words, so a
// long conversation in the room is never read in full.
func TestWakeListenGivesUpOnOtherTalk(t *testing.T) {
	for text, word := range map[string]bool{"Hey": false, "Hey, comp": false, "Hey computer, open": false,
		"Computer open files": false, "Pass me the": true, "Hey, can you": true} {
		if got := notForUs(text, "computer"); got != word {
			t.Errorf("notForUs(%q) = %v, want %v", text, got, word)
		}
	}
	commands, broadcast := fakeDictateServer(t)
	conf := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "ryoku", "dictation.conf")
	if err := os.WriteFile(conf, []byte("enabled=true\naction=control\nwake=true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := &daemon{sup: map[string]bool{"shell": true}, activeMon: "DP-1", quit: make(chan struct{})}
	t.Cleanup(func() { close(d.quit) })
	d.startDictation()
	<-commands
	d.armWake()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && readFrame(t, d).Action != "wake" {
		time.Sleep(5 * time.Millisecond)
	}
	broadcast("partial Pass me the salt")
	for sent := ""; sent != "cancel capture"; {
		select {
		case sent = <-commands:
		case <-time.After(3 * time.Second):
			t.Fatal("talk that was not for the computer kept the wake listen open")
		}
	}
}

func TestWakeWordRunsACommandWithoutTheShortcut(t *testing.T) {
	commands, broadcast := fakeDictateServer(t)
	conf := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "ryoku", "dictation.conf")
	if err := os.WriteFile(conf, []byte("enabled=true\naction=control\nwake=true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	every := wakeEvery
	t.Cleanup(func() { wakeEvery = every })
	wakeEvery = 20 * time.Millisecond
	heard := make(chan string, 4)
	original := voiceCommand
	t.Cleanup(func() { voiceCommand = original })
	voiceCommand = func(_ context.Context, text string) ([]byte, error) {
		heard <- text
		return []byte(`{"reply":"Volume 40%","ok":true}`), nil
	}
	d := &daemon{sup: map[string]bool{"shell": true}, activeMon: "DP-1", quit: make(chan struct{})}
	t.Cleanup(func() { close(d.quit) })
	d.startDictation()
	// the fake reports a command before it broadcasts the state, so wait for
	// the daemon to see the capture start, as a real engine's stream orders it
	armed := func(when string) {
		t.Helper()
		deadline := time.After(3 * time.Second)
		for sent := ""; sent != "start capture 30000 quiet"; {
			select {
			case sent = <-commands:
			case <-deadline:
				t.Fatalf("the wake listen never opened %s: %+v", when, readFrame(t, d))
			}
		}
		for frame := readFrame(t, d); frame.State != "recording" || frame.Action != "wake"; frame = readFrame(t, d) {
			select {
			case <-deadline:
				t.Fatalf("the wake listen is not quiet %s: %+v", when, frame)
			case <-time.After(5 * time.Millisecond):
			}
		}
	}
	armed("at first")
	if frame := readFrame(t, d); frame.Wake != "computer" {
		t.Fatalf("waiting frame = %+v", frame)
	}

	// the wake listen asks for no live text, and any that comes stays off the card
	broadcast("partial what a nice")
	broadcast("state transcribing")
	broadcast("final what a nice day")
	broadcast("state idle")
	armed("after other speech")
	if frame := readFrame(t, d); frame.Text != "" || frame.Working {
		t.Fatalf("speech without the word reached the card: %+v", frame)
	}

	broadcast("state transcribing")
	broadcast("final Hey computer, volume 40.")
	broadcast("state idle")
	select {
	case text := <-heard:
		if text != "volume 40." {
			t.Fatalf("ran %q", text)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the command after the word never ran")
	}
	armed("after the answer")
	if frame := readFrame(t, d); frame.Reply != "Volume 40%" {
		t.Fatalf("the reply never reached the card: %+v", frame)
	}
}

// the shortcut takes the microphone from the wake listen and listens for a
// command with the card and its tones, as it does without the wake word
func TestTapDuringTheWakeListenStartsACommand(t *testing.T) {
	commands, _ := fakeDictateServer(t)
	conf := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "ryoku", "dictation.conf")
	if err := os.WriteFile(conf, []byte("enabled=true\naction=control\nwake=true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	every := wakeEvery
	t.Cleanup(func() { wakeEvery = every })
	wakeEvery = 20 * time.Millisecond
	d := &daemon{sup: map[string]bool{"shell": true}, activeMon: "DP-1", quit: make(chan struct{})}
	t.Cleanup(func() { close(d.quit) })
	d.startDictation()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && readFrame(t, d).Action != "wake" {
		time.Sleep(10 * time.Millisecond)
	}
	d.dispatch("voice")
	var sent []string
	for len(sent) == 0 || sent[len(sent)-1] != "start capture" {
		select {
		case line := <-commands:
			if line != "status" {
				sent = append(sent, line)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("the tap never listened for a command: %q", sent)
		}
	}
	if !slices.Contains(sent, "cancel capture") {
		t.Fatalf("the tap did not end the wake listen first: %q", sent)
	}
	for time.Now().Before(deadline) {
		if frame := readFrame(t, d); frame.State == "recording" && frame.Action == "control" && d.voiceCapture.Load() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the tap's capture is not a command: %+v", readFrame(t, d))
}
