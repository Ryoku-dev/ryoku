package mobile

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	clipLimit = 256 << 10
	audioSink = "@DEFAULT_AUDIO_SINK@"
	players   = "--player=ryotunes,%any"
)

type Look struct {
	Style  string `json:"style"`
	Dark   bool   `json:"dark"`
	Accent string `json:"accent"`
}

type snapshot struct {
	ScreenPhase string    `json:"screenPhase,omitempty"`
	DirectTouch bool      `json:"directTouch,omitempty"`
	Locked      bool      `json:"locked,omitempty"`
	Build       *apkBuild `json:"build,omitempty"`
	permissions
	Look
	*SystemStats
	Networks       []networkAddress `json:"networks"`
	Name           string           `json:"name"`
	Volume         int              `json:"volume"`
	Muted          bool             `json:"muted"`
	Battery        int              `json:"battery"`
	HasPlayer      bool             `json:"hasPlayer"`
	CanLaunchTunes bool             `json:"canLaunchTunes"`
	NowPlaying     string           `json:"nowPlaying"`
	Artist         string           `json:"artist"`
	Playing        bool             `json:"playing"`
	Inbox          []transfer       `json:"inbox"`
	Capture        *captureOffer    `json:"capture,omitempty"`
}

func battery() int {
	paths, _ := filepath.Glob("/sys/class/power_supply/BAT*/capacity")
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSpace(string(raw)))
		if err == nil && n >= 0 && n <= 100 {
			return n
		}
	}
	return -1
}

func (s Service) output(ctx context.Context, name string, args ...string) string {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	b, err := s.Output(exec.CommandContext(ctx, name, args...), 8192)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func (s Service) unlocked(ctx context.Context) bool {
	return s.output(ctx, "ryoku-shell", "lock", "status") == "unlocked"
}

func (s Service) status(w http.ResponseWriter, r *http.Request, st state, id string) {
	s.touchPhone(id, r)
	ctx := r.Context()
	result := snapshot{permissions: st.permissions, Name: hostname(), Look: s.Look(), Battery: battery(), Inbox: []transfer{}}
	mode := s.output(ctx, "ryoku-shell", "lock", "status")
	switch mode {
	case "unlocked":
		result.Networks = st.Networks
	case "locked":
		result.Locked = true
		result.permissions = lockedAccess(st.permissions)
	default:
		result.permissions = permissions{}
	}
	result.Bots = bots(result.permissions)
	if s.view != nil {
		if view := s.view.status(); view != nil && view.PhoneID == id {
			phone := view.Phase == "casting" || view.Phase == "invited"
			if (phone && result.Mirror) || (!phone && result.Screen) {
				result.ScreenPhase = view.Phase
			}
		}
	}
	if result.Screen && result.Input {
		result.DirectTouch = s.output(ctx, "ryoku-hub-input", "--direct") == "yes"
	}
	if result.Updates {
		result.Build = st.Build
	}
	if result.Preview {
		result.SystemStats = s.monitor.stats()
		result.SystemStats.Wallpaper = s.currentPoster(ctx).revision
	}
	if result.Files {
		result.Inbox = s.pending(st, id)
		result.Capture = st.offer(id)
	}
	if result.Controls {
		audio := s.output(ctx, "wpctl", "get-volume", audioSink)
		var level float64
		if _, err := fmt.Sscanf(audio, "Volume: %f", &level); err == nil {
			result.Volume = min(100, max(0, int(math.Round(level*100))))
		}
		result.Muted = strings.Contains(audio, "[MUTED]")
		track := s.output(ctx, "playerctl", players, "metadata", "--format", "{{status}}\n{{title}}\n{{artist}}")
		state, tail, _ := strings.Cut(track, "\n")
		result.Playing = state == "Playing"
		result.HasPlayer = state != ""
		_, launcher := exec.LookPath("gtk-launch")
		_, tunes := exec.LookPath("ryotunes")
		result.CanLaunchTunes = !result.Locked && launcher == nil && tunes == nil
		result.NowPlaying, result.Artist, _ = strings.Cut(tail, "\n")
	}
	if result.Locked && result.Controls {
		p, locked := s.controlAccess(r)
		if !locked || !p.Controls || (result.Music && !p.Music) {
			fail(w, 403, "Controls unavailable")
			return
		}
	} else if mode == "unlocked" && !s.unlocked(ctx) {
		fail(w, 403, "Desktop lock state changed")
		return
	}
	send(w, 200, result)
}

func (s Service) clipText(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	types := s.output(ctx, "wl-paste", "--list-types")
	if types == "" || strings.Contains(types, "x-kde-passwordManagerHint") || strings.Contains(types, "application/x-keepassxc") {
		return "", errors.New("Private clipboard content")
	}
	data, err := s.Output(exec.CommandContext(ctx, "wl-paste", "--no-newline", "--type", "text"), clipLimit)
	if err != nil || !utf8.Valid(data) || strings.HasPrefix(strings.TrimSpace(string(data)), "ryokuhub://") {
		return "", errors.New("No shareable text on the desktop")
	}
	return string(data), nil
}

func (s Service) readClip(w http.ResponseWriter, r *http.Request, _ state, _ string) {
	text, err := s.clipText(r.Context())
	if err != nil {
		fail(w, 422, err.Error())
		return
	}
	if !s.stillAllowed(r, clipboard) {
		fail(w, 403, "Clipboard sharing unavailable")
		return
	}
	send(w, 200, map[string]string{"text": text})
}

func (s Service) writeClip(w http.ResponseWriter, r *http.Request, _ state, id string) {
	var req struct{ Text *string }
	if !decode(w, r, 2<<20, &req) {
		return
	}
	if req.Text == nil || len(*req.Text) > clipLimit {
		fail(w, 400, "Send up to 256 KiB of text")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if !s.stillAllowed(r, clipboard) {
		fail(w, 403, "Clipboard sharing unavailable")
		return
	}
	cmd := exec.CommandContext(ctx, "wl-copy", "--type", "text/plain;charset=utf-8")
	cmd.Stdin = strings.NewReader(*req.Text)
	if cmd.Run() != nil {
		fail(w, 503, "Desktop clipboard unavailable")
		return
	}
	s.noteClip(id, *req.Text)
	send(w, 200, struct{}{})
}

func (s Service) control(w http.ResponseWriter, r *http.Request, _ state, _ string) {
	var req struct {
		Action string
		Value  *int
	}
	if !decode(w, r, 1024, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	eligible := false
	switch req.Action {
	case "openTunes":
		cmd = exec.CommandContext(ctx, "gtk-launch", "ryotunes")
	case "playPause":
		eligible = true
		cmd = exec.CommandContext(ctx, "playerctl", players, "play-pause")
	case "next", "previous":
		eligible = true
		cmd = exec.CommandContext(ctx, "playerctl", players, req.Action)
	case "mute":
		eligible = true
		cmd = exec.CommandContext(ctx, "wpctl", "set-mute", audioSink, "toggle")
	case "volume":
		if req.Value == nil || *req.Value < 0 || *req.Value > 100 {
			fail(w, 400, "Choose a volume from 0 to 100")
			return
		}
		eligible = true
		cmd = exec.CommandContext(ctx, "wpctl", "set-volume", audioSink, strconv.Itoa(*req.Value)+"%")
	case "lock":
		cmd = exec.CommandContext(ctx, "ryoku-shell", "lock")
	case "nextWallpaper":
		eligible = true
		cmd = exec.CommandContext(ctx, "ryogami", "wallpaper", "next")
	default:
		fail(w, 400, "Unknown control")
		return
	}
	if !s.lockActionAllowed(r, controls, eligible) {
		fail(w, 403, "Desktop control unavailable")
		return
	}
	if cmd.Run() != nil {
		fail(w, 503, "Desktop control unavailable")
		return
	}
	send(w, 200, struct{}{})
}
