// Package speak reads text aloud for Oni Helper: it splits a text into
// sentences, has an engine make the sound of each one while the sentence
// before it plays, and plays the sound through the desktop's sound server.
// Nothing runs between readings: the voice program and the player are
// started for a reading and end with it.
package speak

import (
	"context"
	"net/http"

	"ryoku/oni/wire"
)

// PCM is sound as the engines make it and the player takes it: signed
// 16-bit little-endian samples, one channel, Rate samples a second.
type PCM struct {
	Rate int
	Data []byte
}

// Voice is a voice with what its engine needs to read with it.
type Voice struct {
	wire.HelperVoice
	// Model and Config are a Piper voice's files.
	Model  string
	Config string
	// Remote is the voice's name at a cloud engine.
	Remote string
}

// Job is one sentence to make the sound of.
type Job struct {
	Voice    Voice
	Text     string
	Speed    float64
	Settings wire.HelperTTSSettings
}

// Engine makes the sound of one sentence.
type Engine interface {
	Synthesize(ctx context.Context, j Job) (PCM, error)
}

// Player opens a stream of sound for one reading.
type Player interface {
	// Open starts playing sound at rate; ending ctx cuts it off at once.
	Open(ctx context.Context, rate int) (Sink, error)
	// Ready reports whether a player program is present.
	Ready() bool
}

// Sink takes the sound of a reading as it is made.
type Sink interface {
	Write(pcm []byte) error
	// Close ends the sound and returns once it has played.
	Close() error
}

// Kura is how the cloud engines reach a key without holding it, the way
// the Gate does: KeyState says "stored", "locked", "missing" or "unbound"
// for an item sent to address, and Do sends req with the item attached as
// its host binding says.
type Kura interface {
	KeyState(item, address string) string
	Do(ctx context.Context, item string, req *http.Request) (*http.Response, error)
}

// The states Kura.KeyState reports.
const (
	KeyStored  = "stored"
	KeyLocked  = "locked"
	KeyMissing = "missing"
	KeyUnbound = "unbound"
)
