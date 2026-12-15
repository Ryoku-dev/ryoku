package mobile

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

//go:embed desk_apps.py
var deskApps string

type deskItem struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Custom bool   `json:"custom,omitempty"`
	Icon   string `json:"icon,omitempty"`
}

type deskCommand struct {
	deskItem
	Command string `json:"command"`
}

type deskBridge struct {
	Service
	prompt sync.Mutex
}

func (s Service) deskApps(ctx context.Context, icons bool) ([]deskItem, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "-I", "-c", deskApps)
	if icons {
		cmd.Args = append(cmd.Args, "--icons")
	}
	data, err := s.Output(cmd, 1536<<10)
	if err != nil {
		return nil, err
	}
	var apps []deskItem
	if err = json.Unmarshal(data, &apps); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(apps, func(a deskItem) bool {
		return !strings.HasSuffix(a.ID, ".desktop") || strings.HasPrefix(a.ID, "-") || strings.ContainsAny(a.ID, "/\\\x00\n") || a.Name == ""
	}), nil
}

func (s *deskBridge) list(w http.ResponseWriter, r *http.Request, st state, id string) {
	apps, err := s.deskApps(r.Context(), true)
	if err != nil {
		fail(w, 503, "Couldn’t read installed apps")
		return
	}
	for _, cmd := range st.Desk[id] {
		apps = append(apps, cmd.deskItem)
	}
	send(w, 200, map[string]any{"items": apps})
}

func (s *deskBridge) open(w http.ResponseWriter, r *http.Request, st state, id string) {
	var req struct{ ID string }
	if !decode(w, r, 512, &req) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var launch *exec.Cmd
	if validID(req.ID) {
		for _, item := range st.Desk[id] {
			if item.ID == req.ID {
				launch = exec.CommandContext(ctx, "systemd-run", "--user", "--quiet", "--collect", "--", "/bin/sh", "-c", item.Command)
				break
			}
		}
	} else if apps, err := s.deskApps(ctx, false); err == nil && slices.ContainsFunc(apps, func(app deskItem) bool { return req.ID == app.ID }) {
		launch = exec.CommandContext(ctx, "gtk-launch", req.ID)
	}
	if launch == nil {
		fail(w, 404, "Refresh your desktop apps")
		return
	}
	if !s.stillAllowed(r, controls) {
		fail(w, 403, "Desktop controls unavailable")
		return
	}
	if launch.Run() != nil {
		fail(w, 503, "Couldn’t start that shortcut")
		return
	}
	send(w, 200, struct{}{})
}

func deskText(text string, max int) bool {
	return strings.TrimSpace(text) != "" && len(text) <= max && strings.IndexFunc(text, func(r rune) bool { return !unicode.IsPrint(r) }) < 0
}

func (s *deskBridge) create(w http.ResponseWriter, r *http.Request, st state, id string) {
	var proposal struct{ Name, Command string }
	if !decode(w, r, 2048, &proposal) {
		return
	}
	if !deskText(proposal.Name, 96) || !deskText(proposal.Command, 512) {
		fail(w, 400, "Give the command a name and use a single line")
		return
	}
	if len(st.Desk[id]) >= 32 || !s.prompt.TryLock() {
		fail(w, 409, "Finish the open request or remove an old shortcut")
		return
	}
	defer s.prompt.Unlock()
	var phone string
	for _, d := range st.Devices {
		if d.ID == id {
			phone = strconv.Quote(d.Name)
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	prompt := "Allow " + phone + " to run this command while your desktop is unlocked?\n\n" + proposal.Name + "\n\n" + proposal.Command + "\n\nOnly approve commands you understand. This saves the shortcut without running it."
	if exec.CommandContext(ctx, "zenity", "--question", "--title=Ryoku Hub · Desk shortcut", "--width=520", "--no-markup", "--default-cancel", "--ok-label=Save shortcut", "--cancel-label=Decline", "--text="+prompt).Run() != nil {
		fail(w, 409, "Shortcut not approved on the computer")
		return
	}
	item := deskItem{ID: newID(), Name: proposal.Name, Custom: true}
	if err := s.change(func(now *state) error {
		if ctx.Err() != nil || now.authorized(r) != id || !now.Controls || !s.unlocked(ctx) {
			return os.ErrPermission
		}
		if now.Desk == nil {
			now.Desk = make(map[string][]deskCommand)
		}
		now.Desk[id] = append(now.Desk[id], deskCommand{item, proposal.Command})
		return nil
	}); err != nil {
		fail(w, 409, "Couldn’t save the shortcut")
		return
	}
	send(w, 200, item)
}

func (s *deskBridge) remove(w http.ResponseWriter, r *http.Request, _ state, id string) {
	err := s.change(func(now *state) error {
		if now.authorized(r) != id || !now.Controls || !s.unlocked(r.Context()) {
			return os.ErrPermission
		}
		for i, item := range now.Desk[id] {
			if item.ID == r.PathValue("id") {
				now.Desk[id] = slices.Delete(now.Desk[id], i, i+1)
				return nil
			}
		}
		return os.ErrNotExist
	})
	if errors.Is(err, os.ErrNotExist) {
		fail(w, 404, "Shortcut not found")
		return
	}
	if err != nil {
		fail(w, 409, "Couldn’t remove the shortcut")
		return
	}
	send(w, 200, struct{}{})
}
