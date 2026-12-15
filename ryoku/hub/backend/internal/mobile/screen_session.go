package mobile

import (
	"context"
	"errors"
	"net/http"
	"os"
	"time"
)

type screenSession struct {
	PhoneID string `json:"phoneId"`
	Phase   string `json:"phase"`
	Error   string `json:"error,omitempty"`
}

type screenSource struct {
	node   uint32
	remote *os.File
	close  func()
}

type displayRequest struct {
	screenSession
	ctx    context.Context
	cancel context.CancelFunc
	source chan screenSource
	joined bool
}

func (b *screenBridge) status() *screenSession {
	b.mu.Lock()
	defer b.mu.Unlock()
	v := b.current
	if v == nil || v.ctx.Err() != nil && v.Phase != "failed" {
		return nil
	}
	info := v.screenSession
	return &info
}

func (b *screenBridge) stop(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if v := b.current; v != nil && v.PhoneID == id {
		v.cancel()
		b.current = nil
	}
}

func (b *screenBridge) phase(v *displayRequest, phase, problem string) {
	b.mu.Lock()
	v.Phase, v.Error = phase, problem
	b.mu.Unlock()
}

// A desktop choice is reserved for one phone and can be consumed exactly once.
func (b *screenBridge) begin(id string, r *http.Request) (*displayRequest, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if v := b.current; v != nil && v.ctx.Err() == nil {
		if r != nil && !v.joined && v.PhoneID == id && (v.Phase == "choosing" || v.Phase == "ready") {
			v.joined = true
			return v, nil
		}
		return nil, errors.New("Another screen session is open. End it first.")
	}
	ctx, cancel := context.WithCancel(context.Background())
	v := &displayRequest{
		screenSession: screenSession{PhoneID: id, Phase: "choosing"},
		ctx:           ctx, cancel: cancel, joined: r != nil, source: make(chan screenSource),
	}
	b.current = v
	go b.watchAccess(ctx, cancel, r, id, screens, 125*time.Millisecond)
	go b.choose(v)
	return v, nil
}

func (b *screenBridge) choose(v *displayRequest) {
	node, remote, closePortal, err := b.open(v.ctx, v.cancel)
	if err != nil {
		if v.ctx.Err() == nil {
			b.phase(v, "failed", screenProblem(err))
		}
		v.cancel()
		return
	}
	b.phase(v, "ready", "")
	select {
	case v.source <- screenSource{node, remote, closePortal}:
		return
	case <-v.ctx.Done():
	case <-time.After(time.Minute):
	}
	v.cancel()
	remote.Close()
	closePortal()
}
