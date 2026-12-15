package mobile

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

type phoneStatus struct {
	At       int64
	Battery  int
	Charging bool
	LAN      string `json:",omitempty"`
}

func (s Service) phonePath(id string) string {
	return filepath.Join(s.Dir, "phone-"+id)
}

func (s Service) phoneStatus(id string) phoneStatus {
	data, err := os.ReadFile(s.phonePath(id))
	var p phoneStatus
	if err != nil || json.Unmarshal(data, &p) != nil {
		return phoneStatus{Battery: -1}
	}
	return p
}

// An event subscription stays open for eight seconds. A foreground phone
// only polling status also counts, even between requests.
func (s Service) touchPhone(id string, r *http.Request) {
	level, err := strconv.Atoi(r.Header.Get("X-Ryoku-Battery"))
	if err != nil || level < 0 || level > 100 {
		level = -1
	}
	now := time.Now().Unix()
	charging := level >= 0 && r.Header.Get("X-Ryoku-Charging") == "1"
	lan := mirrorLAN(r.RemoteAddr)
	old := s.phoneStatus(id)
	if old.At <= now && now-old.At < 10 && old.Battery == level && old.Charging == charging && old.LAN == lan {
		return
	}
	data, _ := json.Marshal(phoneStatus{At: now, Battery: level, Charging: charging, LAN: lan})
	_ = s.Write(s.phonePath(id), data, 0600)
}

func (s Service) presence(d *device) {
	if !validID(d.ID) {
		return
	}
	p := s.phoneStatus(d.ID)
	age := time.Now().Unix() - p.At
	d.Active = age >= 0 && age < 22 || s.connected(d.ID)
	if d.Active && p.Battery >= 0 {
		d.Battery, d.Charging = &p.Battery, p.Charging
	}
}
