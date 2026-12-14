package mobile

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

const usage = "mobile serve [--listen ADDRESS] | status | pair [--host IPv4] | cancel | revoke ID | allow clipboard|files|controls on|off | send PATH [ID]"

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
		address := "0.0.0.0:47618"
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
		result = struct {
			permissions
			Running bool     `json:"running"`
			Name    string   `json:"name"`
			Devices []device `json:"devices"`
			Pairing bool     `json:"pairing"`
		}{st.permissions, running, hostname(), st.Devices, running && st.pending()}
	case args[0] == "pair" && (len(args) == 1 || len(args) == 3 && args[1] == "--host"):
		host := localHost()
		if len(args) == 3 {
			host = args[2]
		}
		ip := net.ParseIP(host)
		if ip.To4() == nil || ip.IsUnspecified() || ip.IsMulticast() {
			return errors.New("connect to a local network to pair")
		}
		err = s.change(func(st *state) error {
			if st.Port == 0 || !s.running() {
				return errors.New("start Ryoku Hub sharing to pair")
			}
			code := secret()
			st.Invite, st.Expires = hash(code), time.Now().Add(2*time.Minute).Unix()
			q := url.Values{"host": {ip.To4().String()}, "port": {strconv.Itoa(st.Port)}, "pin": {st.Pin}, "code": {code}}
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
			case "controls":
				st.Controls = on
			default:
				return errors.New(usage)
			}
			return nil
		})
	case args[0] == "revoke" && len(args) == 2:
		err = s.revoke(args[1])
	case args[0] == "send" && (len(args) == 2 || len(args) == 3):
		st, err := s.read()
		if err != nil {
			return err
		}
		if !st.Files {
			return errors.New("file sharing is off")
		}
		id := ""
		if len(args) == 3 {
			id = args[2]
		} else if len(st.Devices) == 1 {
			id = st.Devices[0].ID
		}
		if !validID(id) || st.Keys[id] == "" {
			return errors.New("choose a paired phone")
		}
		item, err := s.stage(id, args[1])
		if err != nil {
			return err
		}
		result = item
	default:
		return errors.New(usage)
	}
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(result)
}

func localHost() string {
	interfaces, _ := net.Interfaces()
	var fallback string
	for _, nic := range interfaces {
		if nic.Flags&net.FlagUp == 0 || nic.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := nic.Addrs()
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok || n.IP.To4() == nil || !n.IP.IsGlobalUnicast() {
				continue
			}
			address := n.IP.String()
			if strings.HasPrefix(nic.Name, "wl") || strings.HasPrefix(nic.Name, "en") || strings.HasPrefix(nic.Name, "eth") {
				return address
			}
			if fallback == "" {
				fallback = address
			}
		}
	}
	return fallback
}

func (s Service) revoke(id string) error {
	err := s.change(func(st *state) error {
		if _, ok := st.Keys[id]; !ok || !validID(id) {
			return errors.New("phone not found")
		}
		delete(st.Keys, id)
		st.Devices = slices.DeleteFunc(st.Devices, func(d device) bool { return d.ID == id })
		return nil
	})
	if err != nil {
		return err
	}
	return os.RemoveAll(s.outbox(id))
}
