package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	wm "ryoku-wm"
)

type event struct {
	Event string          `json:"event"`
	Data  json.RawMessage `json:"data"`
}

// eventFamilies are the nine subscribable families the compositor's ipc.h
// defines, in bit order. All are requested so the stream matches the
// compositor's own contract surface; the switch below maps the five the seam
// has a frame for, and ignores the rest until one exists.
var eventFamilies = []string{
	"theme", "overview", "keyboard_layout", "windows", "workspaces",
	"submap", "screencast", "layers", "outputs",
}

func runWatch() error {
	conn, err := subscribe(eventFamilies)
	if err != nil {
		return err
	}
	defer conn.Close()

	// Umbriel sends no connect replay, so query the current state and publish
	// it before marking the stream ready; a quiet session would otherwise show
	// nothing (or a reconnect stale data) until the first compositor event.
	state, err := queryState()
	haveOutputs := err == nil
	if haveOutputs {
		frames := []wm.Frame{
			{Kind: wm.FrameOutputs, Outputs: outputsOf(state, false)},
			{Kind: wm.FrameWorkspaces, Workspaces: workspacesOf(state)},
			{Kind: wm.FrameWindows, Windows: windowsOf(state)},
		}
		if focus := focusedOutput(state); focus != "" {
			frames = append(frames, wm.Frame{Kind: wm.FrameFocus, FocusedOutput: focus})
		}
		for _, f := range frames {
			if err := emit(f); err != nil {
				return err
			}
		}
	} else {
		state = uState{}
	}
	if err := emit(wm.Frame{Kind: wm.FrameReady}); err != nil {
		return err
	}
	// The bar hides its layout indicator until it sees FrameKeyboard.
	if err := emitKeyboardFrame(emit); err != nil {
		return err
	}
	reader := bufio.NewReader(conn)
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return fmt.Errorf("umbriel watch: %w", err)
		}
		var ev event
		if json.Unmarshal(line, &ev) != nil {
			continue
		}
		switch ev.Event {
		case "outputs":
			if json.Unmarshal(ev.Data, &state.Outputs) == nil {
				haveOutputs = true
				if err := emit(wm.Frame{Kind: wm.FrameOutputs, Outputs: outputsOf(state, false)}); err != nil {
					return err
				}
				if focus := focusedOutput(state); focus != "" {
					if err := emit(wm.Frame{Kind: wm.FrameFocus, FocusedOutput: focus}); err != nil {
						return err
					}
				}
			}
		case "workspaces":
			if json.Unmarshal(ev.Data, &state.Workspaces) == nil {
				if err := emit(wm.Frame{Kind: wm.FrameWorkspaces, Workspaces: workspacesOf(state)}); err != nil {
					return err
				}
				if focus := focusedOutput(state); focus != "" {
					if err := emit(wm.Frame{Kind: wm.FrameFocus, FocusedOutput: focus}); err != nil {
						return err
					}
				}
				// A workspace switch changes each output's active workspace.
				// Refresh them only once the output set is known, or a
				// workspace-first stream would publish an empty frame that tells
				// consumers all outputs disappeared.
				if haveOutputs {
					if err := emit(wm.Frame{Kind: wm.FrameOutputs, Outputs: outputsOf(state, false)}); err != nil {
						return err
					}
				}
			}
		case "windows":
			if json.Unmarshal(ev.Data, &state.Windows) == nil {
				if err := emit(wm.Frame{Kind: wm.FrameWindows, Windows: windowsOf(state)}); err != nil {
					return err
				}
			}
		case "keyboard_layout":
			if err := emitKeyboardFrame(emit); err != nil {
				return err
			}
		case "overview":
			var o struct {
				Open bool `json:"open"`
			}
			if json.Unmarshal(ev.Data, &o) == nil {
				if err := emit(wm.Frame{Kind: wm.FrameOverview, OverviewOpen: o.Open}); err != nil {
					return err
				}
			}
		}
	}
}

// emitKeyboardFrame reports the loaded layouts and the active one so the bar
// can show its layout indicator. Umbriel's keyboard_layout IPC carries both.
func emitKeyboardFrame(emit func(wm.Frame) error) error {
	raw, err := query("keyboard-layouts")
	if err != nil {
		return nil // a missing layout query must not kill the watch stream
	}
	var info struct {
		CurrentIndex int      `json:"current_index"`
		Names        []string `json:"names"`
	}
	if json.Unmarshal(raw, &info) != nil || len(info.Names) == 0 {
		return nil
	}
	current := ""
	if info.CurrentIndex >= 0 && info.CurrentIndex < len(info.Names) {
		current = info.Names[info.CurrentIndex]
	}
	return emit(wm.Frame{Kind: wm.FrameKeyboard, KeyboardLayout: current, KeyboardLayouts: info.Names})
}

// emit writes one frame. A failed write or flush means the consumer went away,
// so return the error and let runWatch stop reading compositor events instead
// of spinning on a pipe nobody reads.
func emit(f wm.Frame) error {
	if err := json.NewEncoder(stdout).Encode(f); err != nil {
		return err
	}
	return stdout.Flush()
}
