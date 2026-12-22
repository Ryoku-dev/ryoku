package main

// Drawing a project without the studio's window: the cards are QML, so a small Quickshell run
// (quickshell/studio/render.qml) draws them on a one-pixel surface nobody sees, with the same
// parts the studio draws with, and answers in a file.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type studioRenderJob struct {
	Linked  bool    `json:"linked,omitempty"`
	Front   bool    `json:"front,omitempty"`
	Action  string  `json:"action"` // still, moving or bake
	Project string  `json:"project"`
	Card    string  `json:"card,omitempty"`
	Out     string  `json:"out,omitempty"`
	Plane   string  `json:"plane,omitempty"`
	At      float64 `json:"at"`
	Frames  string  `json:"frames,omitempty"`
	Base    string  `json:"base,omitempty"`
	Answer  string  `json:"answer"`
}

// studioQMLProblem is QML of the project's own that did not load, and so was not drawn. No layer
// means it is the card's face
type studioQMLProblem struct {
	Layer   string `json:"layer,omitempty"`
	Problem string `json:"problem"`
}

// studioAppDir is the studio's QML: the checkout's while the shell runs from one, else the
// deployed Settings tree, as ryoku-shell picks it (qsSelect)
func studioAppDir() (string, error) {
	var tried []string
	if shell := os.Getenv("RYOKU_SHELL_DIR"); shell != "" {
		tried = append(tried, filepath.Join(shell, "..", "hub", "quickshell", "studio"))
	}
	tried = append(tried, filepath.Join(filepath.Dir(profileDir()), "quickshell", "hub", "studio"))
	for _, dir := range tried {
		if studioRegular(filepath.Join(dir, "library", "manifest.json")) {
			return filepath.Clean(dir), nil
		}
	}
	return "", fmt.Errorf("Card Studio is not at %s; run ryoku update", strings.Join(tried, " or "))
}

// studioDisplay names the desktop to draw on, also from a terminal that was not started in it
func studioDisplay() (string, error) {
	if d := os.Getenv("WAYLAND_DISPLAY"); d != "" {
		return d, nil
	}
	socks, _ := filepath.Glob(filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "wayland-*"))
	for _, s := range socks {
		if !strings.HasSuffix(s, ".lock") {
			return filepath.Base(s), nil
		}
	}
	return "", errors.New("drawing a card needs a running Ryoku desktop; log in, then try again")
}

func studioRender(job studioRenderJob, base string, answer any) error {
	dir := ""
	if base != "" {
		var err error
		if dir, err = studioDir(job.Project); err != nil {
			return err
		}
		lock, err := studioLock(dir)
		if err != nil {
			return err
		}
		disk, err := studioMD5(dir)
		lock.Close()
		if err != nil {
			return err
		}
		if disk != base {
			return studioConflict{"changed", disk}
		}
		// The child refuses a revision it loads with another md5, so
		// saves never wait minutes for a draw to finish.
		job.Base = base
	}
	p, dir, err := studioLoad(job.Project)
	if err != nil {
		return err
	}
	if job.Action == "moving" || job.Action == "loop" || job.Linked {
		if _, e := os.Lstat(filepath.Join(dir, "video")); !os.IsNotExist(e) {
			return errors.New("video cards share as the original PNG")
		}
	}
	if job.Linked && (!p.Card.Sticker.Enabled || p.Face != "") {
		return errors.New("choose Free canvas without a custom face to share a linked card")
	}
	if strings.EqualFold(filepath.Ext(job.Out), ".ryokucard") && !p.Card.Sticker.Enabled {
		return errors.New("choose Free canvas to export a portable card")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	err = runRendererContext(ctx, job, answer, 6*time.Minute)
	if err != nil && job.Base != "" && err.Error() == "changed" {
		disk, readErr := studioMD5(dir)
		if readErr != nil {
			return readErr
		}
		return studioConflict{"changed", disk}
	}
	return err
}

func runRenderer(job studioRenderJob, answer any, timeout time.Duration) error {
	return runRendererContext(context.Background(), job, answer, timeout)
}

func runRendererContext(parentCtx context.Context, job studioRenderJob, answer any, timeout time.Duration) error {
	app, err := studioAppDir()
	if err != nil {
		return err
	}
	display, err := studioDisplay()
	if err != nil {
		return err
	}
	// The bridge also removes this private request directory if sharing is cancelled.
	parent := ""
	if job.Card != "" {
		parent = filepath.Dir(job.Out)
	}
	scratch, err := os.MkdirTemp(parent, "ryoku-studio-render-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	job.Answer = filepath.Join(scratch, "answer.json")
	if job.Card != "" && job.Card != "own" {
		job.Card, err = renderBinderEntry(job.Card, scratch)
		if err != nil {
			return err
		}
	}
	raw, err := json.Marshal(job)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(parentCtx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "qs", "-p", filepath.Join(app, "render.qml"))
	if job.Project != "" {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
		cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	}
	cmd.WaitDelay = time.Second
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "__QUICKSHELL") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	// Headless exports use the same QML collector policy as Studio.
	if _, set := os.LookupEnv("QV4_GC_TIMELIMIT"); !set {
		cmd.Env = append(cmd.Env, "QV4_GC_TIMELIMIT=0")
	}
	cmd.Env = append(cmd.Env, "RYOKU_STUDIO_JOB="+string(raw), "WAYLAND_DISPLAY="+display, "QT_QPA_PLATFORM=wayland")
	if self, err := os.Executable(); err == nil {
		// the run calls ryoku-hub back, and must get this one
		cmd.Env = append(cmd.Env, "PATH="+filepath.Dir(self)+":"+os.Getenv("PATH"))
	}
	var log bytes.Buffer
	cmd.Stdout, cmd.Stderr = &log, &log
	runErr := cmd.Start()
	if runErr == nil {
		stop := func() {}
		if job.Project != "" {
			stop = studioGuardGroup(cmd.Process.Pid)
		}
		runErr = cmd.Wait()
		stop()
	}
	if parentCtx.Err() != nil {
		return parentCtx.Err()
	}
	got, err := readBoundedFile(job.Answer, 1<<20)
	if err != nil {
		if errors.Is(runErr, exec.ErrNotFound) {
			return errors.New("drawing a card needs Quickshell (qs), which is not installed")
		}
		if ctx.Err() != nil {
			return errors.New("drawing the card took too long")
		}
		return fmt.Errorf("the card could not be drawn: %s", studioLogTail(log.Bytes()))
	}
	var failed struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(got, &failed) == nil && failed.Error != "" {
		return errors.New(failed.Error)
	}
	return json.Unmarshal(got, answer)
}

// studioGuardGroup ends a renderer's process group when this process ends, also
// by SIGKILL: Pdeathsig reaches qs alone, not the uploads it started. A shell in
// the group waits on a pipe only this process can write, then kills the group.
func studioGuardGroup(pgid int) func() {
	r, w, err := os.Pipe()
	if err != nil {
		return func() {}
	}
	defer r.Close()
	guard := exec.Command("/bin/sh", "-c", "read -r _; kill -9 0")
	guard.Stdin = r
	guard.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pgid: pgid}
	if guard.Start() != nil {
		w.Close()
		return func() {}
	}
	return func() {
		w.Close()
		_ = guard.Wait()
	}
}

// studioLogTail keeps the lines of a failed run that say why
func studioLogTail(log []byte) string {
	lines := strings.Split(strings.TrimSpace(string(log)), "\n")
	keep := []string{}
	for _, line := range lines {
		if strings.Contains(line, "ERROR") || strings.Contains(line, "Error") || strings.Contains(line, "caused by") {
			keep = append(keep, strings.TrimSpace(line))
		}
	}
	if len(keep) == 0 {
		keep = lines[max(0, len(lines)-3):]
	}
	return strings.Join(keep[:min(len(keep), 6)], "; ")
}

// studioExport draws a project into a picture file: a PNG of the card or of one plane at a
// moment of its loop, or a GIF of the moving card for a chat
func studioExport(id, out, plane string, at float64, front, linked bool, base string, copyFile bool) (any, error) {
	full, err := filepath.Abs(out)
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(filepath.Dir(full)); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("the folder %s is not there", filepath.Dir(full))
	}
	ext := strings.ToLower(filepath.Ext(full))
	if linked && (plane != "" || (ext != ".png" && ext != ".gif")) {
		return nil, errors.New("--linked needs a whole PNG or GIF card")
	}
	job := studioRenderJob{Project: id, Out: full, Plane: plane, At: at, Front: front, Linked: linked}
	switch ext {
	case ".ryokucard":
		if plane != "" {
			return nil, errors.New("a portable card needs the whole canvas")
		}
		job.Action = "still"
	case ".png":
		job.Action = "still"
	case ".gif":
		if plane != "" {
			return nil, errors.New("a GIF shows the whole card; use .png for one plane")
		}
		job.Action = "moving"
	case ".webp":
		if linked || front || copyFile || plane == "sticker" {
			return nil, errors.New("a WebP loop takes no --linked, --front, --copy or sticker plane")
		}
		if _, ok := studioPlaneSizes[plane]; plane != "" && !ok {
			return nil, fmt.Errorf("unknown plane %q", plane)
		}
		return studioExportLoop(job, base, full)
	default:
		return nil, errors.New("render writes a .png, .ryokucard, .gif or .webp")
	}
	if _, ok := studioPlaneSizes[plane]; plane != "" && plane != "sticker" && !ok {
		return nil, fmt.Errorf("unknown plane %q", plane)
	}
	var answer struct {
		Problems []studioQMLProblem `json:"problems"`
	}
	if err = studioRender(job, base, &answer); err != nil {
		return nil, err
	}
	st, err := os.Stat(full)
	if err != nil {
		return nil, errors.New("the picture was not written")
	}
	result := map[string]any{"file": full, "bytes": st.Size()}
	if copyFile {
		data, err := readBoundedFile(full, maxPictureBytes)
		if err != nil {
			return nil, err
		}
		if err := copyCardFile("Ryoku-"+rand.Text()+ext, data); err != nil {
			return nil, err
		}
		result["copied"] = true
	}
	if len(answer.Problems) > 0 {
		result["problems"] = answer.Problems
	}
	return result, nil
}

// studioExportLoop has the renderer draw one PNG per frame of the loop (the card's face alone, or
// one plane), then encodes them as a lossy animated WebP written whole and renamed into place
func studioExportLoop(job studioRenderJob, base, full string) (any, error) {
	// Held to the end so a SIGTERM during the encode ends this function and its deferred
	// cleanups run, instead of the default handler killing the process with files behind.
	sig, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	frames, err := os.MkdirTemp("", "ryoku-studio-loop-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(frames)
	job.Action, job.Frames = "loop", frames
	var answer struct {
		Frames   int                `json:"frames"`
		Width    int                `json:"width"`
		Height   int                `json:"height"`
		Loop     float64            `json:"loop"`
		Problems []studioQMLProblem `json:"problems"`
	}
	if err := studioRender(job, base, &answer); err != nil {
		return nil, err
	}
	if answer.Frames < 1 || answer.Frames > studioFPS*6 || answer.Width < 1 || answer.Height < 1 {
		return nil, errors.New("the renderer answered with no usable frames")
	}
	paths := make([]string, answer.Frames)
	durations := make([]int, answer.Frames)
	for i := range paths {
		paths[i] = filepath.Join(frames, fmt.Sprintf("%04d.png", i))
		durations[i] = 1000 / studioFPS
		raw, err := readBoundedFile(paths[i], studioFrameBytes)
		if err != nil {
			return nil, fmt.Errorf("frame %d: %w", i, err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(raw))
		if err == nil && (cfg.Width != answer.Width || cfg.Height != answer.Height) {
			err = studioScaledFrame(paths[i], raw, cfg, answer.Width, answer.Height)
		}
		if err != nil {
			return nil, fmt.Errorf("frame %d is not a %dx%d picture", i, answer.Width, answer.Height)
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(full), ".ryoku-loop-*.webp")
	if err != nil {
		return nil, err
	}
	tmp.Close()
	defer os.Remove(tmp.Name())
	ctx, cancel := context.WithTimeout(sig, 2*time.Minute)
	defer cancel()
	data, err := studioAnimatedWebP(ctx, paths, durations, tmp.Name(), maxPictureBytes, true)
	if err != nil {
		return nil, err
	}
	if err := os.Rename(tmp.Name(), full); err != nil {
		return nil, err
	}
	result := map[string]any{"file": full, "bytes": len(data), "fps": studioFPS, "frames": answer.Frames,
		"width": answer.Width, "height": answer.Height, "loop": answer.Loop}
	if answer.Problems == nil {
		answer.Problems = []studioQMLProblem{}
	}
	result["problems"] = answer.Problems
	return result, nil
}
