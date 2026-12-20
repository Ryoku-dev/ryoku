package main

import (
	"context"
	"crypto/md5"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

var errStudioBusy = errors.New("busy")

// A bake can take minutes. Other bakes wait briefly, while edits only
// need the project lock during the final revision check and install.
func studioBakeLease(id string) (*os.File, error) {
	dir, err := studioDir(id)
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, ".bake.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(250 * time.Millisecond)
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return f, nil
		}
		if err != syscall.EWOULDBLOCK {
			f.Close()
			return nil, err
		}
		if time.Now().After(deadline) {
			f.Close()
			return nil, errStudioBusy
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func studioFrames(id string) (string, error) {
	lease, err := studioBakeLease(id)
	if err != nil {
		return "", err
	}
	defer lease.Close()
	dir := filepath.Dir(lease.Name())
	base, err := studioMD5(dir)
	if err != nil {
		return "", err
	}
	frames := filepath.Join(dir, "frames")
	if err := studioDiscard(frames); err != nil {
		return "", err
	}
	if err := os.Mkdir(frames, 0700); err != nil {
		return "", err
	}
	return frames, os.WriteFile(filepath.Join(frames, ".base"), []byte(base), 0600)
}

func studioBake(id string) (studioBakeResult, error) {
	return studioBakeProject(context.Background(), id, false)
}

func studioPack(id string) (studioBakeResult, error) {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	return studioBakeProject(ctx, id, true)
}

func studioBakeProject(ctx context.Context, id string, draw bool) (studioBakeResult, error) {
	var result studioBakeResult
	lease, err := studioBakeLease(id)
	if err == errStudioBusy {
		return studioBakeResult{Error: "busy"}, nil
	}
	if err != nil {
		return result, err
	}
	defer lease.Close()
	dir := filepath.Dir(lease.Name())
	raw, err := readBoundedFile(filepath.Join(dir, "project.json"), studioProjectLimit)
	if err != nil {
		return result, err
	}
	base := fmt.Sprintf("%x", md5.Sum(raw))
	project, err := studioDecode(raw, dir)
	if err != nil {
		return result, err
	}
	frames := filepath.Join(dir, "frames")
	if draw {
		// The headless QML baker only draws. It must not call frames or
		// bake through a second process while this process holds the lease.
		tmp, err := os.MkdirTemp(dir, ".bake-")
		if err != nil {
			return result, err
		}
		defer os.RemoveAll(tmp)
		frames = filepath.Join(tmp, "frames")
		if err := os.Mkdir(frames, 0700); err != nil {
			return result, err
		}
		job := studioRenderJob{Action: "bake", Project: id, Frames: frames}
		if err := runRendererContext(ctx, job, &result, 6*time.Minute); err != nil {
			return studioBakeResult{}, err
		}
		if !result.OK {
			return result, nil
		}
	} else {
		start, err := readBoundedFile(filepath.Join(frames, ".base"), 32)
		if err != nil {
			return result, err
		}
		if string(start) != base {
			return studioBakeResult{Error: "changed"}, nil
		}
	}
	result, err = studioBakeFrames(ctx, dir, frames, base, project)
	if draw && err == nil && result.OK {
		_ = os.Rename(filepath.Join(filepath.Dir(frames), "thumb.png"), filepath.Join(dir, "thumb.png"))
	}
	return result, err
}
