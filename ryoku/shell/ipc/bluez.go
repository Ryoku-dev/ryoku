package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"slices"
	"sort"
	"time"

	"github.com/godbus/dbus/v5"
)

// Quickshell's BlueZ client only attaches when bluetoothd is up as qs starts and never notices it leaving
const (
	bluezBusName       = "org.bluez"
	bluezAdapterIface  = "org.bluez.Adapter1"
	bluezDeviceIface   = "org.bluez.Device1"
	bluezBatteryIface  = "org.bluez.Battery1"
	objectManagerIface = "org.freedesktop.DBus.ObjectManager"
	bluezSettle        = 150 * time.Millisecond
	bluezRetry         = 2 * time.Second
	bluezCallTimeout   = 3 * time.Second
)

type bluezAdapter struct {
	Path    string `json:"path"`
	Name    string `json:"name"`
	Address string `json:"address"`
	Powered bool   `json:"powered"`
}

// A device the shell can show and connect after Quickshell's BlueZ client has
// dropped the adapter. Fields match what BtName and the pages already read.
type bluezDevice struct {
	Address    string `json:"address"`
	Name       string `json:"name"`
	DeviceName string `json:"deviceName"`
	Icon       string `json:"icon"`
	Paired     bool   `json:"paired"`
	Bonded     bool   `json:"bonded"`
	Trusted    bool   `json:"trusted"`
	Blocked    bool   `json:"blocked"`
	Connected  bool   `json:"connected"`
	// 0..1, the same scale BtLink.batteryLevel and the Hub already treat as a
	// fraction. BlueZ Percentage is 0..100, and publishing that raw 1 would
	// read as 100%.
	Battery          float64 `json:"battery"`
	BatteryAvailable bool    `json:"batteryAvailable"`
}

type bluezFrame struct {
	Running  bool           `json:"running"`
	Adapters []bluezAdapter `json:"adapters"`
	Devices  []bluezDevice  `json:"devices,omitempty"`
}

type bluezObjects = map[dbus.ObjectPath]map[string]map[string]dbus.Variant

type bluezEvent int

const (
	bluezIgnore bluezEvent = iota
	bluezRefresh
	bluezGone
)

var bluezFrameFields = []string{"Powered", "Alias", "Address"}

// RSSI and Discovering stay off this list: a scan floods both, and each one
// would be another GetManagedObjects.
var bluezDeviceFields = []string{"Address", "Alias", "Name", "Icon", "Paired", "Bonded", "Trusted", "Blocked", "Connected"}

type bluezState struct {
	player *avrcpStatus
	grid   *volumeGrid
	topic  *stateTopic
	fetch  func() (bluezObjects, error)
	settle time.Duration
	retry  time.Duration
	// whether the last published frame said bluetoothd is running. A refresh that
	// fails while it is true is a timeout or a restart, not evidence the service
	// is gone, so the last frame stands and the read is tried again.
	publishedRunning bool
}

func (d *daemon) startBluez() {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		log.Printf("ryoku-shell: bluetooth topic disabled: %v", err)
		return
	}
	b := &bluezState{
		fetch:  func() (bluezObjects, error) { return fetchBluezObjects(conn) },
		settle: bluezSettle,
		retry:  bluezRetry,
	}
	for _, opts := range [][]dbus.MatchOption{
		{
			dbus.WithMatchSender("org.freedesktop.DBus"),
			dbus.WithMatchInterface("org.freedesktop.DBus"),
			dbus.WithMatchMember("NameOwnerChanged"),
			dbus.WithMatchArg(0, bluezBusName),
		},
		{
			dbus.WithMatchSender(bluezBusName),
			dbus.WithMatchInterface(objectManagerIface),
		},
		{
			dbus.WithMatchSender(bluezBusName),
			dbus.WithMatchInterface(propertiesInterface),
			dbus.WithMatchMember("PropertiesChanged"),
			dbus.WithMatchArg(0, bluezAdapterIface),
		},
		{
			dbus.WithMatchSender(bluezBusName),
			dbus.WithMatchInterface(propertiesInterface),
			dbus.WithMatchMember("PropertiesChanged"),
			dbus.WithMatchArg(0, bluezDeviceIface),
		},
		{
			dbus.WithMatchSender(bluezBusName),
			dbus.WithMatchInterface(propertiesInterface),
			dbus.WithMatchMember("PropertiesChanged"),
			dbus.WithMatchArg(0, bluezBatteryIface),
		},
	} {
		if err := conn.AddMatchSignal(opts...); err != nil {
			// without the match the topic would publish one startup frame and
			// then never hear another change, so leave it unregistered and say so
			log.Printf("ryoku-shell: bluetooth topic disabled: signal match failed: %v", err)
			_ = conn.Close()
			return
		}
	}
	if d.audioLevels != nil {
		b.grid = d.audioLevels.grid
		if err := conn.AddMatchSignal(dbus.WithMatchSender(bluezBusName),
			dbus.WithMatchInterface(propertiesInterface), dbus.WithMatchMember("PropertiesChanged"),
			dbus.WithMatchArg(0, "org.bluez.MediaTransport1")); err != nil {
			log.Printf("ryoku-shell: bluetooth headset volume unavailable: %v", err)
		}
	}
	b.player = d.startAVRCP(conn)
	b.topic = d.registerTopic("bluetooth")
	sigs := make(chan *dbus.Signal, 64)
	conn.Signal(sigs)
	go b.run(sigs)
}

// never auto-start bluetoothd, an absent service reads as not running
func fetchBluezObjects(conn *dbus.Conn) (bluezObjects, error) {
	ctx, cancel := context.WithTimeout(context.Background(), bluezCallTimeout)
	defer cancel()
	var objs bluezObjects
	err := conn.Object(bluezBusName, "/").CallWithContext(ctx,
		objectManagerIface+".GetManagedObjects", dbus.FlagNoAutoStart).Store(&objs)
	return objs, err
}

// the latest owner event in a burst wins so a restart ends on a fresh read
func (b *bluezState) run(sigs <-chan *dbus.Signal) {
	retryEvery := b.retry
	if retryEvery <= 0 {
		retryEvery = bluezRetry
	}
	timer := time.NewTimer(time.Hour)
	stopTimer(timer)
	retry := time.NewTimer(time.Hour)
	stopTimer(retry)
	if b.apply(bluezRefresh) {
		retry.Reset(retryEvery)
	}
	pending := bluezIgnore
	for {
		select {
		case sig, ok := <-sigs:
			if !ok {
				stopTimer(timer)
				stopTimer(retry)
				return
			}
			if b.grid != nil && transportVolumeChanged(sig) {
				b.grid.noteDevice()
				continue
			}
			if b.player != nil && sig != nil {
				b.player.invalidate(sig)
			}
			ev := classifyBluezSignal(sig)
			if ev == bluezIgnore {
				continue
			}
			if pending == bluezIgnore {
				timer.Reset(b.settle)
			}
			pending = ev
		case <-timer.C:
			if b.apply(pending) {
				armTimer(retry, retryEvery)
			} else {
				stopTimer(retry)
			}
			pending = bluezIgnore
		case <-retry.C:
			if b.apply(bluezRefresh) {
				retry.Reset(retryEvery)
			}
		}
	}
}

// apply reports whether a failed refresh should be retried: always while the
// last frame said bluetoothd was running, and on transient errors before a
// running frame has been seen (skipping retry when BlueZ has no bus owner).
func (b *bluezState) apply(ev bluezEvent) bool {
	if ev == bluezRefresh {
		objs, err := b.fetch()
		if err != nil {
			if b.publishedRunning {
				return true
			}
			b.publish(bluezFrame{Adapters: []bluezAdapter{}})
			return !bluezAbsentError(err)
		}
		frame := bluezFrameFromObjects(objs)
		b.publishedRunning = frame.Running
		b.publish(frame)
		if b.player != nil {
			b.player.syncAdapters(objs)
		}
		return false
	}
	b.publishedRunning = false
	b.publish(bluezFrame{Adapters: []bluezAdapter{}})
	return false
}

func bluezAbsentError(err error) bool {
	var dbusErr dbus.Error
	if !errors.As(err, &dbusErr) {
		return false
	}
	return dbusErr.Name == "org.freedesktop.DBus.Error.ServiceUnknown" ||
		dbusErr.Name == "org.freedesktop.DBus.Error.NameHasNoOwner"
}

func stopTimer(t *time.Timer) {
	if !t.Stop() {
		select {
		case <-t.C:
		default:
		}
	}
}

func armTimer(t *time.Timer, d time.Duration) {
	stopTimer(t)
	t.Reset(d)
}

func (b *bluezState) publish(frame bluezFrame) {
	raw, err := json.Marshal(frame)
	if err != nil {
		return
	}
	b.topic.publish(raw)
}

func bluezFrameFromObjects(objs bluezObjects) bluezFrame {
	frame := bluezFrame{Running: true, Adapters: []bluezAdapter{}}
	var devices []bluezDevice
	for path, ifaces := range objs {
		if props, ok := ifaces[bluezAdapterIface]; ok {
			a := bluezAdapter{Path: string(path)}
			a.Name, _ = props["Alias"].Value().(string)
			a.Address, _ = props["Address"].Value().(string)
			a.Powered, _ = props["Powered"].Value().(bool)
			frame.Adapters = append(frame.Adapters, a)
		}
		props, ok := ifaces[bluezDeviceIface]
		if !ok {
			continue
		}
		address, _ := props["Address"].Value().(string)
		if address == "" {
			continue
		}
		d := bluezDevice{Address: address}
		d.Name, _ = props["Alias"].Value().(string)
		d.DeviceName, _ = props["Name"].Value().(string)
		d.Icon, _ = props["Icon"].Value().(string)
		d.Paired, _ = props["Paired"].Value().(bool)
		d.Bonded, _ = props["Bonded"].Value().(bool)
		d.Trusted, _ = props["Trusted"].Value().(bool)
		d.Blocked, _ = props["Blocked"].Value().(bool)
		d.Connected, _ = props["Connected"].Value().(bool)
		if bat, ok := ifaces[bluezBatteryIface]; ok {
			if n, ok := variantInt(bat["Percentage"]); ok {
				if n < 0 {
					n = 0
				}
				if n > 100 {
					n = 100
				}
				d.Battery = float64(n) / 100
				d.BatteryAvailable = true
			}
		}
		devices = append(devices, d)
	}
	sort.Slice(frame.Adapters, func(i, j int) bool { return frame.Adapters[i].Path < frame.Adapters[j].Path })
	sort.Slice(devices, func(i, j int) bool { return devices[i].Address < devices[j].Address })
	frame.Devices = devices
	return frame
}

func variantInt(v dbus.Variant) (int, bool) {
	switch n := v.Value().(type) {
	case uint8:
		return int(n), true
	case uint16:
		return int(n), true
	case uint32:
		return int(n), true
	case int16:
		return int(n), true
	case int32:
		return int(n), true
	case int:
		return n, true
	default:
		return 0, false
	}
}

func classifyBluezSignal(sig *dbus.Signal) bluezEvent {
	if sig == nil {
		return bluezIgnore
	}
	switch sig.Name {
	case "org.freedesktop.DBus.NameOwnerChanged":
		if len(sig.Body) < 3 {
			return bluezIgnore
		}
		name, _ := sig.Body[0].(string)
		owner, _ := sig.Body[2].(string)
		if name != bluezBusName {
			return bluezIgnore
		}
		if owner == "" {
			return bluezGone
		}
		return bluezRefresh
	case objectManagerIface + ".InterfacesAdded":
		if len(sig.Body) >= 2 {
			if ifaces, ok := sig.Body[1].(map[string]map[string]dbus.Variant); ok {
				if _, ok := ifaces[bluezMedia]; ok {
					return bluezRefresh
				}
				if _, ok := ifaces[bluezAdapterIface]; ok {
					return bluezRefresh
				}
				if props, ok := ifaces[bluezDeviceIface]; ok && fieldsTouch(props, nil, bluezDeviceFields) {
					return bluezRefresh
				}
				if _, ok := ifaces[bluezBatteryIface]; ok {
					return bluezRefresh
				}
			}
		}
	case objectManagerIface + ".InterfacesRemoved":
		if len(sig.Body) >= 2 {
			if ifaces, ok := sig.Body[1].([]string); ok &&
				(slices.Contains(ifaces, bluezMedia) || slices.Contains(ifaces, bluezAdapterIface) || slices.Contains(ifaces, bluezDeviceIface) || slices.Contains(ifaces, bluezBatteryIface)) {
				return bluezRefresh
			}
		}
	case propertiesInterface + ".PropertiesChanged":
		if len(sig.Body) < 2 {
			return bluezIgnore
		}
		iface, _ := sig.Body[0].(string)
		changed, _ := sig.Body[1].(map[string]dbus.Variant)
		var invalidated []string
		if len(sig.Body) >= 3 {
			invalidated, _ = sig.Body[2].([]string)
		}
		switch iface {
		case bluezAdapterIface:
			if fieldsTouch(changed, invalidated, bluezFrameFields) {
				return bluezRefresh
			}
		case bluezDeviceIface:
			if fieldsTouch(changed, invalidated, bluezDeviceFields) {
				return bluezRefresh
			}
		case bluezBatteryIface:
			if fieldsTouch(changed, invalidated, []string{"Percentage"}) {
				return bluezRefresh
			}
		}
	}
	return bluezIgnore
}

func fieldsTouch(changed map[string]dbus.Variant, invalidated []string, fields []string) bool {
	for _, field := range fields {
		if _, ok := changed[field]; ok || slices.Contains(invalidated, field) {
			return true
		}
	}
	return false
}
