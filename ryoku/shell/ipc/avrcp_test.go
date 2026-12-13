package main

import (
	"encoding/json"
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestAVRCPStatusAndReconnect(t *testing.T) {
	const adapter dbus.ObjectPath = "/org/bluez/hci0"
	objects := bluezObjects{adapter: {bluezMedia: {}}}
	var announcements []string
	var registrations []string
	p := &avrcpStatus{status: "Stopped", emit: func(status string) error {
		announcements = append(announcements, status)
		return nil
	}, register: func(path dbus.ObjectPath, props map[string]dbus.Variant) error {
		if path != adapter {
			t.Fatalf("unexpected path %s", path)
		}
		for _, key := range []string{"CanPlay", "CanPause", "CanControl"} {
			if props[key].Value() != false {
				t.Fatalf("player took control %s", key)
			}
		}
		registrations = append(registrations, props["PlaybackStatus"].Value().(string))
		return nil
	}}
	for _, status := range []string{"Playing", "Playing"} {
		body, _ := json.Marshal(map[string]string{"status": status})
		if _, err := p.update(body); err != nil {
			t.Fatal(err)
		}
	}
	p.syncAdapters(objects)
	p.syncAdapters(objects)
	p.invalidate(&dbus.Signal{Name: objectManagerIface + ".InterfacesRemoved", Body: []any{adapter, []string{bluezMedia}}})
	p.syncAdapters(objects)
	if _, err := p.update(json.RawMessage(`{"status":"Paused"}`)); err != nil {
		t.Fatal(err)
	}
	p.invalidate(ownerChanged(bluezBusName, ":1.42"))
	p.syncAdapters(objects)
	if len(announcements) != 2 || announcements[0] != "Playing" || announcements[1] != "Paused" {
		t.Fatalf("announcements: %v", announcements)
	}
	if len(registrations) != 3 || registrations[0] != "Playing" || registrations[1] != "Playing" || registrations[2] != "Paused" {
		t.Fatalf("registrations: %v", registrations)
	}
	if _, err := p.update(json.RawMessage(`{"status":"garbage"}`)); err == nil {
		t.Fatal("invalid status accepted")
	}
	if value, err := p.Get(avrcpPlayer, "PlaybackStatus"); err != nil || value.Value() != "Paused" {
		t.Fatalf("bad readback: %v %v", value, err)
	}
}
