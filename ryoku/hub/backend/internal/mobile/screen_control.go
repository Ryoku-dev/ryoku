package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// The local control socket is owned by the bridge, inside its private state directory.
func (s Service) screenCommand(op, id string) (*screenSession, error) {
	conn, err := net.DialTimeout("unix", filepath.Join(s.Dir, "screen.sock"), time.Second)
	if err != nil {
		return nil, errors.New("Start Ryoku Hub sharing to choose a display.")
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
	if err := json.NewEncoder(conn).Encode([2]string{op, id}); err != nil {
		return nil, err
	}
	var reply screenReply
	if err := json.NewDecoder(io.LimitReader(conn, 4096)).Decode(&reply); err != nil {
		return nil, err
	}
	if reply.Error != "" {
		return nil, errors.New(reply.Error)
	}
	return reply.Session, nil
}

type screenReply struct {
	Session *screenSession
	Error   string
}

func (b *screenBridge) listen() (net.Listener, error) {
	path := filepath.Join(b.Dir, "screen.sock")
	if stat, err := os.Lstat(path); err == nil && stat.Mode()&os.ModeSocket != 0 {
		_ = os.Remove(path)
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go b.control(conn)
		}
	}()
	return listener, nil
}

func (b *screenBridge) control(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
	var cmd [2]string
	if json.NewDecoder(io.LimitReader(conn, 128)).Decode(&cmd) != nil {
		return
	}
	var reply screenReply
	switch op, id := cmd[0], cmd[1]; {
	case op == "status":
	case op == "stop" && validID(id):
		b.stop(id)
	case (op == "choose" || op == "invite") && validID(id):
		st, err := b.read()
		if err != nil || st.Keys[id] == "" {
			reply.Error = "Choose a paired phone."
		} else if !b.unlocked(context.Background()) {
			reply.Error = "Unlock your desktop first."
		} else if op == "invite" {
			if !st.forPhone(id).Mirror {
				reply.Error = "Allow Mirror phone for this device first."
			} else if _, err := exec.LookPath("mpv"); err != nil {
				reply.Error = "Install mpv to show this phone."
			} else if _, err := b.phoneSession(id, false); err != nil {
				reply.Error = err.Error()
			}
		} else if !st.Screen {
			reply.Error = "Turn on Share desktop first."
		} else if _, err := exec.LookPath("ryoku-hub-stream"); err != nil {
			reply.Error = "Install the Ryoku Hub desktop streaming helper first."
		} else if _, err := b.begin(id, nil); err != nil {
			reply.Error = err.Error()
		}
	default:
		reply.Error = "Choose a paired phone."
	}
	reply.Session = b.status()
	_ = json.NewEncoder(conn).Encode(reply)
}
