package mobile

import (
	"context"
	"net/http"
	"sync"
	"time"
)

type mirrorBridge struct {
	Service
	session sync.Mutex
}

func mirrorEnabled(p permissions) bool { return p.Mirror }

func (b *mirrorBridge) mirrorStatus(w http.ResponseWriter, r *http.Request, _ state, _ string) {
	adb, scrcpy := mirrorTools()
	status := "tools"
	if host := mirrorLAN(r.RemoteAddr); host == "" {
		status = "lan-required"
	} else if adb != "" && scrcpy != "" {
		_, peer, err := discoverAndroid(r.Context(), adb, host)
		if err == nil {
			status = peer.State
		}
	}
	if !b.stillAllowed(r, mirrorEnabled) {
		fail(w, 403, "Phone mirroring is paused.")
		return
	}
	send(w, 200, map[string]string{"state": status})
}

func (b *mirrorBridge) mirrorStart(w http.ResponseWriter, r *http.Request, _ state, id string) {
	if !decode(w, r, 128, &struct{}{}) {
		return
	}
	adb, scrcpy := mirrorTools()
	if adb == "" || scrcpy == "" {
		fail(w, 503, "Install Android Platform Tools and scrcpy on your desktop.")
		return
	}
	if !b.session.TryLock() {
		fail(w, 409, "A phone mirror is already open. Close it on the desktop first.")
		return
	}
	device, err := connectPhone(r.Context(), adb, mirrorLAN(r.RemoteAddr))
	if err != nil {
		b.session.Unlock()
		fail(w, 409, err.Error())
		return
	}
	if r.Context().Err() != nil || !b.stillAllowed(r, mirrorEnabled) {
		b.session.Unlock()
		fail(w, 403, "Phone mirroring is paused.")
		return
	}
	// The mirror outlives the HTTP request. Keep checking the phone grant until scrcpy exits.
	ctx, cancel := context.WithCancel(context.Background())
	go b.watchAccess(ctx, cancel, r.Clone(ctx), id, mirrorEnabled, 500*time.Millisecond)
	err = startMirror(ctx, adb, scrcpy, device, func() { cancel(); b.session.Unlock() })
	if err != nil {
		fail(w, 503, err.Error())
		return
	}
	send(w, 200, map[string]string{"state": "started"})
}
