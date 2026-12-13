package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"slices"
	"sync"

	"github.com/godbus/dbus/v5"
)

const (
	avrcpPath   dbus.ObjectPath = "/org/ryoku/AvrcpStatus"
	avrcpPlayer                 = "org.mpris.MediaPlayer2.Player"
	bluezMedia                  = "org.bluez.Media1"
)

// Headsets can choose Play or Pause from the status BlueZ reports. Leave
// media keys with ryoku-media and publish only the shell's playback state.
type avrcpStatus struct {
	mu         sync.Mutex
	status     string
	emit       func(string) error
	register   func(dbus.ObjectPath, map[string]dbus.Variant) error
	registered map[dbus.ObjectPath]bool // owned by the BlueZ event loop
}

func (d *daemon) startAVRCP(conn *dbus.Conn) *avrcpStatus {
	player := &avrcpStatus{
		status: "Stopped",
		emit: func(status string) error {
			return conn.Emit(avrcpPath, propertiesInterface+".PropertiesChanged", avrcpPlayer,
				map[string]dbus.Variant{"PlaybackStatus": dbus.MakeVariant(status)}, []string{})
		},
		register: func(adapter dbus.ObjectPath, properties map[string]dbus.Variant) error {
			ctx, cancel := context.WithTimeout(context.Background(), bluezCallTimeout)
			defer cancel()
			return conn.Object(bluezBusName, adapter).CallWithContext(ctx, bluezMedia+".RegisterPlayer", dbus.FlagNoAutoStart, avrcpPath, properties).Err
		},
	}
	if err := conn.Export(player, avrcpPath, propertiesInterface); err != nil {
		log.Printf("ryoku-shell: cannot export headset playback status: %v", err)
		return nil
	}
	d.registerCall("bluetooth.playback", player.update)
	return player
}

func (p *avrcpStatus) update(raw json.RawMessage) (any, error) {
	var args struct{ Status string }
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	switch args.Status {
	case "Playing", "Paused", "Stopped":
	default:
		return nil, fmt.Errorf("invalid playback status")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.status == args.Status {
		return nil, nil
	}
	if err := p.emit(args.Status); err != nil {
		return nil, err
	}
	p.status = args.Status
	return nil, nil
}

func (p *avrcpStatus) GetAll(iface string) (map[string]dbus.Variant, *dbus.Error) {
	if iface != avrcpPlayer {
		return nil, dbus.NewError("org.freedesktop.DBus.Error.UnknownInterface", []any{iface})
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return map[string]dbus.Variant{
		"PlaybackStatus": dbus.MakeVariant(p.status),
		"Identity":       dbus.MakeVariant("Ryoku"),
		"CanPlay":        dbus.MakeVariant(false),
		"CanPause":       dbus.MakeVariant(false),
		"CanControl":     dbus.MakeVariant(false),
	}, nil
}

func (p *avrcpStatus) Get(iface, name string) (dbus.Variant, *dbus.Error) {
	props, err := p.GetAll(iface)
	if err != nil {
		return dbus.Variant{}, err
	}
	value, ok := props[name]
	if !ok {
		return dbus.Variant{}, dbus.NewError("org.freedesktop.DBus.Error.UnknownProperty", []any{name})
	}
	return value, nil
}

// Removal and reappearance can coalesce into a single refresh on the same
// object path. Forget the registration as soon as its owner disappears.
func (p *avrcpStatus) invalidate(sig *dbus.Signal) {
	switch sig.Name {
	case "org.freedesktop.DBus.NameOwnerChanged":
		if len(sig.Body) >= 1 && sig.Body[0] == bluezBusName {
			clear(p.registered)
		}
	case objectManagerIface + ".InterfacesRemoved":
		if len(sig.Body) < 2 {
			return
		}
		path, _ := sig.Body[0].(dbus.ObjectPath)
		interfaces, _ := sig.Body[1].([]string)
		if slices.Contains(interfaces, bluezMedia) || slices.Contains(interfaces, bluezAdapterIface) {
			delete(p.registered, path)
		}
	}
}

func (p *avrcpStatus) syncAdapters(objects bluezObjects) {
	if p.registered == nil {
		p.registered = make(map[dbus.ObjectPath]bool)
	}
	for path := range p.registered {
		if _, ok := objects[path][bluezMedia]; !ok {
			delete(p.registered, path)
		}
	}
	for path, interfaces := range objects {
		if _, ok := interfaces[bluezMedia]; !ok || p.registered[path] {
			continue
		}
		props, _ := p.GetAll(avrcpPlayer)
		if err := p.register(path, props); err != nil {
			log.Printf("ryoku-shell: cannot register headset status on %s: %v", path, err)
			continue
		}
		p.registered[path] = true
	}
}
