package speak

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"ryoku/oni/wire"
)

// Options configure a Speaker. Every nil field has the real default.
type Options struct {
	// Settings are oni.helper.tts as they stand now.
	Settings func() wire.HelperTTSSettings
	// Kura reaches the cloud keys.
	Kura Kura
	// Notify sends one event of a reading to subscribers.
	Notify func(wire.HelperSpeakEvent)
	// Hold counts a reading as work that keeps onid running: +1 when it
	// starts and -1 when it ends.
	Hold func(delta int)
	// Engines replace the engines by name (piper, elevenlabs, openai).
	Engines map[string]Engine
	// Player replaces the program player.
	Player Player
	// Piper finds the Piper program; nil is exec.LookPath.
	Lookup func(string) (string, error)
	// VoiceDirs replace the folders searched for Piper voices.
	VoiceDirs func() []string
}

// Speaker reads one text at a time.
type Speaker struct {
	o       Options
	piper   Piper
	engines map[string]Engine
	player  Player
	eleven  ElevenLabs

	mu     sync.Mutex
	cur    *reading
	closed bool
	// cloudVoices keeps the ElevenLabs voice list a while, by URL and key.
	cloudVoices   []Voice
	cloudVoicesOf string
	cloudVoicesAt time.Time
}

type reading struct {
	run     string
	cancel  context.CancelFunc
	done    chan struct{}
	stopped atomic.Bool
}

// cloudVoicesFresh is how long a fetched voice list stands.
const cloudVoicesFresh = 10 * time.Minute

// New makes a Speaker; nothing runs until Speak.
func New(o Options) *Speaker {
	if o.Settings == nil {
		o.Settings = Defaults
	}
	if o.Notify == nil {
		o.Notify = func(wire.HelperSpeakEvent) {}
	}
	if o.Hold == nil {
		o.Hold = func(int) {}
	}
	if o.VoiceDirs == nil {
		o.VoiceDirs = dataDirs
	}
	c := cloud{kura: o.Kura, plain: plainClient()}
	s := &Speaker{o: o, piper: Piper{Lookup: o.Lookup}, eleven: ElevenLabs{c: c}}
	s.engines = map[string]Engine{
		wire.HelperEnginePiper:      s.piper,
		wire.HelperEngineElevenLabs: s.eleven,
		wire.HelperEngineOpenAI:     OpenAI{c: c},
	}
	for name, e := range o.Engines {
		s.engines[name] = e
	}
	s.player = o.Player
	if s.player == nil {
		s.player = Exec{Lookup: o.Lookup}
	}
	return s
}

// Voices lists every voice, with the settings in effect and the state of
// the programs and the cloud keys. ElevenLabs is asked for its voices only
// when Kura holds its key bound to its host.
func (s *Speaker) Voices(ctx context.Context) wire.HelperVoicesResult {
	set := s.o.Settings()
	res := wire.HelperVoicesResult{Settings: set, Piper: s.engineReady(wire.HelperEnginePiper), Player: s.player.Ready()}
	piper := piperVoices(s.o.VoiceDirs())
	def := defaultVoice(piper)
	for _, v := range piper {
		res.Voices = append(res.Voices, s.withState(v, def))
	}
	for _, p := range set.LocalVoices {
		res.Voices = append(res.Voices, s.withState(localVoice(p), def))
	}

	res.ElevenLabsKey = s.keyState(set.ElevenLabs.Key, set.ElevenLabs.URL+"/v1/voices")
	if res.ElevenLabsKey == KeyStored {
		voices, err := s.elevenVoices(ctx, set.ElevenLabs)
		if err != nil {
			res.Errors = append(res.Errors, err.Error())
		}
		for _, v := range voices {
			res.Voices = append(res.Voices, v.HelperVoice)
		}
	}

	res.OpenAIKey = s.keyState(set.OpenAI.Key, set.OpenAI.URL+"/audio/speech")
	openAIWhy := ""
	switch {
	case set.OpenAI.Key == "" && isOpenAI(set.OpenAI.URL):
		openAIWhy = "Name the Kura key that holds the OpenAI key."
	case set.OpenAI.Key != "" && res.OpenAIKey != KeyStored:
		openAIWhy = cloud{kura: s.o.Kura}.keyProblem("the speech server", set.OpenAI.Key, set.OpenAI.URL+"/audio/speech").Error()
	}
	for _, v := range (OpenAI{}).voices(set.OpenAI) {
		v.Installed, v.Why = openAIWhy == "", openAIWhy
		res.Voices = append(res.Voices, v.HelperVoice)
	}
	if res.Voices == nil {
		res.Voices = []wire.HelperVoice{}
	}
	return res
}

func (s *Speaker) withState(v Voice, def string) wire.HelperVoice {
	h := v.HelperVoice
	h.Default = h.ID == def
	if h.Why == "" && !s.engineReady(wire.HelperEnginePiper) {
		h.Installed, h.Why = false, "Piper is not installed."
	}
	if h.Why != "" {
		h.Installed = false
	}
	return h
}

func (s *Speaker) engineReady(name string) bool {
	e := s.engines[name]
	if r, ok := e.(interface{ Ready() bool }); ok {
		return r.Ready()
	}
	return e != nil
}

func (s *Speaker) keyState(item, address string) string {
	if item == "" {
		return ""
	}
	if s.o.Kura == nil {
		return KeyMissing
	}
	return s.o.Kura.KeyState(item, address)
}

func (s *Speaker) elevenVoices(ctx context.Context, set wire.HelperTTSCloud) ([]Voice, error) {
	of := set.URL + "\x00" + set.Key
	s.mu.Lock()
	if s.cloudVoicesOf == of && time.Since(s.cloudVoicesAt) < cloudVoicesFresh {
		v := s.cloudVoices
		s.mu.Unlock()
		return v, nil
	}
	s.mu.Unlock()
	voices, err := s.eleven.voices(ctx, set)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.cloudVoices, s.cloudVoicesOf, s.cloudVoicesAt = voices, of, time.Now()
	s.mu.Unlock()
	return voices, nil
}

// defaultVoice is the Piper voice that ships with Ryoku when it is there,
// else the first English one, else the first.
func defaultVoice(piper []Voice) string {
	for _, v := range piper {
		if v.ID == "piper:"+DefaultPiperVoice {
			return v.ID
		}
	}
	for _, v := range piper {
		if strings.HasPrefix(strings.ToLower(v.Language), "en") {
			return v.ID
		}
	}
	if len(piper) > 0 {
		return piper[0].ID
	}
	return "piper:" + DefaultPiperVoice
}

func isOpenAI(address string) bool {
	u, err := url.Parse(address)
	return err == nil && strings.EqualFold(u.Hostname(), "api.openai.com")
}

// resolve finds the voice id names, "" being the one the settings name.
func (s *Speaker) resolve(id string, set wire.HelperTTSSettings) (Voice, error) {
	if id == "" {
		id = set.Voice
	}
	if id == "" {
		id = defaultVoice(piperVoices(s.o.VoiceDirs()))
	}
	engine, name, _ := strings.Cut(id, ":")
	switch engine {
	case "piper":
		for _, v := range piperVoices(s.o.VoiceDirs()) {
			if v.ID == id {
				return v, nil
			}
		}
		if name == DefaultPiperVoice {
			return Voice{}, wire.NewError(wire.CodeNotFound, "The default voice is not installed. Install the piper-voice-en-us-ljspeech package, or pick another voice.")
		}
		return Voice{}, wire.NewError(wire.CodeNotFound, "Oni has no Piper voice called "+name+".")
	case "local":
		if !contains(set.LocalVoices, name) {
			return Voice{}, wire.NewError(wire.CodeNotFound, "Add the voice file in Ryoni before reading with it.")
		}
		v := localVoice(name)
		if v.Why != "" {
			return Voice{}, wire.NewError(wire.CodeNotFound, v.Why)
		}
		return v, nil
	case wire.HelperEngineElevenLabs:
		if name == "" || strings.ContainsAny(name, "/?#") {
			break
		}
		return Voice{HelperVoice: wire.HelperVoice{ID: id, Engine: engine, Name: name}, Remote: name}, nil
	case wire.HelperEngineOpenAI:
		if name == "" {
			break
		}
		return Voice{HelperVoice: wire.HelperVoice{ID: id, Engine: engine, Name: name}, Remote: name}, nil
	}
	return Voice{}, wire.NewError(wire.CodeInvalid, "Oni has no voice "+id+".")
}

// Speak starts reading text and returns its run at once. A reading before
// it is stopped first. watch, when not nil, gets this reading's events too,
// from the reading's own goroutine; done closes after its last event.
func (s *Speaker) Speak(a wire.HelperSpeakArgs, watch func(wire.HelperSpeakEvent)) (run string, done <-chan struct{}, err error) {
	if len(a.Text) > wire.HelperSpeakTextMax {
		return "", nil, wire.NewError(wire.CodeInvalid, "The text is too long to read aloud in one go.")
	}
	sentences := Split(a.Text)
	if len(sentences) == 0 {
		return "", nil, wire.NewError(wire.CodeInvalid, "There is nothing to read aloud.")
	}
	set := s.o.Settings()
	speed := a.Speed
	if speed == 0 {
		speed = set.Speed
	}
	if speed < wire.HelperSpeedMin || speed > wire.HelperSpeedMax {
		return "", nil, wire.NewError(wire.CodeInvalid, "The reading speed goes from 0.5 to 2.")
	}
	voice, err := s.resolve(a.Voice, set)
	if err != nil {
		return "", nil, err
	}
	engine := s.engines[voice.Engine]
	if voice.Engine == wire.HelperEnginePiper && !s.engineReady(wire.HelperEnginePiper) {
		return "", nil, wire.NewError(wire.CodeUnavailable, "Piper is not installed, so Oni cannot read with a Piper voice. Install the piper-tts-bin package, or pick a cloud voice.")
	}
	if !s.player.Ready() {
		return "", nil, wire.NewError(wire.CodeUnavailable, "Oni found no program to play sound with: it needs pw-play from PipeWire, paplay or aplay.")
	}
	if err := s.cloudReady(voice, set); err != nil {
		return "", nil, err
	}

	ctx, cancel := context.WithCancel(context.Background())
	r := &reading{run: newRun(), cancel: cancel, done: make(chan struct{})}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		cancel()
		return "", nil, wire.NewError(wire.CodeUnavailable, "Oni is stopping.")
	}
	old := s.cur
	s.cur = r
	s.o.Hold(1)
	s.mu.Unlock()
	if old != nil {
		old.stop()
		<-old.done
	}
	emit := func(ev wire.HelperSpeakEvent) {
		ev.Run = r.run
		s.o.Notify(ev)
		if watch != nil {
			watch(ev)
		}
	}
	go s.read(ctx, r, Job{Voice: voice, Speed: speed, Settings: set}, engine, sentences, emit)
	return r.run, r.done, nil
}

// cloudReady refuses a cloud voice at once when its key cannot be sent.
func (s *Speaker) cloudReady(v Voice, set wire.HelperTTSSettings) error {
	c := cloud{kura: s.o.Kura}
	var err error
	switch v.Engine {
	case wire.HelperEngineElevenLabs:
		if set.ElevenLabs.Key == "" {
			return wire.NewError(wire.CodeUnavailable, "Name the Kura key that holds the ElevenLabs key in Ryoni under Oni Helper, read aloud.")
		}
		err = c.keyProblem("ElevenLabs", set.ElevenLabs.Key, set.ElevenLabs.URL+"/v1/text-to-speech/")
	case wire.HelperEngineOpenAI:
		if set.OpenAI.Key == "" && isOpenAI(set.OpenAI.URL) {
			return wire.NewError(wire.CodeUnavailable, "Name the Kura key that holds the OpenAI key in Ryoni under Oni Helper, read aloud.")
		}
		err = c.keyProblem("the speech server", set.OpenAI.Key, set.OpenAI.URL+"/audio/speech")
	}
	if err != nil && wire.CodeOf(err) == "" {
		err = wire.NewError(wire.CodeUnavailable, err.Error())
	}
	return err
}

// synth is one sentence's sound, or why it has none.
type synth struct {
	index int
	pcm   PCM
	err   error
}

// read makes each sentence's sound one ahead of the one playing and plays
// them in turn.
func (s *Speaker) read(ctx context.Context, r *reading, job Job, engine Engine, sentences []Sentence, emit func(wire.HelperSpeakEvent)) {
	defer func() {
		s.mu.Lock()
		if s.cur == r {
			s.cur = nil
		}
		s.o.Hold(-1)
		s.mu.Unlock()
		close(r.done)
	}()
	defer r.cancel()
	emit(wire.HelperSpeakEvent{Kind: wire.HelperSpeakStart, Voice: job.Voice.ID, Start: sentences[0].Start, End: sentences[len(sentences)-1].End})

	sounds := make(chan synth)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(sounds)
		for i, sentence := range sentences {
			j := job
			j.Text = sentence.Text
			pcm, err := engine.Synthesize(ctx, j)
			select {
			case sounds <- synth{index: i, pcm: pcm, err: err}:
			case <-ctx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()

	failed := s.play(ctx, sounds, sentences, emit)
	r.cancel()
	wg.Wait()
	switch {
	case r.stopped.Load():
		emit(wire.HelperSpeakEvent{Kind: wire.HelperSpeakDone, Stopped: true})
	case failed != nil:
		emit(wire.HelperSpeakEvent{Kind: wire.HelperSpeakError, Error: failed.Error()})
	default:
		emit(wire.HelperSpeakEvent{Kind: wire.HelperSpeakDone})
	}
}

// How far ahead of what is heard the sound is written, and in what steps.
const (
	aheadMax  = 250 * time.Millisecond
	chunkTime = 40 * time.Millisecond
	// playerStart is how long a fresh player takes to make its first sound.
	playerStart = 150 * time.Millisecond
)

// due is a sentence event sent once the sound reaches sample at.
type due struct {
	at int64
	ev wire.HelperSpeakEvent
}

// play writes each sentence's sound into one player for the whole reading,
// no further ahead of what is heard than aheadMax, and sends each
// sentence's event when its sound begins to play.
func (s *Speaker) play(ctx context.Context, sounds <-chan synth, sentences []Sentence, emit func(wire.HelperSpeakEvent)) error {
	var sink Sink
	var clock pacer
	var pending []due
	closeSink := func() error {
		if sink == nil {
			return nil
		}
		err := sink.Close()
		sink = nil
		return err
	}
	defer closeSink()
	// flush sends the events whose sound plays by now and says how long
	// until the next one does
	flush := func() time.Duration {
		now := time.Now()
		played := clock.played(now)
		for len(pending) > 0 && pending[0].at <= played {
			emit(pending[0].ev)
			pending = pending[1:]
		}
		if len(pending) == 0 {
			return -1
		}
		return clock.until(pending[0].at, now)
	}
	sleep := func(d time.Duration) error {
		if d < time.Millisecond {
			d = time.Millisecond
		}
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-t.C:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	for sound := range sounds {
		if sound.err != nil {
			return sound.err
		}
		pcm := sound.pcm
		if pcm.Rate <= 0 {
			return errors.New("The voice made sound Oni cannot play.")
		}
		if sink == nil || pcm.Rate != clock.rate {
			// a voice that changed its rate needs a player of its own; the
			// sound so far plays out first
			for flush() >= 0 {
				if err := sleep(flush()); err != nil {
					return err
				}
			}
			if err := closeSink(); err != nil {
				return err
			}
			var err error
			if sink, err = s.player.Open(ctx, pcm.Rate); err != nil {
				return err
			}
			clock = pacer{rate: pcm.Rate}
		}
		sentence := sentences[sound.index]
		pending = append(pending, due{at: clock.written, ev: wire.HelperSpeakEvent{
			Kind: wire.HelperSpeakSentence, Index: sound.index, Start: sentence.Start, End: sentence.End,
		}})
		step := max(2, int(int64(pcm.Rate)*int64(chunkTime)/int64(time.Second))*2)
		for off := 0; off < len(pcm.Data); off += step {
			for {
				next := flush()
				ahead := clock.ahead(time.Now())
				if ahead < aheadMax {
					break
				}
				wait := ahead - aheadMax + time.Millisecond
				if next >= 0 && next < wait {
					wait = next
				}
				if err := sleep(wait); err != nil {
					return err
				}
			}
			chunk := pcm.Data[off:min(off+step, len(pcm.Data))]
			if err := sink.Write(chunk); err != nil {
				return err
			}
			clock.wrote(int64(len(chunk)/2), time.Now())
		}
		flush()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for {
		next := flush()
		if next < 0 {
			break
		}
		if err := sleep(next); err != nil {
			return err
		}
	}
	return closeSink()
}

// pacer estimates which sample of a stream is being heard: sound written
// to a player that has run dry plays from the moment it is written.
type pacer struct {
	rate      int
	written   int64
	anchorAt  time.Time
	anchorPos int64
}

func (p *pacer) played(now time.Time) int64 {
	if p.anchorAt.IsZero() || now.Before(p.anchorAt) {
		return p.anchorPos
	}
	pos := p.anchorPos + int64(now.Sub(p.anchorAt).Seconds()*float64(p.rate))
	return min(pos, p.written)
}

func (p *pacer) ahead(now time.Time) time.Duration {
	if p.rate == 0 {
		return 0
	}
	return time.Duration(p.written-p.played(now)) * time.Second / time.Duration(p.rate)
}

// until is how long until sample at is heard.
func (p *pacer) until(at int64, now time.Time) time.Duration {
	if p.anchorAt.IsZero() || p.rate == 0 {
		return 0
	}
	return p.anchorAt.Add(time.Duration(at-p.anchorPos) * time.Second / time.Duration(p.rate)).Sub(now)
}

func (p *pacer) wrote(samples int64, now time.Time) {
	if p.played(now) >= p.written {
		start := now
		if p.anchorAt.IsZero() {
			start = now.Add(playerStart)
		}
		p.anchorAt, p.anchorPos = start, p.written
	}
	p.written += samples
}

// stop cuts r short.
func (r *reading) stop() {
	r.stopped.Store(true)
	r.cancel()
}

// Stop stops the reading run, or any reading when run is empty, and
// returns once it has ended. Stopping a reading that has ended is not an
// error.
func (s *Speaker) Stop(run string) {
	s.mu.Lock()
	r := s.cur
	s.mu.Unlock()
	if r == nil || run != "" && r.run != run {
		return
	}
	r.stop()
	<-r.done
}

// Close stops any reading and refuses new ones.
func (s *Speaker) Close() {
	s.mu.Lock()
	s.closed = true
	r := s.cur
	s.mu.Unlock()
	if r != nil {
		r.stop()
		<-r.done
	}
}

func newRun() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return "speak-" + hex.EncodeToString(b[:])
}
