package mobile

import (
	"bytes"
	"context"
	"net/http/httptest"
	"testing"
	"time"
)

func TestScreenPermission(t *testing.T) {
	f := setup(t)
	token, _ := f.pair()
	f.expect(401, "", "GET", "screen", "")
	f.command("allow", "screen", "off")
	f.command("allow", "input", "off")
	f.expect(403, token, "GET", "screen", "")
	f.command("allow", "screen", "on")
	f.expect(400, token, "GET", "screen?quality=unknown", "")
	f.expect(503, token, "GET", "screen", "")
	f.expect(403, token, "POST", "input", `{"action":"click"}`)
	t.Setenv("LOCK", "locked")
	f.expect(403, token, "GET", "screen", "")
}

func TestScreenStops(t *testing.T) {
	for _, reason := range []string{"lock", "revoke", "disable"} {
		t.Run(reason, func(t *testing.T) {
			f := setup(t)
			tok, id := f.pair()
			f.command("allow", "screen", "on")
			controller := screenBridge{Service: f.Service}
			r := httptest.NewRequest("GET", "/v1/screen", nil)
			r.Header.Set("Authorization", "Bearer "+tok)
			ctx, cancel := context.WithCancel(r.Context())
			defer cancel()
			finished := make(chan struct{})
			go func() {
				defer close(finished)
				controller.watchAccess(ctx, cancel, r, id, screens, 125*time.Millisecond)
			}()
			select {
			case <-finished:
				t.Fatal("cancelled before access changed")
			case <-time.After(180 * time.Millisecond):
			}
			switch reason {
			case "lock":
				t.Setenv("LOCK", "locked")
			case "revoke":
				f.command("revoke", id)
			case "disable":
				f.command("allow", "screen", "off")
			}
			select {
			case <-finished:
			case <-time.After(time.Second):
				t.Fatal("still streaming")
			}
		})
	}
}

func TestScreenWireFormat(t *testing.T) {
	frame := []byte{5, 0, 2, 208, 0, 0, 0, 5, 0, 0, 0, 1, 0x65}
	for _, invalid := range [][]byte{frame[:7], frame[:9], {0, 0, 0, 0, 0, 0, 0, 0}, {5, 0, 2, 208, 255, 255, 255, 255}} {
		out := make(chan []byte, 2)
		readFrames(context.Background(), bytes.NewReader(append(bytes.Clone(frame), invalid...)), out)
		if !bytes.Equal(<-out, frame) {
			t.Fatal("incomplete frame")
		}
		if _, ok := <-out; ok {
			t.Fatal("forwarded an invalid frame")
		}
	}
}
