package speak

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ryoku/oni/wire"
)

// fakeEngine records which sentences it was asked for and fails on one.
type fakeEngine struct {
	mu     sync.Mutex
	asked  []string
	failOn string
}

func (f *fakeEngine) Synthesize(ctx context.Context, j Job) (PCM, error) {
	f.mu.Lock()
	f.asked = append(f.asked, j.Text)
	f.mu.Unlock()
	if j.Text == f.failOn {
		return PCM{}, errors.New("the voice broke")
	}
	return PCM{Rate: 22050, Data: []byte(j.Text)}, nil
}

func (f *fakeEngine) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.asked)
}

// heldPlayer plays each write until the test releases it, or ctx ends.
// The fake sounds are short, so a sentence is one write.
type heldPlayer struct {
	playing chan string
	release chan struct{}
}

func newHeldPlayer() *heldPlayer {
	return &heldPlayer{playing: make(chan string, 16), release: make(chan struct{}, 16)}
}

func (p *heldPlayer) Ready() bool { return true }

func (p *heldPlayer) Open(ctx context.Context, rate int) (Sink, error) {
	return heldSink{p: p, ctx: ctx}, nil
}

type heldSink struct {
	p   *heldPlayer
	ctx context.Context
}

func (s heldSink) Write(pcm []byte) error {
	s.p.playing <- string(pcm)
	select {
	case <-s.p.release:
		return nil
	case <-s.ctx.Done():
		return s.ctx.Err()
	}
}

func (s heldSink) Close() error { return nil }

// recorder keeps every event and the hold count.
type recorder struct {
	mu     sync.Mutex
	events []wire.HelperSpeakEvent
	held   atomic.Int64
}

func (r *recorder) notify(ev wire.HelperSpeakEvent) {
	r.mu.Lock()
	r.events = append(r.events, ev)
	r.mu.Unlock()
}

func (r *recorder) all() []wire.HelperSpeakEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]wire.HelperSpeakEvent(nil), r.events...)
}

// voiceDir makes a folder with one Piper voice named name.
func voiceDir(t *testing.T, name, lang string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name+".onnx"), []byte("model"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := `{"dataset":"test voice","audio":{"sample_rate":22050,"quality":"medium"},"language":{"code":"` + lang + `"}}`
	if err := os.WriteFile(filepath.Join(dir, name+".onnx.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func lookAll(name string) (string, error) { return "/usr/bin/" + name, nil }

func newTestSpeaker(t *testing.T, engine Engine, player Player, rec *recorder, set wire.HelperTTSSettings) *Speaker {
	t.Helper()
	dir := voiceDir(t, DefaultPiperVoice, "en_US")
	s := New(Options{
		Settings:  func() wire.HelperTTSSettings { return set },
		Notify:    rec.notify,
		Hold:      func(d int) { rec.held.Add(int64(d)) },
		Engines:   map[string]Engine{wire.HelperEnginePiper: engine},
		Player:    player,
		Lookup:    lookAll,
		VoiceDirs: func() []string { return []string{dir} },
	})
	t.Cleanup(s.Close)
	return s
}

func waitFor[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(5 * time.Second):
		t.Fatal("timed out")
	}
	var zero T
	return zero
}

func TestSpeakMakesTheNextSentenceWhileOnePlays(t *testing.T) {
	engine, player, rec := &fakeEngine{}, newHeldPlayer(), &recorder{}
	s := newTestSpeaker(t, engine, player, rec, Defaults())
	run, done, err := s.Speak(wire.HelperSpeakArgs{Text: "One. Two. Three."}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := waitFor(t, player.playing); got != "One." {
		t.Fatalf("first played %q", got)
	}
	// while One. plays, Two. is made and Three. is not
	deadline := time.Now().Add(2 * time.Second)
	for engine.count() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	if n := engine.count(); n != 2 {
		t.Fatalf("while the first sentence played the engine was asked for %d sentences, want 2", n)
	}
	player.release <- struct{}{}
	if got := waitFor(t, player.playing); got != "Two." {
		t.Fatalf("second played %q", got)
	}
	player.release <- struct{}{}
	waitFor(t, player.playing)
	player.release <- struct{}{}
	waitFor(t, done)

	evs := rec.all()
	kinds := []string{}
	for _, ev := range evs {
		if ev.Run != run {
			t.Errorf("event %+v names run %q, want %q", ev, ev.Run, run)
		}
		kinds = append(kinds, ev.Kind)
	}
	want := []string{"start", "sentence", "sentence", "sentence", "done"}
	if len(kinds) != len(want) {
		t.Fatalf("events %v, want %v", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("events %v, want %v", kinds, want)
		}
	}
	if evs[0].Voice != "piper:"+DefaultPiperVoice {
		t.Errorf("start names voice %q", evs[0].Voice)
	}
	if evs[2].Index != 1 || evs[2].Start != 5 || evs[2].End != 9 {
		t.Errorf("second sentence event %+v, want index 1 span 5..9", evs[2])
	}
	if evs[4].Stopped {
		t.Error("a reading that played to the end says it was stopped")
	}
	if n := rec.held.Load(); n != 0 {
		t.Errorf("the reading still holds onid: %d", n)
	}
}

func TestStopCutsTheReadingShort(t *testing.T) {
	engine, player, rec := &fakeEngine{}, newHeldPlayer(), &recorder{}
	s := newTestSpeaker(t, engine, player, rec, Defaults())
	run, done, err := s.Speak(wire.HelperSpeakArgs{Text: "One. Two."}, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, player.playing)
	if rec.held.Load() != 1 {
		t.Error("a reading does not hold onid while it plays")
	}
	s.Stop("not-" + run) // another run's stop leaves it alone
	select {
	case <-done:
		t.Fatal("a stop for another run ended this one")
	default:
	}
	s.Stop(run)
	waitFor(t, done)
	evs := rec.all()
	last := evs[len(evs)-1]
	if last.Kind != wire.HelperSpeakDone || !last.Stopped {
		t.Fatalf("last event %+v, want done and stopped", last)
	}
	if rec.held.Load() != 0 {
		t.Error("a stopped reading still holds onid")
	}
}

func TestANewReadingStopsTheOneBefore(t *testing.T) {
	engine, player, rec := &fakeEngine{}, newHeldPlayer(), &recorder{}
	s := newTestSpeaker(t, engine, player, rec, Defaults())
	first, firstDone, err := s.Speak(wire.HelperSpeakArgs{Text: "Old text."}, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, player.playing)
	second, _, err := s.Speak(wire.HelperSpeakArgs{Text: "New text."}, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, firstDone)
	if got := waitFor(t, player.playing); got != "New text." {
		t.Fatalf("after the new reading started, %q played", got)
	}
	var firstEnd *wire.HelperSpeakEvent
	for _, ev := range rec.all() {
		if ev.Run == first && ev.Kind == wire.HelperSpeakDone {
			firstEnd = &ev
		}
		if ev.Run == second && firstEnd == nil {
			t.Fatal("the new reading sent an event before the old one ended")
		}
	}
	if firstEnd == nil || !firstEnd.Stopped {
		t.Fatalf("the old reading ended with %+v, want done and stopped", firstEnd)
	}
}

func TestAnEngineFailureEndsTheReadingWithItsReason(t *testing.T) {
	engine, player, rec := &fakeEngine{failOn: "Two."}, newHeldPlayer(), &recorder{}
	s := newTestSpeaker(t, engine, player, rec, Defaults())
	var watched []wire.HelperSpeakEvent
	_, done, err := s.Speak(wire.HelperSpeakArgs{Text: "One. Two. Three."}, func(ev wire.HelperSpeakEvent) { watched = append(watched, ev) })
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, player.playing)
	player.release <- struct{}{}
	waitFor(t, done)
	last := watched[len(watched)-1]
	if last.Kind != wire.HelperSpeakError || last.Error != "the voice broke" {
		t.Fatalf("last watched event %+v, want the engine's error", last)
	}
	if n := engine.count(); n != 2 {
		t.Errorf("the engine was asked for %d sentences after the second failed, want 2", n)
	}
	if len(watched) != len(rec.all()) {
		t.Errorf("watch saw %d events, subscribers %d", len(watched), len(rec.all()))
	}
}

func TestSpeakRefusesWhatItCannotRead(t *testing.T) {
	engine, player, rec := &fakeEngine{}, newHeldPlayer(), &recorder{}
	s := newTestSpeaker(t, engine, player, rec, Defaults())
	for _, a := range []wire.HelperSpeakArgs{
		{Text: " ... "},
		{Text: "Hi.", Speed: 3},
		{Text: "Hi.", Voice: "piper:nobody"},
		{Text: "Hi.", Voice: "local:/not/added.onnx"},
		{Text: "Hi.", Voice: "elevenlabs:abc"}, // no key named
		{Text: "Hi.", Voice: "openai:alloy"},   // OpenAI itself needs a key
	} {
		if _, _, err := s.Speak(a, nil); wire.CodeOf(err) == "" {
			t.Errorf("Speak(%+v) = %v, want a coded refusal", a, err)
		}
	}
	if len(rec.all()) != 0 || rec.held.Load() != 0 {
		t.Error("a refused reading sent events or held onid")
	}
}

func TestVoicesListsInstalledAndAddedVoices(t *testing.T) {
	rec := &recorder{}
	set := Defaults()
	local := voiceDir(t, "my-voice", "de_DE")
	set.LocalVoices = []string{filepath.Join(local, "my-voice.onnx"), "/gone/voice.onnx"}
	s := newTestSpeaker(t, &fakeEngine{}, newHeldPlayer(), rec, set)
	res := s.Voices(context.Background())
	byID := map[string]wire.HelperVoice{}
	for _, v := range res.Voices {
		byID[v.ID] = v
	}
	def := byID["piper:"+DefaultPiperVoice]
	if !def.Installed || !def.Default || def.Language != "en_US" || def.Sample == "" {
		t.Errorf("default voice %+v", def)
	}
	mine := byID["local:"+set.LocalVoices[0]]
	if !mine.Installed || !mine.Local || mine.Sample != samples["de"] {
		t.Errorf("added voice %+v", mine)
	}
	gone := byID["local:/gone/voice.onnx"]
	if gone.Installed || gone.Why == "" {
		t.Errorf("a missing added voice %+v reads as usable", gone)
	}
	alloy := byID["openai:alloy"]
	if alloy.Installed || alloy.Why == "" {
		t.Errorf("an OpenAI voice with no key %+v reads as usable", alloy)
	}
	if !res.Piper || !res.Player {
		t.Errorf("programs reported missing: %+v", res)
	}
}

func TestSpeakReadsWithAnAddedVoice(t *testing.T) {
	engine, player, rec := &fakeEngine{}, newHeldPlayer(), &recorder{}
	set := Defaults()
	local := filepath.Join(voiceDir(t, "my-voice", "de_DE"), "my-voice.onnx")
	set.LocalVoices = []string{local}
	set.Voice = "local:" + local
	s := newTestSpeaker(t, engine, player, rec, set)
	_, done, err := s.Speak(wire.HelperSpeakArgs{Text: "Hallo."}, nil)
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, player.playing)
	player.release <- struct{}{}
	waitFor(t, done)
	if ev := rec.all()[0]; ev.Voice != "local:"+local {
		t.Errorf("read with %q, want the voice the settings name", ev.Voice)
	}
}
