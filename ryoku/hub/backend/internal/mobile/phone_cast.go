package mobile

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"os/exec"
	"time"
)

const castType = "application/vnd.ryoku.phone-avc"

func (b *mirrorBridge) cast(w http.ResponseWriter, r *http.Request, _ state, id string) {
	player, err := exec.LookPath("mpv")
	if err != nil {
		fail(w, 503, "Install mpv on Ryoku to show this phone.")
		return
	}
	if !b.session.TryLock() {
		fail(w, 409, "Close the other phone mirror on Ryoku first.")
		return
	}
	defer b.session.Unlock()
	if r.Method == http.MethodGet {
		if v := b.view.status(); v != nil && v.Phase != "failed" && (v.Phase != "invited" || v.PhoneID != id) {
			fail(w, 409, "End the current screen session first.")
			return
		}
		send(w, 200, map[string]bool{"ready": true})
		return
	}
	if r.Header.Get("Content-Type") != castType {
		fail(w, 415, "Expected a phone video stream.")
		return
	}

	v, err := b.view.phoneSession(id, true)
	if err != nil {
		fail(w, 409, err.Error())
		return
	}
	ctx, cancel := v.ctx, v.cancel
	defer cancel()
	disconnected := context.AfterFunc(r.Context(), cancel)
	defer disconnected()
	ctrl := http.NewResponseController(w)
	_ = ctrl.SetWriteDeadline(time.Time{})
	go b.watchAccess(ctx, cancel, r, id, mirrorEnabled, 250*time.Millisecond)
	// Closing the player or revoking access must interrupt an idle upload as well.
	interrupted := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		_ = ctrl.SetReadDeadline(time.Now())
		close(interrupted)
	})
	defer func() {
		if !stop() {
			<-interrupted
		}
	}()
	// Force raw video. No URL, playlist, script or player settings come from the phone.
	cmd := exec.CommandContext(ctx, player, "--no-config", "--no-load-scripts", "--no-ytdl",
		"--vo=wlshm", "--cache-pause=no", "--stop-screensaver=no", "--no-audio", "--no-sub", "--no-osc", "--no-terminal", "--no-cache", "--untimed",
		"--demuxer=lavf", "--demuxer-lavf-format=h264", "--demuxer-lavf-probe-info=no",
		"--stream-buffer-size=4096", "--demuxer-lavf-buffersize=4096", "--vd-lavc-threads=1",
		"--title=Ryoku Hub · Phone", "--autofit=85%x85%", "-")
	pipe, err := cmd.StdinPipe()
	if err != nil || cmd.Start() != nil {
		fail(w, 503, "Ryoku couldn’t open the phone window.")
		return
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); cancel(); close(done) }()
	defer func() { _ = pipe.Close(); cancel(); <-done }()
	var frame []byte
	for ctx.Err() == nil {
		_ = ctrl.SetReadDeadline(time.Now().Add(8 * time.Second))
		if ctx.Err() != nil {
			break
		}
		frame, err = castFrame(r.Body, frame)
		if err == io.EOF {
			send(w, 200, struct{}{})
			return
		}
		if err != nil || ctx.Err() != nil {
			fail(w, 400, "Phone sharing ended.")
			return
		}
		if len(frame) > 0 {
			if _, err := pipe.Write(frame); err != nil {
				break
			}
		}
	}
	fail(w, 409, "The phone window closed on Ryoku.")
}

func castFrame(input io.Reader, buf []byte) ([]byte, error) {
	var header [4]byte
	if _, err := io.ReadFull(input, header[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(header[:])
	if n == 0 {
		return buf[:0], nil
	}
	if n > 4<<20 || n < 4 {
		return nil, errors.New("invalid video length")
	}
	if cap(buf) < int(n) {
		buf = make([]byte, n)
	}
	buf = buf[:n]
	if _, err := io.ReadFull(input, buf); err != nil {
		return nil, io.ErrUnexpectedEOF
	}
	if !bytes.HasPrefix(buf, []byte{0, 0, 0, 1}) && !bytes.HasPrefix(buf, []byte{0, 0, 1}) {
		return nil, errors.New("expected AVC start code")
	}
	return buf, nil
}

func (b *screenBridge) phoneSession(id string, start bool) (*displayRequest, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if previous := b.current; previous != nil && previous.ctx.Err() == nil {
		if !start || previous.Phase != "invited" || previous.PhoneID != id {
			return nil, errors.New("End the current screen session first.")
		}
		previous.cancel()
	}
	v := &displayRequest{screenSession: screenSession{PhoneID: id, Phase: "invited"}}
	if start {
		v.Phase = "casting"
		v.ctx, v.cancel = context.WithCancel(context.Background())
	} else {
		v.ctx, v.cancel = context.WithTimeout(context.Background(), time.Minute)
		go b.watchAccess(v.ctx, v.cancel, nil, id, mirrorEnabled, 500*time.Millisecond)
	}
	b.current = v
	return v, nil
}
