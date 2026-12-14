package main

import (
	"cmp"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	wm "ryoku-wm"
)

const (
	// long enough for the picker to fold and the workspace to slide in
	emptyPictureDelay = 1500 * time.Millisecond
	// long enough to bring the windows you want forward
	picturePause = 5 * time.Second
)

// ricePicture photographs the focused screen while a rice is worn, for the
// Store. With --empty it goes to a workspace without windows and comes back.
func ricePicture(args []string) error {
	empty := false
	slug := ""
	for _, arg := range args {
		if arg == "--empty" {
			empty = true
		} else {
			slug = arg
		}
	}
	if !validRiceSlug(slug) {
		return fmt.Errorf("rice picture needs the name of a rice")
	}
	if slug != activeRice() {
		return fmt.Errorf("apply this rice first, so the pictures show it")
	}
	state, err := desktopClient().State()
	if err != nil {
		return err
	}
	if state.FocusedOutput == "" {
		return fmt.Errorf("no screen has focus")
	}
	stamp := time.Now().Format("2006-01-02_15.04.05")
	pictures := cmp.Or(os.Getenv("XDG_PICTURES_DIR"), filepath.Join(os.Getenv("HOME"), "Pictures"))
	out := filepath.Join(pictures, "Screenshots", slug+"_"+stamp+".png")
	if empty {
		out = filepath.Join(cacheHome(), "ryoku", "rice-pictures", slug+"_"+stamp+".png")
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	if empty {
		from, to := emptyWorkspace(state)
		if to != from {
			if err := desktopClient().Act(wm.ActionWorkspaceFocus, to); err != nil {
				return fmt.Errorf("could not open an empty workspace: %w", err)
			}
			defer func() { _ = desktopClient().Act(wm.ActionWorkspaceFocus, from) }()
		}
		time.Sleep(emptyPictureDelay)
	} else {
		time.Sleep(picturePause)
	}
	if text, err := exec.Command("ryoku-cmd-grim", "-o", state.FocusedOutput, out).CombinedOutput(); err != nil {
		return fmt.Errorf("could not take the picture: %s", strings.TrimSpace(string(text)+" "+err.Error()))
	}
	fmt.Println(out)
	return nil
}

// emptyWorkspace is the focused screen's workspace and the one to photograph:
// itself when nothing is open on it, else another without windows, else a new one.
func emptyWorkspace(state wm.Snapshot) (from, to string) {
	last := 0
	for _, ws := range state.Workspaces {
		if n, err := strconv.Atoi(ws.ID); err == nil {
			last = max(last, n)
		}
		if ws.Output != state.FocusedOutput || ws.Special {
			continue
		}
		if ws.Active {
			from = ws.ID
		}
		if ws.Windows == 0 && (to == "" || ws.Active) {
			to = ws.ID
		}
	}
	if to == "" {
		to = strconv.Itoa(last + 1)
	}
	return from, to
}
