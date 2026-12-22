package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

// While a surface that takes a password is up, agents must not type or click:
// the compositor still names the window behind it as focused, so nobody else
// can tell. A file per surface says so to `ryoku agent`, which checks it before
// and during all input. It holds this daemon's pid, so one left by a crash
// counts for nothing.

func secureDir() string {
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if runtime == "" {
		return ""
	}
	return filepath.Join(runtime, "ryoku-agent")
}

// secureLinger covers the moment a card still has the keys while it closes.
var (
	secureLinger = time.Second
	secureMu     sync.Mutex
	secureTurns  = map[string]int{}
)

func secureSurface(name string, up bool) {
	dir := secureDir()
	if dir == "" {
		return
	}
	path := filepath.Join(dir, "secure-"+name)
	secureMu.Lock()
	defer secureMu.Unlock()
	secureTurns[name]++
	turn := secureTurns[name]
	if !up {
		time.AfterFunc(secureLinger, func() {
			secureMu.Lock()
			defer secureMu.Unlock()
			if secureTurns[name] == turn {
				_ = os.Remove(path)
			}
		})
		return
	}
	err := os.MkdirAll(dir, 0o700)
	if err == nil {
		err = os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())), 0o600)
	}
	if err != nil {
		log.Printf("ryoku-shell: agents are not held back from the %s prompt: %v", name, err)
	}
}

// startSecure lets the shell's own password fields, such as Wi-Fi's, say when
// they have the keyboard, and its power menu and questions too: Enter there
// shuts down, whatever window the compositor still calls focused.
func (d *daemon) startSecure() {
	left, _ := filepath.Glob(filepath.Join(secureDir(), "secure-*"))
	for _, path := range left {
		_ = os.Remove(path)
	}
	held := map[string]*time.Timer{}
	for _, name := range []string{"field", "question"} {
		held[name] = time.AfterFunc(time.Hour, func() { secureSurface(name, false) })
		held[name].Stop()
	}
	d.registerCall("agent.secure", func(raw json.RawMessage) (any, error) {
		var p struct {
			On       bool `json:"on"`
			Question bool `json:"question"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, err
		}
		name := "field"
		if p.Question {
			name = "question"
		}
		held[name].Stop()
		secureSurface(name, p.On)
		if p.On {
			// a shell that is restarted never says off, and a question can stand for long
			held[name].Reset(map[string]time.Duration{"field": 10 * time.Minute, "question": time.Hour}[name])
		}
		return map[string]any{"ok": true}, nil
	})
}
