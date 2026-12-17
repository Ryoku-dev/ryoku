package main

import (
	"encoding/json"
	"fmt"

	wm "ryoku-wm"
)

type uOutput struct {
	Name        string `json:"name"`
	LogicalSize struct {
		Width  int `json:"width"`
		Height int `json:"height"`
	} `json:"logical_size"`
	Position struct {
		X int `json:"x"`
		Y int `json:"y"`
	} `json:"position"`
	Scale           float64 `json:"scale"`
	Focused         bool    `json:"focused"`
	ActiveWorkspace string  `json:"active_workspace"`
	Enabled         bool    `json:"enabled"`
	Transform       string  `json:"transform"`
	VRR             *bool   `json:"adaptive_sync"`
	// EDID identity and physical size. Without them doctor reads every
	// external output as a phantom, since an empty EDID and a zero size are
	// exactly what a ghost connector reports.
	Make     string `json:"make"`
	Model    string `json:"model"`
	Physical struct {
		Width  int `json:"width"`
		Height int `json:"height"`
	} `json:"physical_size"`
	Modes []struct {
		Width      int  `json:"width"`
		Height     int  `json:"height"`
		RefreshMHz int  `json:"refresh_mhz"`
		Current    bool `json:"current"`
	} `json:"modes"`
}

type uWorkspace struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Output      string `json:"output"`
	Index       int    `json:"index"`
	Active      bool   `json:"active"`
	WindowCount int    `json:"window_count"`
	// Layout is the effective layout in effect (a runtime layout override
	// already applied), which is what the bar's layout menu reads back.
	Layout string `json:"layout"`
}

type uWindow struct {
	ID        string `json:"id"`
	AppID     string `json:"app_id"`
	Title     string `json:"title"`
	Workspace string `json:"workspace"`
	Output    string `json:"output"`
	Pid       int    `json:"pid"`
	X         int    `json:"x"`
	Y         int    `json:"y"`
	W         int    `json:"w"`
	H         int    `json:"h"`
	Floating  bool   `json:"floating"`
	// Focused is the window holding the keyboard: Umbriel's "active". Its
	// "focused" is each workspace's remembered window, true on several at once.
	Focused bool `json:"active"`
}

type uState struct {
	Outputs    []uOutput    `json:"outputs"`
	Workspaces []uWorkspace `json:"workspaces"`
	Windows    []uWindow    `json:"windows"`
}

// outputsOf renders the output list. full adds rotation, VRR and the physical
// modes the display editor sizes tiles from; a watch frame leaves them out, as
// the seam requires, so a frame never carries editor detail a consumer would
// then treat as a full read.
func outputsOf(s uState, full bool) []wm.Output {
	out := make([]wm.Output, 0, len(s.Outputs))
	for _, o := range s.Outputs {
		v := wm.Output{
			Name: o.Name, Width: o.LogicalSize.Width, Height: o.LogicalSize.Height,
			Scale: o.Scale, Focused: o.Focused, ActiveWorkspace: o.ActiveWorkspace,
			X: o.Position.X, Y: o.Position.Y, Disabled: !o.Enabled,
			Make: o.Make, Model: o.Model, PhysicalWidth: o.Physical.Width,
		}
		// A workspaces event is newer than the last outputs event.
		for _, w := range s.Workspaces {
			if w.Active && w.Output == o.Name {
				v.ActiveWorkspace = w.ID
			}
		}
		if !full {
			out = append(out, v)
			continue
		}
		v.Transform = transformOf(o.Transform)
		if o.VRR != nil {
			v.VRR = *o.VRR
		}
		for _, m := range o.Modes {
			mode := fmt.Sprintf("%dx%d", m.Width, m.Height)
			if m.RefreshMHz > 0 {
				mode += fmt.Sprintf("@%g", float64(m.RefreshMHz)/1000)
			}
			v.Modes = append(v.Modes, mode)
			if m.Current {
				v.Mode = mode
			}
		}
		out = append(out, v)
	}
	return out
}

func transformOf(name string) int {
	switch name {
	case "90":
		return 1
	case "180":
		return 2
	case "270":
		return 3
	default:
		return 0
	}
}

func workspacesOf(s uState) []wm.Workspace {
	out := make([]wm.Workspace, 0, len(s.Workspaces))
	for _, w := range s.Workspaces {
		out = append(out, wm.Workspace{
			ID: w.ID, Name: w.Name, Output: w.Output, Index: w.Index,
			Active: w.Active, Windows: w.WindowCount, Layout: w.Layout,
		})
	}
	return out
}

func windowsOf(s uState) []wm.Window {
	out := make([]wm.Window, 0, len(s.Windows))
	for i, w := range s.Windows {
		// Umbriel keeps no focus history, so only the focused window may read
		// as most recent (0); the rest keep the compositor's list order.
		order := i + 1
		if w.Focused {
			order = 0
		}
		out = append(out, wm.Window{
			ID: w.ID, AppID: w.AppID, Title: w.Title, Workspace: w.Workspace,
			Output: w.Output, Pid: w.Pid, X: w.X, Y: w.Y, Width: w.W, Height: w.H,
			Floating: w.Floating, FocusOrder: order,
			// Umbriel reports every window's place; one without a size has none.
			Placed: w.W > 0 && w.H > 0,
		})
	}
	return out
}

func focusedOutput(s uState) string {
	for _, o := range s.Outputs {
		if o.Focused {
			return o.Name
		}
	}
	return ""
}

func queryState() (uState, error) {
	var s uState
	for _, family := range []string{"outputs", "workspaces", "windows"} {
		raw, err := query(family)
		if err != nil {
			return s, err
		}
		switch family {
		case "outputs":
			err = json.Unmarshal(raw, &s.Outputs)
		case "workspaces":
			err = json.Unmarshal(raw, &s.Workspaces)
		case "windows":
			err = json.Unmarshal(raw, &s.Windows)
		}
		if err != nil {
			return s, err
		}
	}
	return s, nil
}

func runState() error {
	s, err := queryState()
	if err != nil {
		return err
	}
	return json.NewEncoder(stdout).Encode(wm.Snapshot{
		FocusedOutput: focusedOutput(s), Outputs: outputsOf(s, true),
		Workspaces: workspacesOf(s), Windows: windowsOf(s),
	})
}
