package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

const usage = "mobile serve [--listen ADDRESS] | status [--kit] | screen choose|invite|stop ID | reveal RECEIPT | clear ID | pair [--host IPv4 | --qr IPv4] | cancel [INVITE] | revoke ID | allow clipboard|files|controls|preview|music|binder|input|screen|downloads|bots|updates on|off | allow mirror|ryoni|reviews|ryoniLocked|lockedControls on|off ID | update PATH | mirror status|devices|open|pair|connect|start | withdraw ID FILE | send PATH [ID] | capture DIR [ID] | tune [ID]"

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
	case args[0] == "screen" && len(args) == 3 && (args[1] == "choose" || args[1] == "invite" || args[1] == "stop"):
		_, err = s.screenCommand(args[1], args[2])
	case args[0] == "mirror":
		return s.mirrorCommand(args[1:], out)
	case args[0] == "update" && len(args) == 2:
		err = s.stageAPK(args[1])
	case args[0] == "serve" && (len(args) == 1 || len(args) == 3 && args[1] == "--listen"):
		address := ""
		if len(args) == 3 {
			address = args[2]
		}
		return s.serve(address)
	case args[0] == "status" && (len(args) == 1 || len(args) == 2 && args[1] == "--kit"):
		st, err := s.read()
		if err != nil {
			return err
		}
		running := st.Port > 0 && s.running()
		if !running {
			st.Networks = []networkAddress{}
		} else {
			for i := range st.Devices {
				s.presence(&st.Devices[i])
			}
		}
		var kit *kitStatus
		if len(args) == 2 {
			kit = s.kitStatus(st, running)
			if running && st.Loopback {
				st.Networks = []networkAddress{{Kind: "emulator", Host: "10.0.2.2"}}
			}
		}
		result = struct {
			*kitStatus
			Networks []networkAddress `json:"networks"`
			permissions
			Running bool     `json:"running"`
			Name    string   `json:"name"`
			Devices []device `json:"devices"`
			Pairing bool     `json:"pairing"`
		}{kit, st.Networks, st.permissions, running, hostname(), st.Devices, running && st.pending()}
	case args[0] == "reveal" && len(args) == 2:
		result, err = s.reveal(args[1])
	case args[0] == "withdraw" && len(args) == 3:
		st, err := s.read()
		if err != nil {
			return err
		}
		if !validID(args[1]) || st.Keys[args[1]] == "" {
			return errors.New("choose a paired phone")
		}
		items := s.pending(st, args[1])
		idx := slices.IndexFunc(items, func(item transfer) bool { return item.ID == args[2] })
		if idx == -1 {
			return errors.New("this file is no longer waiting")
		}
		if err := s.withdraw(args[1], items[idx]); err != nil {
			return err
		}
	case args[0] == "clear" && len(args) == 2:
		err = s.change(func(st *state) error {
			if !validID(args[1]) || st.Keys[args[1]] == "" {
				return errors.New("choose a paired phone")
			}
			st.forgetReceipts(args[1])
			return nil
		})
	case args[0] == "pair" && (len(args) == 1 || len(args) == 3 && (args[1] == "--host" || args[1] == "--qr")):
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
			uri := "ryokuhub://pair?" + q.Encode()
			link := map[string]any{"expires": st.Expires, "invite": st.inviteID()}
			if len(args) == 3 && args[1] == "--qr" {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, "qrencode", "-l", "M", "-s", "6", "-m", "4", "-o", "-")
				cmd.Stdin = strings.NewReader(uri)
				png, err := s.Output(cmd, 256<<10)
				if err != nil || len(png) == 0 {
					return errors.New("could not create a QR code with qrencode")
				}
				link["png"] = png
			} else {
				link["uri"] = uri
			}
			result = link
			return nil
		})
	case args[0] == "cancel" && (len(args) == 1 || len(args) == 2):
		err = s.change(func(st *state) error {
			if len(args) == 1 || args[1] == st.inviteID() {
				st.Invite, st.Expires = "", 0
			}
			return nil
		})
	case args[0] == "allow" && len(args) == 4 && (args[2] == "on" || args[2] == "off"):
		err = s.change(func(st *state) error {
			for i := range st.Devices {
				d := &st.Devices[i]
				if d.ID != args[3] || st.Keys[d.ID] == "" {
					continue
				}
				on := args[2] == "on"
				switch args[1] {
				case "mirror":
					d.Mirror = on
				case "lockedControls":
					if on && (!st.Controls || !s.unlocked(context.Background())) {
						return errors.New("unlock the desktop and enable Desktop controls first")
					}
					d.LockedControls = on
				case "ryoni":
					d.Ryoni = on
					if !on {
						d.Reviews = false
						d.RyoniLocked = false
					}
				case "ryoniLocked":
					if on && (!d.Ryoni || !s.unlocked(context.Background())) {
						return errors.New("unlock the desktop and enable Ryoni for this phone first")
					}
					d.RyoniLocked = on
				case "reviews":
					if on && !d.Ryoni {
						return errors.New("enable Ryoni for this phone first")
					}
					d.Reviews = on
				default:
					return errors.New(usage)
				}
				return nil
			}
			return errors.New("choose a paired phone")
		})
	case args[0] == "allow" && len(args) == 3 && (args[2] == "on" || args[2] == "off"):
		err = s.change(func(st *state) error {
			on := args[2] == "on"
			switch args[1] {
			case "binder":
				st.Binder = on
			case "screen":
				st.Screen = on
			case "input":
				st.Input = on
			case "downloads":
				st.Downloads = on
			case "bots":
				st.Bots = on
			case "updates":
				st.Updates = on
			case "music":
				st.Music = on
			case "clipboard":
				st.Clipboard = on
				if !on {
					st.Latest = nil
				}
			case "files":
				st.Files = on
				if !on {
					st.Captures = nil
				}
			case "preview":
				st.Preview = on
			case "controls":
				st.Controls = on
				if !on {
					for i := range st.Devices {
						st.Devices[i].LockedControls = false
					}
				}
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
		st.forgetReceipts(id)
		delete(st.Keys, id)
		delete(st.Desk, id)
		delete(st.Captures, id)
		delete(st.Tunes, id)
		delete(st.DownloadJobs, id)
		st.Devices = slices.DeleteFunc(st.Devices, func(d device) bool { return d.ID == id })
		return nil
	})
	if err != nil {
		return err
	}
	_ = os.Remove(s.sessionPath(id))
	_ = os.Remove(s.phonePath(id))
	s.dropRequests(id)
	return os.RemoveAll(s.outbox(id))
}
