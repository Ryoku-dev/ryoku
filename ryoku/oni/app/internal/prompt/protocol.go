// Package prompt is the small window Kura asks its passphrase in. The keeper
// starts it with one end of a socket pair; the passphrase travels over that
// and nowhere else.
package prompt

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"ryoku/oni/wire"
)

// Kinds of question the keeper asks.
const (
	KindUnlock  = "unlock"
	KindApprove = "approve"
	KindReveal  = "reveal"
	KindSetup   = "setup"
)

// Choices an approval may offer.
const (
	ChoiceOnce = "once"
	ChoiceBind = "bind"
	ChoiceDeny = "deny"
)

// Request is what the keeper asks the window to show.
type Request struct {
	Kind      string   `json:"kind"`
	Title     string   `json:"title"`
	Lines     []string `json:"lines"`
	Requester string   `json:"requester"`
	Item      string   `json:"item"`
	Target    string   `json:"target"`
	Choices   []string `json:"choices"`
	Attempt   int      `json:"attempt"`
}

// Answer is what the window sends back: a passphrase with a choice, or a
// cancel.
type Answer struct {
	Passphrase string `json:"passphrase,omitempty"`
	Choice     string `json:"choice,omitempty"`
	Cancel     bool   `json:"cancel,omitempty"`
}

// Verdict is the keeper's reply to an answer. Left is how many tries remain
// after a refusal.
type Verdict struct {
	OK      bool   `json:"ok"`
	Message string `json:"message,omitempty"`
	Left    int    `json:"left,omitempty"`
}

// Link speaks the prompt protocol: one bare JSON object per J frame, with no
// ready byte and no request ids, because the channel is an inherited socket
// pair with exactly one peer.
type Link struct {
	rw io.ReadWriter
}

// NewLink wraps the channel.
func NewLink(rw io.ReadWriter) *Link { return &Link{rw: rw} }

func (l *Link) read(v any) error {
	frame, err := wire.ReadFrame(l.rw)
	if err != nil {
		return err
	}
	if frame.Type != wire.FrameMessage {
		return fmt.Errorf("a %c frame arrived where a message was expected", frame.Type)
	}
	dec := json.NewDecoder(bytes.NewReader(frame.Payload))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("the message does not decode: %w", err)
	}
	return nil
}

func (l *Link) write(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	err = wire.WriteFrame(l.rw, wire.FrameMessage, data)
	// the encoded answer holds the passphrase; do not leave it lying in memory
	clear(data)
	return err
}

// ReadRequest waits for the keeper's question.
func (l *Link) ReadRequest() (Request, error) {
	var request Request
	if err := l.read(&request); err != nil {
		return Request{}, err
	}
	switch request.Kind {
	case KindUnlock, KindApprove, KindReveal, KindSetup:
	default:
		return Request{}, fmt.Errorf("the keeper asked a question of an unknown kind %q", request.Kind)
	}
	if request.Title == "" {
		return Request{}, errors.New("the keeper's question has no title")
	}
	return request, nil
}

// WriteRequest sends a question; the keeper's end and the tests use it.
func (l *Link) WriteRequest(request Request) error { return l.write(request) }

// WriteAnswer sends the window's answer.
func (l *Link) WriteAnswer(answer Answer) error { return l.write(answer) }

// ReadAnswer waits for the window's answer; the keeper's end uses it.
func (l *Link) ReadAnswer() (Answer, error) {
	var answer Answer
	err := l.read(&answer)
	return answer, err
}

// WriteVerdict sends the keeper's reply; the keeper's end uses it.
func (l *Link) WriteVerdict(verdict Verdict) error { return l.write(verdict) }

// ReadVerdict waits for the keeper's reply to an answer.
func (l *Link) ReadVerdict() (Verdict, error) {
	var verdict Verdict
	err := l.read(&verdict)
	return verdict, err
}
