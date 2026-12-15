package mobile

import (
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"slices"
	"strconv"
	"time"
)

const usage = "mobile serve [--listen ADDRESS] | status | pair [--host IPv4] | cancel | revoke ID | allow clipboard|files|controls|preview on|off | send PATH [ID] | capture DIR [ID] | tune [ID]"

func (s Service) Run(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	if err := os.MkdirAll(s.Dir, 0700); err != nil {
		return err
	}
	dir, err := os.Lstat(s.Dir)
	if err != nil {
		return err
	}
	if !dir.IsDir() || dir.Mode().Perm()&0077 != 0 {
		return errors.New("mobile state directory must be private")
	}
	var result any = struct{}{}
	switch {
	case args[0] == "serve" && (len(args) == 1 || len(args) == 3 && args[1] == "--listen"):
		address := ""
		if len(args) == 3 {
			address = args[2]
		}
		return s.serve(address)
	case args[0] == "status" && len(args) == 1:
		st, err := s.read()
		if err != nil {
			return err
		}
		running := st.Port > 0 && s.running()
		if !running {
			st.Networks = []networkAddress{}
		} else {
			for i, phone := range st.Devices {
				st.Devices[i].Active = s.connected(phone.ID)
			}
		}
		result = struct {
			Networks []networkAddress `json:"networks"`
			permissions
			Running bool     `json:"running"`
			Name    string   `json:"name"`
			Devices []device `json:"devices"`
			Pairing bool     `json:"pairing"`
		}{st.Networks, st.permissions, running, hostname(), st.Devices, running && st.pending()}
	case args[0] == "pair" && (len(args) == 1 || len(args) == 3 && args[1] == "--host"):
		host := ""
		if len(args) == 3 {
			host = args[2]
		}
		err = s.change(func(st *state) error {
			if st.Port == 0 || !s.running() {
				return errors.New("start Ryoku Hub sharing to pair")
			}
			if host == "" && len(st.Networks) > 0 {
				host = st.Networks[0].Host
			}
			if !(st.Loopback && (host == "10.0.2.2" || host == "127.0.0.1")) &&
				!slices.ContainsFunc(st.Networks, func(n networkAddress) bool { return n.Host == host }) {
				return errors.New("choose an active local network or Tailscale address")
			}
			code := secret()
			st.Invite, st.Expires = hash(code), time.Now().Add(2*time.Minute).Unix()
			q := url.Values{"host": {host}, "port": {strconv.Itoa(st.Port)}, "pin": {st.Pin}, "code": {code}}
			result = map[string]any{"uri": "ryokuhub://pair?" + q.Encode(), "expires": st.Expires}
			return nil
		})
	case args[0] == "cancel" && len(args) == 1:
		err = s.change(func(st *state) error { st.Invite, st.Expires = "", 0; return nil })
	case args[0] == "allow" && len(args) == 3 && (args[2] == "on" || args[2] == "off"):
		err = s.change(func(st *state) error {
			on := args[2] == "on"
			switch args[1] {
			case "clipboard":
				st.Clipboard = on
			case "files":
				st.Files = on
				if !on {
					st.Captures = nil
				}
			case "preview":
				st.Preview = on
			case "controls":
				st.Controls = on
			default:
				return errors.New(usage)
			}
			if !st.Files || !st.Controls {
				for id := range st.Tunes {
					s.clearTune(st, id)
				}
			}
			return nil
		})
	case args[0] == "revoke" && len(args) == 2:
		err = s.revoke(args[1])
	case (args[0] == "send" || args[0] == "capture") && (len(args) == 2 || len(args) == 3),
		args[0] == "tune" && (len(args) == 1 || len(args) == 2):
		st, err := s.read()
		if err != nil {
			return err
		}
		if !st.Files {
			return errors.New("file sharing is off")
		}
		id := ""
		if len(args) == 3 || (args[0] == "tune" && len(args) == 2) {
			id = args[len(args)-1]
		} else if len(st.Devices) == 1 {
			id = st.Devices[0].ID
		}
		if !validID(id) || st.Keys[id] == "" {
			return errors.New("choose a paired phone")
		}
		switch args[0] {
		case "tune":
			result, err = s.sendTune(st, id)
		case "capture":
			result, err = s.askPhoto(id, args[1])
		case "send":
			result, err = s.stage(st, id, args[1])
		}
		if err != nil {
			return err
		}
	default:
		return errors.New(usage)
	}
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(result)
}

func (s Service) revoke(id string) error {
	err := s.change(func(st *state) error {
		if _, ok := st.Keys[id]; !ok || !validID(id) {
			return errors.New("phone not found")
		}
		delete(st.Keys, id)
		delete(st.Captures, id)
		delete(st.Tunes, id)
		st.Devices = slices.DeleteFunc(st.Devices, func(d device) bool { return d.ID == id })
		return nil
	})
	if err != nil {
		return err
	}
	_ = os.Remove(s.sessionPath(id))
	return os.RemoveAll(s.outbox(id))
}
