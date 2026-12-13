package main

import (
	"encoding/json"
	"errors"
	"math"
	"sync/atomic"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

func ownerChanged(name, owner string) *dbus.Signal {
	return &dbus.Signal{Name: "org.freedesktop.DBus.NameOwnerChanged", Body: []any{name, "", owner}}
}

func adapterAdded(path string) *dbus.Signal {
	return &dbus.Signal{Name: objectManagerIface + ".InterfacesAdded", Body: []any{
		dbus.ObjectPath(path), map[string]map[string]dbus.Variant{bluezAdapterIface: {"Powered": dbus.MakeVariant(true)}},
	}}
}

func deviceAdded(path string) *dbus.Signal {
	return &dbus.Signal{Name: objectManagerIface + ".InterfacesAdded", Body: []any{
		dbus.ObjectPath(path), map[string]map[string]dbus.Variant{"org.bluez.Device1": {"RSSI": dbus.MakeVariant(int16(-60))}},
	}}
}

func adapterProps(changed map[string]dbus.Variant, invalidated ...string) *dbus.Signal {
	return &dbus.Signal{Name: propertiesInterface + ".PropertiesChanged", Body: []any{bluezAdapterIface, changed, invalidated}}
}

func TestClassifyBluezSignal(t *testing.T) {
	cases := []struct {
		name string
		sig  *dbus.Signal
		want bluezEvent
	}{
		{"bluetoothd exits", ownerChanged(bluezBusName, ""), bluezGone},
		{"bluetoothd starts", ownerChanged(bluezBusName, ":1.42"), bluezRefresh},
		{"another service changes owner", ownerChanged("org.freedesktop.NetworkManager", ""), bluezIgnore},
		{"adapter appears", adapterAdded("/org/bluez/hci0"), bluezRefresh},
		{"scan finds a device", deviceAdded("/org/bluez/hci0/dev_AA"), bluezIgnore},
		{"device appears with an address", &dbus.Signal{Name: objectManagerIface + ".InterfacesAdded",
			Body: []any{dbus.ObjectPath("/org/bluez/hci0/dev_AA"), map[string]map[string]dbus.Variant{
				bluezDeviceIface: {"Address": dbus.MakeVariant("AA:BB:CC:DD:EE:01")},
			}}}, bluezRefresh},
		{"adapter removed", &dbus.Signal{Name: objectManagerIface + ".InterfacesRemoved",
			Body: []any{dbus.ObjectPath("/org/bluez/hci0"), []string{bluezAdapterIface}}}, bluezRefresh},
		{"device removed", &dbus.Signal{Name: objectManagerIface + ".InterfacesRemoved",
			Body: []any{dbus.ObjectPath("/org/bluez/hci0/dev_AA"), []string{bluezDeviceIface}}}, bluezRefresh},
		{"power changes", adapterProps(map[string]dbus.Variant{"Powered": dbus.MakeVariant(false)}), bluezRefresh},
		{"name invalidated", adapterProps(map[string]dbus.Variant{}, "Alias"), bluezRefresh},
		{"scan starts", adapterProps(map[string]dbus.Variant{"Discovering": dbus.MakeVariant(true)}), bluezIgnore},
		{"device rssi", &dbus.Signal{Name: propertiesInterface + ".PropertiesChanged",
			Body: []any{bluezDeviceIface, map[string]dbus.Variant{"RSSI": dbus.MakeVariant(int16(-40))}, []string{}}}, bluezIgnore},
		{"device connects", &dbus.Signal{Name: propertiesInterface + ".PropertiesChanged",
			Body: []any{bluezDeviceIface, map[string]dbus.Variant{"Connected": dbus.MakeVariant(true)}, []string{}}}, bluezRefresh},
		{"battery interface appears", &dbus.Signal{Name: objectManagerIface + ".InterfacesAdded",
			Body: []any{dbus.ObjectPath("/org/bluez/hci0/dev_AA"), map[string]map[string]dbus.Variant{
				bluezBatteryIface: {"Percentage": dbus.MakeVariant(byte(1))},
			}}}, bluezRefresh},
		{"battery interface leaves", &dbus.Signal{Name: objectManagerIface + ".InterfacesRemoved",
			Body: []any{dbus.ObjectPath("/org/bluez/hci0/dev_AA"), []string{bluezBatteryIface}}}, bluezRefresh},
		{"nil", nil, bluezIgnore},
	}
	for _, c := range cases {
		if got := classifyBluezSignal(c.sig); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

type bluezHarness struct {
	sigs    chan *dbus.Signal
	sub     *topicSubscriber
	fetches atomic.Int32
	objs    atomic.Value // bluezObjects
}

func newBluezHarness(t *testing.T, objs bluezObjects) *bluezHarness {
	t.Helper()
	return newBluezHarnessRetry(t, objs, time.Hour)
}

func newBluezHarnessRetry(t *testing.T, objs bluezObjects, retry time.Duration) *bluezHarness {
	t.Helper()
	h := &bluezHarness{sigs: make(chan *dbus.Signal, 64)}
	h.objs.Store(objs)
	topic := newStateTopic()
	h.sub = topic.subscribe()
	b := &bluezState{
		topic: topic,
		fetch: func() (bluezObjects, error) {
			h.fetches.Add(1)
			objs := h.objs.Load().(bluezObjects)
			if objs == nil {
				return nil, errors.New("org.freedesktop.DBus.Error.ServiceUnknown")
			}
			return objs, nil
		},
		settle: 20 * time.Millisecond,
		retry:  retry,
	}
	go b.run(h.sigs)
	t.Cleanup(func() { close(h.sigs) })
	return h
}

func (h *bluezHarness) frame(t *testing.T) bluezFrame {
	t.Helper()
	select {
	case raw := <-h.sub.frames:
		var f bluezFrame
		if err := json.Unmarshal(raw, &f); err != nil {
			t.Fatalf("bad frame %q: %v", raw, err)
		}
		return f
	case <-time.After(2 * time.Second):
		t.Fatal("no frame published")
	}
	return bluezFrame{}
}

func (h *bluezHarness) noFrame(t *testing.T) {
	t.Helper()
	select {
	case raw := <-h.sub.frames:
		t.Fatalf("unexpected frame %s", raw)
	case <-time.After(120 * time.Millisecond):
	}
}

func oneAdapter(powered bool) bluezObjects {
	return bluezObjects{
		"/org/bluez/hci0": {bluezAdapterIface: {
			"Alias": dbus.MakeVariant("laptop"), "Address": dbus.MakeVariant("AA:BB:CC:DD:EE:FF"),
			"Powered": dbus.MakeVariant(powered),
		}},
		"/org/bluez/hci0/dev_11": {"org.bluez.Device1": {"Name": dbus.MakeVariant("buds")}},
	}
}

func TestBluezFirstFrameListsAdaptersOnly(t *testing.T) {
	h := newBluezHarness(t, oneAdapter(true))
	f := h.frame(t)
	if !f.Running || len(f.Adapters) != 1 {
		t.Fatalf("frame = %+v, want running with one adapter", f)
	}
	a := f.Adapters[0]
	if a.Path != "/org/bluez/hci0" || a.Name != "laptop" || a.Address != "AA:BB:CC:DD:EE:FF" || !a.Powered {
		t.Fatalf("adapter = %+v", a)
	}
}

func TestBluezAbsentAtStartReadsNotRunning(t *testing.T) {
	h := newBluezHarness(t, nil)
	select {
	case raw := <-h.sub.frames:
		if string(raw) != `{"running":false,"adapters":[]}` {
			t.Fatalf("frame = %s", raw)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no frame")
	}
}

func TestBluezBurstOfAdapterSignalsReadsOnce(t *testing.T) {
	h := newBluezHarness(t, oneAdapter(true))
	h.frame(t)
	h.objs.Store(oneAdapter(false))
	for range 5 {
		h.sigs <- adapterProps(map[string]dbus.Variant{"Powered": dbus.MakeVariant(false)})
	}
	if f := h.frame(t); f.Adapters[0].Powered {
		t.Fatalf("frame after power-off still powered: %+v", f)
	}
	if n := h.fetches.Load(); n != 2 {
		t.Fatalf("fetches = %d, want the first read plus one for the burst", n)
	}
}

func TestBluezScanTrafficNeverReadsTheBus(t *testing.T) {
	h := newBluezHarness(t, oneAdapter(true))
	h.frame(t)
	for range 50 {
		h.sigs <- deviceAdded("/org/bluez/hci0/dev_XX")
		h.sigs <- adapterProps(map[string]dbus.Variant{"Discovering": dbus.MakeVariant(true)})
	}
	h.noFrame(t)
	if n := h.fetches.Load(); n != 1 {
		t.Fatalf("fetches = %d, want only the first read", n)
	}
}

func TestBluezExitPublishesNotRunningWithoutABusCall(t *testing.T) {
	h := newBluezHarness(t, oneAdapter(true))
	h.frame(t)
	h.sigs <- ownerChanged(bluezBusName, "")
	if f := h.frame(t); f.Running || len(f.Adapters) != 0 {
		t.Fatalf("frame after exit = %+v", f)
	}
	if n := h.fetches.Load(); n != 1 {
		t.Fatalf("fetches = %d, an exit must not query the bus", n)
	}
}

func TestBluezFrameListsDevices(t *testing.T) {
	objs := oneAdapter(true)
	objs["/org/bluez/hci0/dev_AA"] = map[string]map[string]dbus.Variant{
		bluezDeviceIface: {
			"Address":   dbus.MakeVariant("11:22:33:44:55:66"),
			"Alias":     dbus.MakeVariant("11:22:33:44:55:66"),
			"Name":      dbus.MakeVariant("WH-1000XM6"),
			"Icon":      dbus.MakeVariant("audio-headset"),
			"Paired":    dbus.MakeVariant(true),
			"Bonded":    dbus.MakeVariant(true),
			"Trusted":   dbus.MakeVariant(true),
			"Blocked":   dbus.MakeVariant(true),
			"Connected": dbus.MakeVariant(true),
		},
		bluezBatteryIface: {"Percentage": dbus.MakeVariant(byte(80))},
	}
	objs["/org/bluez/hci0/dev_BB"] = map[string]map[string]dbus.Variant{
		bluezDeviceIface:  {"Address": dbus.MakeVariant("11:22:33:44:55:67")},
		bluezBatteryIface: {"Percentage": dbus.MakeVariant(byte(1))},
	}
	h := newBluezHarness(t, objs)
	f := h.frame(t)
	if len(f.Devices) != 2 {
		t.Fatalf("devices = %+v, want the two addressed devices", f.Devices)
	}
	d := f.Devices[0]
	if d.Address != "11:22:33:44:55:66" || d.Name != "11:22:33:44:55:66" || d.DeviceName != "WH-1000XM6" ||
		d.Icon != "audio-headset" || !d.Paired || !d.Bonded || !d.Trusted || !d.Blocked || !d.Connected ||
		!d.BatteryAvailable || math.Abs(d.Battery-0.8) > 1e-9 {
		t.Fatalf("device = %+v", d)
	}
	low := f.Devices[1]
	if low.Address != "11:22:33:44:55:67" || !low.BatteryAvailable || math.Abs(low.Battery-0.01) > 1e-9 {
		t.Fatalf("1%% battery = %+v, want 0.01 so the UI does not read it as full", low)
	}
}

func TestBluezConnectedChangeRereads(t *testing.T) {
	h := newBluezHarness(t, oneAdapter(true))
	h.frame(t)
	objs := oneAdapter(true)
	objs["/org/bluez/hci0/dev_AA"] = map[string]map[string]dbus.Variant{
		bluezDeviceIface: {
			"Address": dbus.MakeVariant("11:22:33:44:55:66"), "Connected": dbus.MakeVariant(true),
		},
	}
	h.objs.Store(objs)
	h.sigs <- &dbus.Signal{Name: propertiesInterface + ".PropertiesChanged", Body: []any{
		bluezDeviceIface, map[string]dbus.Variant{"Connected": dbus.MakeVariant(true)}, []string{},
	}}
	f := h.frame(t)
	if len(f.Devices) != 1 || !f.Devices[0].Connected {
		t.Fatalf("frame after connect = %+v", f)
	}
}

func TestBluezRefreshErrorRetriesUntilTheReadLands(t *testing.T) {
	h := newBluezHarnessRetry(t, oneAdapter(true), 30*time.Millisecond)
	h.frame(t)
	h.objs.Store(bluezObjects(nil))
	h.sigs <- adapterProps(map[string]dbus.Variant{"Powered": dbus.MakeVariant(false)})
	deadline := time.Now().Add(time.Second)
	for h.fetches.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if h.fetches.Load() < 2 {
		t.Fatal("the failed refresh never ran")
	}
	h.noFrame(t)
	h.objs.Store(oneAdapter(false))
	f := h.frame(t)
	if len(f.Adapters) != 1 || f.Adapters[0].Powered {
		t.Fatalf("frame after retry = %+v", f)
	}
}

func TestBluezRefreshErrorKeepsTheLastFrame(t *testing.T) {
	h := newBluezHarness(t, oneAdapter(true))
	h.frame(t)
	h.objs.Store(bluezObjects(nil))
	h.sigs <- adapterProps(map[string]dbus.Variant{"Powered": dbus.MakeVariant(false)})
	h.noFrame(t)
}

func TestBluezRefreshErrorAfterGoneKeepsNotRunning(t *testing.T) {
	h := newBluezHarness(t, oneAdapter(true))
	h.frame(t)
	h.sigs <- ownerChanged(bluezBusName, "")
	if f := h.frame(t); f.Running {
		t.Fatalf("frame after exit = %+v", f)
	}
	h.objs.Store(bluezObjects(nil))
	h.sigs <- ownerChanged(bluezBusName, ":1.50")
	h.noFrame(t)
}

func TestBluezRestartEndsOnAFreshRead(t *testing.T) {
	h := newBluezHarness(t, oneAdapter(true))
	h.frame(t)
	h.objs.Store(oneAdapter(false))
	h.sigs <- ownerChanged(bluezBusName, "")
	h.sigs <- ownerChanged(bluezBusName, ":1.99")
	f := h.frame(t)
	if !f.Running || len(f.Adapters) != 1 || f.Adapters[0].Powered {
		t.Fatalf("frame after restart = %+v", f)
	}
}

func TestBluezStartedLaterIsSeen(t *testing.T) {
	h := newBluezHarness(t, nil)
	if f := h.frame(t); f.Running {
		t.Fatalf("first frame with bluetoothd absent = %+v", f)
	}
	h.objs.Store(oneAdapter(true))
	h.sigs <- ownerChanged(bluezBusName, ":1.7")
	h.sigs <- adapterAdded("/org/bluez/hci0")
	f := h.frame(t)
	if !f.Running || len(f.Adapters) != 1 || !f.Adapters[0].Powered {
		t.Fatalf("frame after bluetoothd started = %+v", f)
	}
}

func TestBluezInitialTimeoutRetriesUntilTheReadLands(t *testing.T) {
	h := newBluezHarnessRetry(t, nil, 30*time.Millisecond)
	if f := h.frame(t); f.Running {
		t.Fatalf("initial frame = %+v, want not running", f)
	}
	deadline := time.Now().Add(time.Second)
	for h.fetches.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if h.fetches.Load() < 2 {
		t.Fatal("the failed initial read never retried")
	}
	h.objs.Store(oneAdapter(true))
	f := h.frame(t)
	if !f.Running || len(f.Adapters) != 1 || !f.Adapters[0].Powered {
		t.Fatalf("frame after initial retry = %+v", f)
	}
}

func TestBluezRefreshErrorAfterGoneRetriesUntilTheReadLands(t *testing.T) {
	h := newBluezHarnessRetry(t, oneAdapter(true), 30*time.Millisecond)
	h.frame(t)
	h.sigs <- ownerChanged(bluezBusName, "")
	if f := h.frame(t); f.Running {
		t.Fatalf("frame after exit = %+v", f)
	}
	h.objs.Store(bluezObjects(nil))
	h.sigs <- ownerChanged(bluezBusName, ":1.50")
	deadline := time.Now().Add(time.Second)
	for h.fetches.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if h.fetches.Load() < 2 {
		t.Fatal("the failed post-restart read never ran")
	}
	h.noFrame(t)
	h.objs.Store(oneAdapter(false))
	f := h.frame(t)
	if !f.Running || len(f.Adapters) != 1 || f.Adapters[0].Powered {
		t.Fatalf("frame after post-restart retry = %+v", f)
	}
}

func TestBluezAbsentErrorDoesNotRetry(t *testing.T) {
	sigs := make(chan *dbus.Signal, 16)
	t.Cleanup(func() { close(sigs) })
	topic := newStateTopic()
	sub := topic.subscribe()
	var fetches atomic.Int32
	b := &bluezState{
		topic: topic,
		fetch: func() (bluezObjects, error) {
			fetches.Add(1)
			return nil, dbus.Error{Name: "org.freedesktop.DBus.Error.ServiceUnknown"}
		},
		settle: 20 * time.Millisecond,
		retry:  30 * time.Millisecond,
	}
	go b.run(sigs)
	select {
	case <-sub.frames:
	case <-time.After(2 * time.Second):
		t.Fatal("no initial frame")
	}
	time.Sleep(120 * time.Millisecond)
	if n := fetches.Load(); n != 1 {
		t.Fatalf("fetches = %d, want 1 when BlueZ has no bus owner", n)
	}
}
