package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

// network.go owns the NetworkManager integration: it reads Wi-Fi radio state,
// the active connection, scanned access points, saved WireGuard tunnels, saved
// VPN profiles (OpenVPN, OpenConnect, and any other NetworkManager VPN plugin),
// and global DNS configuration over the system bus. It streams them to QML on
// the "network" state topic and drives Wi-Fi, WireGuard, VPN, and DNS changes on
// request.
// The bus name, object paths, interfaces, and signals are from the
// NetworkManager specification.
// The reveal-side derivations live in QML per contract 06 sec 9: the widget
// filters the currently-connected SSID out of the available list and orders by
// service order (the order NetworkManager returns), so the topic hands over the
// raw access-point list plus the active SSID rather than a pre-filtered one.
const (
	nmBusName       = "org.freedesktop.NetworkManager"
	nmPath          = "/org/freedesktop/NetworkManager"
	nmIface         = "org.freedesktop.NetworkManager"
	nmSettingsPath  = "/org/freedesktop/NetworkManager/Settings"
	nmSettingsIface = "org.freedesktop.NetworkManager.Settings"
	nmDeviceIface   = "org.freedesktop.NetworkManager.Device"
	nmWirelessIface = "org.freedesktop.NetworkManager.Device.Wireless"
	nmApIface       = "org.freedesktop.NetworkManager.AccessPoint"
	nmActiveIface   = "org.freedesktop.NetworkManager.Connection.Active"
	nmSettConnIface = "org.freedesktop.NetworkManager.Settings.Connection"
	nmIp4Iface      = "org.freedesktop.NetworkManager.IP4Config"
	nmIp6Iface      = "org.freedesktop.NetworkManager.IP6Config"
	nmPropsIface    = "org.freedesktop.DBus.Properties"
)

// NetworkManager device-type enum values this slice reads (NMDeviceType).
const (
	nmDeviceEthernet = 1
	nmDeviceWifi     = 2
)

const (
	nmConnectivityUnknown = 0
	nmConnectivityNone    = 1
	nmConnectivityPortal  = 2
	nmConnectivityLimited = 3
	nmConnectivityFull    = 4
)

// networkState holds the one system-bus connection and the topic the network
// frames publish to.
type networkState struct {
	conn  *dbus.Conn
	topic *stateTopic

	cacheMu sync.Mutex
	cache   *networkSnapshot
	// identity is the physical link last published. onIdentityChange fires when
	// it changes so the automatic weather place can be re-detected; a tunnel
	// coming up or down leaves it alone.
	identity         string
	identitySeen     bool
	onIdentityChange func()

	portal portalWatch // guarded by cacheMu (network_portal.go)

	ip ipEdits // IPv4 changes waiting for confirmation (network_ip.go)
}

type networkSnapshot struct {
	identity     string
	connectivity string
	frame        map[string]any
	aps          map[dbus.ObjectPath]map[string]any
}

type networkConnection struct {
	Kind         string `json:"kind"`
	Connectivity string `json:"connectivity"`
	Online       bool   `json:"online"`
}

type primaryDevice struct {
	typ   uint32
	state uint32
}

// apInfo is one access point flattened to the fields the reveal renders.
type apInfo struct {
	Ssid        string
	Strength    int
	Security    string
	Bssid       string
	Frequency   int
	Saved       bool
	Active      bool
	Autoconnect bool
}

// savedConn is one stored NetworkManager profile, used to mark an AP "saved"
// (so the reveal knows whether to show a password field) and to enumerate the
// WireGuard tunnels and VPN profiles (saved profiles of type wireguard / vpn).
type savedConn struct {
	path        dbus.ObjectPath
	uuid        string
	id          string
	typ         string
	ssid        string
	mode        string // 802-11-wireless.mode; "ap" for a hotspot
	iface       string // connection.interface-name; "" when any adapter may use it
	autoconnect bool
	// vpnService is vpn.service-type for a type "vpn" profile, e.g.
	// "org.freedesktop.NetworkManager.openvpn"; empty for every other type.
	vpnService string
}

// vpnLive is what an active VPN profile adds to its saved entry: whether it is
// still coming up, and the first IPv4 address NetworkManager assigned.
type vpnLive struct {
	connecting bool
	ip4        string
}

// startNetwork brings the NetworkManager integration up, registers the topic
// and the control calls, watches every signal under the NetworkManager object
// tree, and publishes the first frame. A missing system bus disables the
// feature without failing the daemon (the QML view stays empty and retries).
func (d *daemon) startNetwork() {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		log.Printf("ryoku-shell: network disabled: %v", err)
		return
	}
	n := &networkState{conn: conn, topic: d.registerTopic("network"), onIdentityChange: d.weatherNetworkChanged}

	// One namespace match covers the whole NetworkManager object tree: device
	// state, access-point add/remove, active-connection and settings changes
	// all live under nmPath, and nothing else does, so a single rule feeds the
	// coalescing republisher without a firehose of unrelated system signals.
	if err := conn.AddMatchSignal(dbus.WithMatchPathNamespace(dbus.ObjectPath(nmPath))); err != nil {
		log.Printf("ryoku-shell: network signal match failed: %v", err)
	}
	sigs := make(chan *dbus.Signal, 64)
	conn.Signal(sigs)
	go n.republishOnSignal(sigs)

	d.registerCall("network.wifiSetEnabled", func(raw json.RawMessage) (any, error) {
		var a struct {
			Enabled bool `json:"enabled"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		return nil, n.setWirelessEnabled(a.Enabled)
	})
	d.registerCall("network.wifiScan", func(json.RawMessage) (any, error) {
		return nil, n.wifiScan()
	})
	d.registerCall("network.wifiConnect", func(raw json.RawMessage) (any, error) {
		var a struct {
			Ssid       string     `json:"ssid"`
			Password   string     `json:"password"`
			Bssid      string     `json:"bssid"`
			Hidden     bool       `json:"hidden"`
			Enterprise *eapConfig `json:"enterprise"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		return nil, n.wifiConnect(a.Ssid, a.Password, a.Bssid, a.Hidden, a.Enterprise)
	})
	d.registerCall("network.wifiDisconnect", func(json.RawMessage) (any, error) {
		return nil, n.wifiDisconnect()
	})
	d.registerCall("network.wifiForget", func(raw json.RawMessage) (any, error) {
		var a struct {
			Ssid string `json:"ssid"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		return nil, n.wifiForget(a.Ssid)
	})
	d.registerCall("network.wifiSetAutoconnect", func(raw json.RawMessage) (any, error) {
		var a struct {
			Ssid        string `json:"ssid"`
			Autoconnect bool   `json:"autoconnect"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		return nil, n.wifiSetAutoconnect(a.Ssid, a.Autoconnect)
	})
	d.registerCall("network.openPortal", func(json.RawMessage) (any, error) {
		return nil, n.openPortal()
	})
	d.registerCall("network.dnsSet", func(raw json.RawMessage) (any, error) {
		var a struct {
			Provider string   `json:"provider"`
			Servers  []string `json:"servers"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		if err := n.setDns(a.Provider, a.Servers); err != nil {
			return nil, err
		}
		n.publish()
		return nil, nil
	})
	d.registerCall("network.wgActivate", func(raw json.RawMessage) (any, error) {
		var a struct {
			Uuid string `json:"uuid"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		return nil, n.wgSetActive(a.Uuid, true)
	})
	d.registerCall("network.wgDeactivate", func(raw json.RawMessage) (any, error) {
		var a struct {
			Uuid string `json:"uuid"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		return nil, n.wgSetActive(a.Uuid, false)
	})
	// wgImport shells out as the reference does (contract 06 sec 4 runs
	// `nmcli connection import type wireguard file <path>`), because parsing a
	// .conf into NetworkManager's nested settings is what nmcli's importer
	// already does. This is an action, not a status read, so it is not the
	// polling defect the topic replaces.
	d.registerCall("network.wgImport", func(raw json.RawMessage) (any, error) {
		var a struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		_, err := n.wgImport(a.Path)
		return nil, err
	})
	d.registerCall("network.vpnActivate", func(raw json.RawMessage) (any, error) {
		var a struct {
			Uuid string `json:"uuid"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		return nil, n.vpnSetActive(a.Uuid, true)
	})
	d.registerCall("network.vpnDeactivate", func(raw json.RawMessage) (any, error) {
		var a struct {
			Uuid string `json:"uuid"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		return nil, n.vpnSetActive(a.Uuid, false)
	})
	d.registerCall("network.wgDelete", func(raw json.RawMessage) (any, error) {
		var a struct {
			Uuid string `json:"uuid"`
		}
		if err := json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		return nil, n.wgDelete(a.Uuid)
	})
	n.registerIPCalls(d)
	n.registerEthernetCalls(d)
	n.registerVpnCalls(d)

	n.publish()
}

// republishOnSignal coalesces bursts of NetworkManager signals into one publish
// after a short settle window. Signal-strength drift patches the cached frame;
// structural or unrecognised changes still take the authoritative full snapshot.
func (n *networkState) republishOnSignal(sigs chan *dbus.Signal) {
	const settle = 150 * time.Millisecond
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	var pending []*dbus.Signal
	for {
		select {
		case sig, ok := <-sigs:
			if !ok {
				return
			}
			pending = append(pending, sig)
			if len(pending) == 1 {
				timer.Reset(settle)
			}
		case <-timer.C:
			burst := pending
			pending = nil
			if !n.patchAndPublishAPBurst(burst) {
				n.publish()
			}
		}
	}
}

func applyAPSignalBurst(snapshot *networkSnapshot, sigs []*dbus.Signal) (handled, changed bool) {
	if snapshot == nil || len(sigs) == 0 {
		return false, false
	}
	for _, sig := range sigs {
		if sig == nil || sig.Name != propertiesInterface+".PropertiesChanged" ||
			!strings.HasPrefix(string(sig.Path), nmPath+"/AccessPoint/") ||
			len(sig.Body) != 3 {
			return false, false
		}
		iface, ok := sig.Body[0].(string)
		properties, propertiesOK := sig.Body[1].(map[string]dbus.Variant)
		invalidated, invalidatedOK := sig.Body[2].([]string)
		ap, known := snapshot.aps[sig.Path]
		if !ok || iface != nmApIface || !propertiesOK || !invalidatedOK ||
			len(invalidated) != 0 || !known {
			return false, false
		}
		for name, variant := range properties {
			switch name {
			case "LastSeen":
				continue
			case "Strength":
				strength, ok := variant.Value().(byte)
				if !ok {
					return false, false
				}
				value := int(strength)
				if ap["strength"] == value {
					continue
				}
				ap["strength"] = value
				changed = true
				if active, _ := ap["active"].(bool); active {
					wifi, ok := snapshot.frame["wifi"].(map[string]any)
					if !ok {
						return false, false
					}
					wifi["strength"] = value
				}
			default:
				return false, false
			}
		}
	}
	return true, changed
}

func (n *networkState) patchAndPublishAPBurst(sigs []*dbus.Signal) bool {
	n.cacheMu.Lock()
	handled, changed := applyAPSignalBurst(n.cache, sigs)
	var frame []byte
	var err error
	if handled && changed {
		frame, err = json.Marshal(n.cache.frame)
	}
	n.cacheMu.Unlock()
	if !handled || err != nil {
		return false
	}
	if changed && n.topic != nil {
		n.topic.publish(frame)
	}
	return true
}

func (n *networkState) obj(path dbus.ObjectPath) dbus.BusObject {
	return n.conn.Object(nmBusName, path)
}

// publish marshals the whole network state and hands it to the topic, which
// drops it if byte-identical to the last frame.
func (n *networkState) publish() {
	if n.topic == nil {
		return
	}
	n.cacheMu.Lock()
	snapshot := n.snapshotState()
	identity := snapshot.identity
	prev := n.identity
	seen := n.identitySeen
	n.identity = identity
	n.identitySeen = true
	signIn := n.portal.arrived(snapshot.connectivity)
	frame, err := json.Marshal(snapshot.frame)
	if err == nil {
		n.cache = snapshot
	}
	n.cacheMu.Unlock()
	if signIn {
		if err := n.openPortal(); err != nil {
			log.Printf("ryoku-shell: sign-in page did not open: %v", err)
		}
	}
	if err != nil {
		return
	}
	n.topic.publish(frame)
	// The first publish only records the baseline, so a daemon that starts with
	// the network already up does not fire a redundant re-detect on top of the
	// weather poller's own first fetch. A later empty-to-key transition (login
	// before Wi-Fi, or a reconnect) does fire.
	if seen && identity != "" && identity != prev && n.onIdentityChange != nil {
		n.onIdentityChange()
	}
}

// snapshotState reads the current NetworkManager state and keeps the AP object
// paths beside the public frame so property-only signals can patch it safely.
func (n *networkState) snapshotState() *networkSnapshot {
	saved := n.savedConnections()
	active := n.activeConnections()

	wifiDev := n.deviceOfType(nmDeviceWifi)
	wifi := map[string]any{
		"present":      wifiDev != "",
		"enabled":      n.boolProp(n.obj(nmPath), nmIface+".WirelessEnabled"),
		"connectivity": "Disconnected",
		"ssid":         "",
		"strength":     0,
	}
	aps := []map[string]any{}
	apsByPath := make(map[dbus.ObjectPath]map[string]any)
	if wifiDev != "" {
		wifi["connectivity"] = connectivityFromState(n.uintProp(n.obj(wifiDev), nmDeviceIface+".State"))
		activeAp := n.pathProp(n.obj(wifiDev), nmWirelessIface+".ActiveAccessPoint")
		for _, ap := range n.apPaths(wifiDev) {
			info := n.apInfo(ap)
			if info == nil {
				continue
			}
			info.Active = ap == activeAp && activeAp != "/"
			info.Saved = ssidSaved(info.Ssid, saved)
			info.Autoconnect = ssidAutoconnect(info.Ssid, saved)
			if info.Active {
				wifi["ssid"] = info.Ssid
				wifi["strength"] = info.Strength
			}
			frame := apFrame(info)
			aps = append(aps, frame)
			apsByPath[ap] = frame
		}
	}

	wiredDev := n.deviceOfType(nmDeviceEthernet)
	wired := map[string]any{
		"present":      wiredDev != "",
		"connectivity": "Disconnected",
	}
	if wiredDev != "" {
		wired["connectivity"] = connectivityFromState(n.uintProp(n.obj(wiredDev), nmDeviceIface+".State"))
	}

	connection := n.primaryConnection()

	// The primary route can be a VPN. Identify the physical link from the
	// same active devices that supply the wired and Wi-Fi indicators.
	var identity string
	if connection.Connectivity == "full" {
		if wiredDev != "" && wired["connectivity"] == "Connected" {
			dev := n.obj(wiredDev)
			identity = physicalIdentityKey("ethernet", n.stringProp(dev, nmDeviceIface+".Interface"), n.gateway(dev))
		} else if wifiDev != "" && wifi["connectivity"] == "Connected" {
			ssid, _ := wifi["ssid"].(string)
			identity = physicalIdentityKey("wifi", ssid, n.gateway(n.obj(wifiDev)))
		}
	}
	return &networkSnapshot{
		identity:     identity,
		connectivity: connection.Connectivity,
		frame: map[string]any{
			"wifi":             wifi,
			"wired":            wired,
			"connection":       connection,
			"accessPoints":     aps,
			"wireguard":        n.wireguardTunnels(saved, active),
			"vpn":              vpnProfileFrames(saved, n.vpnLiveState(saved, active)),
			"dns":              n.dnsFrame(),
			"ethernet":         ethernetFrames(n.wiredDevices()),
			"ethernetProfiles": ethernetProfileFrames(saved, active),
		},
		aps: apsByPath,
	}
}

// deviceOfType returns the preferred device of the given NMDeviceType, or ""
// if none. Taking the first in service order let an unplugged port or idle
// adapter listed ahead of the live one hide it.
func (n *networkState) deviceOfType(devType uint32) dbus.ObjectPath {
	var paths []dbus.ObjectPath
	if n.obj(nmPath).Call(nmIface+".GetAllDevices", 0).Store(&paths) != nil {
		return ""
	}
	var devs []nmDevice
	for _, p := range paths {
		if n.uintProp(n.obj(p), nmDeviceIface+".DeviceType") == devType {
			devs = append(devs, nmDevice{path: p, state: n.uintProp(n.obj(p), nmDeviceIface+".State")})
		}
	}
	return preferredDevice(devs)
}

// nmDevice is one NetworkManager device and its NMDeviceState.
type nmDevice struct {
	path  dbus.ObjectPath
	state uint32
}

// preferredDevice picks the highest-ranked device, the first in order on a
// tie, or "" for an empty list.
func preferredDevice(devs []nmDevice) dbus.ObjectPath {
	best, bestRank := dbus.ObjectPath(""), -1
	for _, d := range devs {
		if r := deviceRank(d.state); r > bestRank {
			best, bestRank = d.path, r
		}
	}
	return best
}

// deviceRank orders NMDeviceStates: Connected, then Connecting, then
// disconnected but usable (30), so a Wi-Fi scan or connect with nothing up
// reaches a working adapter rather than an unavailable, unmanaged or failed one.
func deviceRank(state uint32) int {
	switch {
	case connectivityFromState(state) == "Connected":
		return 3
	case connectivityFromState(state) == "Connecting":
		return 2
	case state == 30:
		return 1
	default:
		return 0
	}
}

func summarizePrimaryConnection(connectivity uint32, devices []primaryDevice) networkConnection {
	summary := networkConnection{Connectivity: networkManagerConnectivity(connectivity)}
	if connectivity != nmConnectivityFull {
		return summary
	}
	for _, device := range devices {
		if device.state != 100 {
			continue
		}
		summary.Online = true
		if device.typ == nmDeviceWifi {
			summary.Kind = "wifi"
		} else {
			summary.Kind = "ethernet"
		}
		break
	}
	return summary
}

func networkManagerConnectivity(connectivity uint32) string {
	switch connectivity {
	case nmConnectivityNone:
		return "none"
	case nmConnectivityPortal:
		return "portal"
	case nmConnectivityLimited:
		return "limited"
	case nmConnectivityFull:
		return "full"
	default:
		return "unknown"
	}
}

func (n *networkState) primaryConnection() networkConnection {
	connectivity := n.uintProp(n.obj(nmPath), nmIface+".Connectivity")
	primary := n.pathProp(n.obj(nmPath), nmIface+".PrimaryConnection")
	if primary == "" || primary == "/" {
		return summarizePrimaryConnection(connectivity, nil)
	}

	paths := n.pathSliceProp(n.obj(primary), nmActiveIface+".Devices")
	devices := make([]primaryDevice, 0, len(paths))
	for _, path := range paths {
		device := n.obj(path)
		devices = append(devices, primaryDevice{
			typ:   n.uintProp(device, nmDeviceIface+".DeviceType"),
			state: n.uintProp(device, nmDeviceIface+".State"),
		})
	}
	return summarizePrimaryConnection(connectivity, devices)
}

// gateway reads the default gateway from the device's IPv4 or IPv6 config.
func (n *networkState) gateway(device dbus.BusObject) string {
	for _, iface := range []string{nmIp4Iface, nmIp6Iface} {
		prop := nmDeviceIface + ".Ip4Config"
		if iface == nmIp6Iface {
			prop = nmDeviceIface + ".Ip6Config"
		}
		config := n.pathProp(device, prop)
		if config == "" || config == "/" {
			continue
		}
		if gw := n.stringProp(n.obj(config), iface+".Gateway"); gw != "" {
			return gw
		}
	}
	return ""
}

// physicalIdentityKey is the comparable form of a physical link. An empty kind,
// or a link with neither a name nor a gateway, cannot identify a network.
func physicalIdentityKey(kind, link, gateway string) string {
	if kind == "" || (link == "" && gateway == "") {
		return ""
	}
	return kind + "|" + link + "|" + gateway
}

// apPaths lists the access points the wifi device currently sees, in service
// order.
func (n *networkState) apPaths(wifiDev dbus.ObjectPath) []dbus.ObjectPath {
	var paths []dbus.ObjectPath
	if n.obj(wifiDev).Call(nmWirelessIface+".GetAllAccessPoints", 0).Store(&paths) != nil {
		return nil
	}
	return paths
}

// apInfo reads one access point's fields. A missing SSID (a hidden network)
// drops the AP: the reference list keys on SSID.
func (n *networkState) apInfo(ap dbus.ObjectPath) *apInfo {
	o := n.obj(ap)
	ssidV, err := o.GetProperty(nmApIface + ".Ssid")
	if err != nil {
		return nil
	}
	ssidBytes, _ := ssidV.Value().([]byte)
	ssid := decodeSsid(ssidBytes)
	if ssid == "" {
		return nil
	}
	return &apInfo{
		Ssid:      ssid,
		Strength:  int(n.byteProp(o, nmApIface+".Strength")),
		Security:  apSecurity(n.uintProp(o, nmApIface+".Flags"), n.uintProp(o, nmApIface+".WpaFlags"), n.uintProp(o, nmApIface+".RsnFlags")),
		Bssid:     n.stringProp(o, nmApIface+".HwAddress"),
		Frequency: int(n.uintProp(o, nmApIface+".Frequency")),
	}
}

// savedConnections reads every stored profile with the fields needed to mark an
// AP saved and to enumerate WireGuard tunnels.
func (n *networkState) savedConnections() []savedConn {
	var paths []dbus.ObjectPath
	if n.obj(nmSettingsPath).Call(nmSettingsIface+".ListConnections", 0).Store(&paths) != nil {
		return nil
	}
	out := make([]savedConn, 0, len(paths))
	for _, p := range paths {
		var s map[string]map[string]dbus.Variant
		if n.obj(p).Call(nmSettConnIface+".GetSettings", 0).Store(&s) != nil {
			continue
		}
		c := savedConn{path: p, autoconnect: true}
		if conn := s["connection"]; conn != nil {
			c.typ, _ = conn["type"].Value().(string)
			c.id, _ = conn["id"].Value().(string)
			c.uuid, _ = conn["uuid"].Value().(string)
			c.iface, _ = conn["interface-name"].Value().(string)
			// NetworkManager omits connection.autoconnect when it is on (its
			// default), so an absent key means enabled; only an explicit false
			// turns it off.
			if v, ok := conn["autoconnect"]; ok {
				if b, ok := v.Value().(bool); ok {
					c.autoconnect = b
				}
			}
		}
		if w := s["802-11-wireless"]; w != nil {
			if b, ok := w["ssid"].Value().([]byte); ok {
				c.ssid = decodeSsid(b)
			}
			c.mode, _ = w["mode"].Value().(string)
		}
		if v := s["vpn"]; v != nil {
			c.vpnService, _ = v["service-type"].Value().(string)
		}
		out = append(out, c)
	}
	return out
}

// activeConnections maps each active connection's UUID to its object path (used
// to deactivate a WireGuard tunnel by UUID).
func (n *networkState) activeConnections() map[string]dbus.ObjectPath {
	v, err := n.obj(nmPath).GetProperty(nmIface + ".ActiveConnections")
	if err != nil {
		return nil
	}
	paths, _ := v.Value().([]dbus.ObjectPath)
	m := make(map[string]dbus.ObjectPath, len(paths))
	for _, p := range paths {
		uv, err := n.obj(p).GetProperty(nmActiveIface + ".Uuid")
		if err != nil {
			continue
		}
		if u, ok := uv.Value().(string); ok {
			m[u] = p
		}
	}
	return m
}

// wireguardTunnels returns the saved WireGuard profiles in service order, each
// tagged active when its UUID has a live active connection.
func (n *networkState) wireguardTunnels(saved []savedConn, active map[string]dbus.ObjectPath) []map[string]any {
	out := []map[string]any{}
	for _, c := range saved {
		if c.typ != "wireguard" {
			continue
		}
		_, isActive := active[c.uuid]
		out = append(out, map[string]any{
			"uuid":        c.uuid,
			"name":        c.id,
			"active":      isActive,
			"autoconnect": c.autoconnect,
		})
	}
	return out
}

// vpnLiveState reads, for each saved VPN profile that has an active
// connection, whether it is still activating and its first IPv4 address. Only
// active VPN profiles cost a property read, so an idle machine pays nothing.
func (n *networkState) vpnLiveState(saved []savedConn, active map[string]dbus.ObjectPath) map[string]vpnLive {
	out := map[string]vpnLive{}
	for _, c := range saved {
		if c.typ != "vpn" {
			continue
		}
		ac, ok := active[c.uuid]
		if !ok {
			continue
		}
		o := n.obj(ac)
		live := vpnLive{connecting: n.uintProp(o, nmActiveIface+".State") == nmActiveActivating}
		if cfg := n.pathProp(o, nmActiveIface+".Ip4Config"); cfg != "" && cfg != "/" {
			if v, err := n.obj(cfg).GetProperty(nmIp4Iface + ".AddressData"); err == nil {
				if data, ok := v.Value().([]map[string]dbus.Variant); ok {
					live.ip4 = firstAddress(data)
				}
			}
		}
		out[c.uuid] = live
	}
	return out
}

// --- control ---

func (n *networkState) setWirelessEnabled(enabled bool) error {
	return n.obj(nmPath).Call(nmPropsIface+".Set", 0, nmIface, "WirelessEnabled", dbus.MakeVariant(enabled)).Err
}

func (n *networkState) wifiScan() error {
	wifiDev := n.deviceOfType(nmDeviceWifi)
	if wifiDev == "" {
		return fmt.Errorf("no wifi device")
	}
	return n.obj(wifiDev).Call(nmWirelessIface+".RequestScan", 0, map[string]dbus.Variant{}).Err
}

// wifiConnect connects to an SSID. An existing saved profile is (re)activated,
// refreshing its passphrase first when one is supplied; an unknown network gets
// a fresh profile created and activated in one AddAndActivateConnection call,
// keyed to the access point bestApForSsid resolves so NetworkManager binds the
// right BSSID. An empty bssid picks the strongest matching AP (the historical
// behaviour); a non-empty bssid pins that exact AP and locks the profile to its
// band. hidden marks the network as not broadcasting its SSID: no AP resolves,
// so the profile carries 802-11-wireless.hidden and NetworkManager probes for
// it by name. eap, set for an 802.1X network, carries the username and EAP
// method; the password is the account's. Mirrors the reference lookup-then-add
// path.
func (n *networkState) wifiConnect(ssid, password, bssid string, hidden bool, eap *eapConfig) error {
	if ssid == "" {
		return fmt.Errorf("empty ssid")
	}
	wifiDev := n.deviceOfType(nmDeviceWifi)
	if wifiDev == "" {
		return fmt.Errorf("no wifi device")
	}
	specific, ap := n.bestApForSsid(wifiDev, ssid, bssid)

	// A pinned AP drives both key management (so WPA3-SAE joins as sae) and the
	// band lock (so autoconnect stops drifting back to 2.4 GHz); both stay unset
	// when no AP resolved.
	apSec := ""
	nmBand := ""
	if ap != nil {
		apSec = ap.Security
		nmBand = apBandLock(ap)
	}

	if profiles := wifiProfiles(ssid, n.savedConnections()); len(profiles) > 0 {
		c := profiles[0]
		if password != "" || eap != nil {
			if err := n.updatePassword(c.path, password, keyMgmtForSecurity(apSec), eap); err != nil {
				return err
			}
		}
		if bssid != "" && nmBand != "" {
			if err := n.updateBand(c.path, nmBand); err != nil {
				return err
			}
		}
		var active dbus.ObjectPath
		if err := n.obj(nmPath).Call(nmIface+".ActivateConnection", 0, c.path, dbus.ObjectPath(wifiDev), specific).Store(&active); err != nil {
			return err
		}
		return n.waitForActivation(active)
	}
	settings, err := wifiConnectSettings(ssid, password, bssid, ap, hidden, eap)
	if err != nil {
		return err
	}
	var newConn, newActive dbus.ObjectPath
	if err := n.obj(nmPath).Call(nmIface+".AddAndActivateConnection", 0, settings, dbus.ObjectPath(wifiDev), specific).Store(&newConn, &newActive); err != nil {
		return err
	}
	err = n.waitForActivation(newActive)
	if errors.Is(err, errActivationFailed) {
		// NetworkManager keeps the profile it just created even when the
		// passphrase is wrong, so the network would read as saved and every
		// later join would retry the bad secret without asking for a new one.
		// A timeout keeps it: that join may still be coming up.
		_ = n.obj(newConn).Call(nmSettConnIface+".Delete", 0).Err
	}
	return err
}

var errActivationFailed = errors.New("could not connect (check the password)")

// waitForActivation blocks until the connection activates, so a wrong passphrase
// or a timeout returns an error instead of the old silent "success".
func (n *networkState) waitForActivation(active dbus.ObjectPath) error {
	if active == "" || active == "/" {
		return nil
	}
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		v, err := n.obj(active).GetProperty(nmActiveIface + ".State")
		state, _ := v.Value().(uint32)
		if done, result := activationOutcome(state, err); done {
			return result
		}
		time.Sleep(250 * time.Millisecond)
	}
	return fmt.Errorf("connection timed out")
}

// activationOutcome reads one poll of an active connection's State. A failed
// activation is torn down within milliseconds, so its object vanishing from the
// bus (the read failing) is a failure too; reading that as "still activating"
// held every wrong-password join for the full timeout. Pure for unit tests.
func activationOutcome(state uint32, readErr error) (bool, error) {
	const stateActivated, stateDeactivated = 2, 4
	if readErr != nil || state == stateDeactivated {
		return true, errActivationFailed
	}
	if state == stateActivated {
		return true, nil
	}
	return false, nil
}

// editableSettings reads a saved profile's settings in a shape that can be
// handed straight back to Update. NetworkManager still reports the deprecated
// ipv4/ipv6 "addresses" and "routes" mirrors of "address-data"/"route-data",
// and the ipv6 pair is an array of structs (a(ayuay)) that godbus decodes to a
// shape it re-encodes as aav, which Update then rejects with a type error. The
// mirrors carry nothing address-data does not, and NetworkManager regenerates
// them, so dropping them is what makes a read-modify-write possible at all.
func (n *networkState) editableSettings(conn dbus.ObjectPath) (map[string]map[string]dbus.Variant, error) {
	var s map[string]map[string]dbus.Variant
	if err := n.obj(conn).Call(nmSettConnIface+".GetSettings", 0).Store(&s); err != nil {
		return nil, err
	}
	dropLegacyAddresses(s)
	return s, nil
}

// dropLegacyAddresses removes the deprecated ipv4/ipv6 address and route
// mirrors from a settings dict. Pure, so the rule is unit-tested without a bus.
func dropLegacyAddresses(s map[string]map[string]dbus.Variant) {
	for _, group := range []string{"ipv4", "ipv6"} {
		keys := s[group]
		if keys == nil {
			continue
		}
		delete(keys, "addresses")
		delete(keys, "routes")
	}
}

// updatePassword rewrites a saved wifi profile's PSK, keeping the rest of its
// settings intact. It fills in key-mgmt only when the profile has none yet,
// from the security the caller resolved, so refreshing the passphrase on a
// WPA3-SAE profile does not silently downgrade it to wpa-psk. An 802.1X
// profile gets its account password instead, or a whole new 802-1x block when
// eap is set.
func (n *networkState) updatePassword(conn dbus.ObjectPath, password, keyMgmt string, eap *eapConfig) error {
	s, err := n.editableSettings(conn)
	if err != nil {
		return err
	}
	if eap != nil {
		block, err := eapSettings(eap, password)
		if err != nil {
			return err
		}
		s["802-1x"] = block
		s["802-11-wireless-security"] = map[string]dbus.Variant{"key-mgmt": dbus.MakeVariant("wpa-eap")}
		return n.obj(conn).Call(nmSettConnIface+".Update", 0, s).Err
	}
	if km, _ := s["802-11-wireless-security"]["key-mgmt"].Value().(string); km == "wpa-eap" && s["802-1x"] != nil {
		s["802-1x"]["password"] = dbus.MakeVariant(password)
		return n.obj(conn).Call(nmSettConnIface+".Update", 0, s).Err
	}
	sec := s["802-11-wireless-security"]
	if sec == nil {
		sec = map[string]dbus.Variant{}
		s["802-11-wireless-security"] = sec
	}
	if _, ok := sec["key-mgmt"]; !ok {
		sec["key-mgmt"] = dbus.MakeVariant(keyMgmt)
	}
	sec["psk"] = dbus.MakeVariant(password)
	return n.obj(conn).Call(nmSettConnIface+".Update", 0, s).Err
}

// updateBand pins a saved wifi profile to one radio band so autoconnect stops
// re-picking the strongest BSS (2.4 GHz at range) after the user chose a
// specific access point.
func (n *networkState) updateBand(conn dbus.ObjectPath, band string) error {
	s, err := n.editableSettings(conn)
	if err != nil {
		return err
	}
	w := s["802-11-wireless"]
	if w == nil {
		w = map[string]dbus.Variant{}
		s["802-11-wireless"] = w
	}
	w["band"] = dbus.MakeVariant(band)
	return n.obj(conn).Call(nmSettConnIface+".Update", 0, s).Err
}

// updateAutoconnect flips a saved wifi profile's autoconnect so the machine
// stops (or resumes) rejoining that network on its own. Turning it off is what
// stops a device from silently associating with an SSID a rogue AP could spoof.
func (n *networkState) updateAutoconnect(conn dbus.ObjectPath, enabled bool) error {
	s, err := n.editableSettings(conn)
	if err != nil {
		return err
	}
	c := s["connection"]
	if c == nil {
		c = map[string]dbus.Variant{}
		s["connection"] = c
	}
	c["autoconnect"] = dbus.MakeVariant(enabled)
	return n.obj(conn).Call(nmSettConnIface+".Update", 0, s).Err
}

// bestApForSsid resolves the access point a connection should bind to. With a
// bssid it returns the AP whose HwAddress matches case-insensitively, so the
// caller can pin an exact band; otherwise it returns the strongest matching AP,
// so a dual-band SSID does not settle on its weaker 2.4 GHz radio. It returns
// "/" and nil when nothing matches, letting NetworkManager choose.
func (n *networkState) bestApForSsid(wifiDev dbus.ObjectPath, ssid, bssid string) (dbus.ObjectPath, *apInfo) {
	bestPath := dbus.ObjectPath("/")
	var best *apInfo
	for _, ap := range n.apPaths(wifiDev) {
		info := n.apInfo(ap)
		if info == nil || info.Ssid != ssid {
			continue
		}
		if bssid != "" {
			if strings.EqualFold(info.Bssid, bssid) {
				return ap, info
			}
			continue
		}
		if best == nil || info.Strength > best.Strength {
			bestPath, best = ap, info
		}
	}
	return bestPath, best
}

func (n *networkState) wifiDisconnect() error {
	wifiDev := n.deviceOfType(nmDeviceWifi)
	if wifiDev == "" {
		return fmt.Errorf("no wifi device")
	}
	return n.obj(wifiDev).Call(nmDeviceIface+".Disconnect", 0).Err
}

func (n *networkState) wifiForget(ssid string) error {
	if ssid == "" {
		return fmt.Errorf("empty ssid")
	}
	profiles := wifiProfiles(ssid, n.savedConnections())
	if len(profiles) == 0 {
		return fmt.Errorf("no saved network: %s", ssid)
	}
	var first error
	for _, c := range profiles {
		if err := n.obj(c.path).Call(nmSettConnIface+".Delete", 0).Err; err != nil && first == nil {
			first = err
		}
	}
	return first
}

// wifiSetAutoconnect flips autoconnect on every saved profile behind ssid,
// mirroring wifiForget's lookup by SSID: any profile left on still rejoins.
func (n *networkState) wifiSetAutoconnect(ssid string, enabled bool) error {
	if ssid == "" {
		return fmt.Errorf("empty ssid")
	}
	profiles := wifiProfiles(ssid, n.savedConnections())
	if len(profiles) == 0 {
		return fmt.Errorf("no saved network: %s", ssid)
	}
	var first error
	for _, c := range profiles {
		if err := n.updateAutoconnect(c.path, enabled); err != nil && first == nil {
			first = err
		}
	}
	return first
}

func (n *networkState) dnsFrame() map[string]any {
	servers := n.globalDnsServers()
	if servers == nil {
		servers = []string{}
	}
	return map[string]any{
		"provider": dnsProviderForServers(servers),
		"servers":  servers,
	}
}

func (n *networkState) globalDnsServers() []string {
	v, err := n.obj(nmPath).GetProperty(nmIface + ".GlobalDnsConfiguration")
	if err != nil {
		return nil
	}
	config, ok := v.Value().(map[string]dbus.Variant)
	if !ok {
		return nil
	}
	domainsValue, ok := config["domains"]
	if !ok {
		return nil
	}
	domains, ok := domainsValue.Value().(map[string]dbus.Variant)
	if !ok {
		return nil
	}
	defaultDomainValue, ok := domains["*"]
	if !ok {
		return nil
	}
	defaultDomain, ok := defaultDomainValue.Value().(map[string]dbus.Variant)
	if !ok {
		return nil
	}
	serversValue, ok := defaultDomain["servers"]
	if !ok {
		return nil
	}
	servers, _ := serversValue.Value().([]string)
	return servers
}

func (n *networkState) setDns(provider string, custom []string) error {
	args, err := dnsHelperArgs(provider, custom)
	if err != nil {
		return err
	}
	out, err := exec.Command(dnsHelperPath(), args...).CombinedOutput()
	if err != nil {
		message := strings.TrimSpace(string(out))
		if message == "" {
			message = err.Error()
		}
		return fmt.Errorf("DNS change failed: %s", message)
	}
	return nil
}

// wgSetActive activates or deactivates a WireGuard tunnel by UUID.
func (n *networkState) wgSetActive(uuid string, active bool) error {
	if uuid == "" {
		return fmt.Errorf("empty uuid")
	}
	if active {
		var conn dbus.ObjectPath
		if err := n.obj(nmSettingsPath).Call(nmSettingsIface+".GetConnectionByUuid", 0, uuid).Store(&conn); err != nil {
			return err
		}
		var out dbus.ObjectPath
		return n.obj(nmPath).Call(nmIface+".ActivateConnection", 0, conn, dbus.ObjectPath("/"), dbus.ObjectPath("/")).Store(&out)
	}
	if ac, ok := n.activeConnections()[uuid]; ok {
		return n.obj(nmPath).Call(nmIface+".DeactivateConnection", 0, ac).Err
	}
	return fmt.Errorf("tunnel not active: %s", uuid)
}

// vpnSetActive activates or deactivates a saved VPN profile by UUID. It
// refuses any other profile type, so the VPN switch can never take down Wi-Fi
// or Ethernet; the activation itself is the same call WireGuard uses.
func (n *networkState) vpnSetActive(uuid string, active bool) error {
	if uuid == "" {
		return fmt.Errorf("empty uuid")
	}
	if !isVpnProfile(uuid, n.savedConnections()) {
		return fmt.Errorf("not a VPN profile: %s", uuid)
	}
	return n.wgSetActive(uuid, active)
}

// wgDelete removes a saved WireGuard tunnel by UUID (the reveal's Delete action).
func (n *networkState) wgDelete(uuid string) error {
	if uuid == "" {
		return fmt.Errorf("empty uuid")
	}
	var conn dbus.ObjectPath
	if err := n.obj(nmSettingsPath).Call(nmSettingsIface+".GetConnectionByUuid", 0, uuid).Store(&conn); err != nil {
		return err
	}
	return n.obj(conn).Call(nmSettConnIface+".Delete", 0).Err
}

var importedUuid = regexp.MustCompile(`\(([0-9a-f-]{36})\)`)

// wgImportFile runs nmcli's WireGuard config importer, as the reference does
// (contract 06 sec 4), and returns the new profile's UUID.
func wgImportFile(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("empty path")
	}
	out, err := exec.Command("nmcli", "connection", "import", "type", "wireguard", "file", path).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("wireguard import failed: %s", strings.TrimSpace(string(out)))
	}
	m := importedUuid.FindStringSubmatch(string(out))
	if m == nil {
		return "", fmt.Errorf("wireguard import gave no profile: %s", strings.TrimSpace(string(out)))
	}
	return m[1], nil
}

// wgImport imports a tunnel and leaves it off. nmcli saves an imported
// tunnel with auto-connect on and brings it up at once, so a tunnel that
// routes everything would take over the machine's traffic the moment it was
// imported; it now waits to be switched on.
func (n *networkState) wgImport(path string) (string, error) {
	uuid, err := wgImportFile(path)
	if err != nil {
		return "", err
	}
	conn, err := n.connByUuid(uuid)
	if err != nil {
		return "", err
	}
	if err := n.updateAutoconnect(conn, false); err != nil {
		return uuid, err
	}
	if ac, up := n.activeConnections()[uuid]; up {
		if err := n.obj(nmPath).Call(nmIface+".DeactivateConnection", 0, ac).Err; err != nil {
			return uuid, err
		}
	}
	return uuid, nil
}

// --- typed property reads ---

func (n *networkState) boolProp(o dbus.BusObject, name string) bool {
	v, err := o.GetProperty(name)
	if err != nil {
		return false
	}
	b, _ := v.Value().(bool)
	return b
}

func (n *networkState) uintProp(o dbus.BusObject, name string) uint32 {
	v, err := o.GetProperty(name)
	if err != nil {
		return 0
	}
	u, _ := v.Value().(uint32)
	return u
}

func (n *networkState) byteProp(o dbus.BusObject, name string) byte {
	v, err := o.GetProperty(name)
	if err != nil {
		return 0
	}
	b, _ := v.Value().(byte)
	return b
}

func (n *networkState) stringProp(o dbus.BusObject, name string) string {
	v, err := o.GetProperty(name)
	if err != nil {
		return ""
	}
	s, _ := v.Value().(string)
	return s
}

func (n *networkState) pathProp(o dbus.BusObject, name string) dbus.ObjectPath {
	v, err := o.GetProperty(name)
	if err != nil {
		return ""
	}
	p, _ := v.Value().(dbus.ObjectPath)
	return p
}

func (n *networkState) pathSliceProp(o dbus.BusObject, name string) []dbus.ObjectPath {
	v, err := o.GetProperty(name)
	if err != nil {
		return nil
	}
	paths, _ := v.Value().([]dbus.ObjectPath)
	return paths
}

// --- pure helpers (unit-tested) ---

// nmActiveActivating is NMActiveConnectionState ACTIVATING.
const nmActiveActivating = 1

// vpnProfileFrames returns the saved VPN profiles in service order, each with
// its plugin's short name and, when active, whether it is still connecting and
// its IPv4 address. WireGuard profiles stay in the "wireguard" list.
func vpnProfileFrames(saved []savedConn, live map[string]vpnLive) []map[string]any {
	out := []map[string]any{}
	for _, c := range saved {
		if c.typ != "vpn" {
			continue
		}
		l, isActive := live[c.uuid]
		out = append(out, map[string]any{
			"uuid":        c.uuid,
			"name":        c.id,
			"service":     vpnServiceName(c.vpnService),
			"active":      isActive,
			"connecting":  isActive && l.connecting,
			"ip4":         l.ip4,
			"autoconnect": c.autoconnect,
		})
	}
	return out
}

// vpnServiceName shortens a vpn.service-type to the plugin's own name:
// "org.freedesktop.NetworkManager.openvpn" becomes "openvpn".
func vpnServiceName(service string) string {
	if i := strings.LastIndex(service, "."); i >= 0 {
		return service[i+1:]
	}
	return service
}

// isVpnProfile reports whether uuid names a saved profile of type vpn or
// wireguard.
func isVpnProfile(uuid string, saved []savedConn) bool {
	for _, c := range saved {
		if c.uuid == uuid {
			return c.typ == "vpn" || c.typ == "wireguard"
		}
	}
	return false
}

// firstAddress returns the first "address" entry of an IP4Config AddressData.
func firstAddress(data []map[string]dbus.Variant) string {
	for _, entry := range data {
		if a, ok := entry["address"].Value().(string); ok && a != "" {
			return a
		}
	}
	return ""
}

var (
	cloudflareDnsServers = []string{
		"1.1.1.1", "1.0.0.1",
		"2606:4700:4700::1111", "2606:4700:4700::1001",
	}
	googleDnsServers = []string{
		"8.8.8.8", "8.8.4.4",
		"2001:4860:4860::8888", "2001:4860:4860::8844",
	}
)

func dnsServersForSelection(provider string, custom []string) ([]string, error) {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "dhcp":
		return nil, nil
	case "cloudflare":
		return append([]string(nil), cloudflareDnsServers...), nil
	case "google":
		return append([]string(nil), googleDnsServers...), nil
	case "custom":
		servers := make([]string, 0, len(custom))
		seen := make(map[netip.Addr]struct{}, len(custom))
		for _, raw := range custom {
			addr, err := netip.ParseAddr(strings.TrimSpace(raw))
			if err != nil {
				return nil, fmt.Errorf("invalid DNS server %q", raw)
			}
			addr = addr.Unmap()
			if _, exists := seen[addr]; exists {
				continue
			}
			seen[addr] = struct{}{}
			servers = append(servers, addr.String())
		}
		if len(servers) == 0 {
			return nil, fmt.Errorf("enter at least one DNS server")
		}
		return servers, nil
	default:
		return nil, fmt.Errorf("unknown DNS provider %q", provider)
	}
}

func dnsHelperArgs(provider string, custom []string) ([]string, error) {
	normalized := strings.ToLower(strings.TrimSpace(provider))
	servers, err := dnsServersForSelection(normalized, custom)
	if err != nil {
		return nil, err
	}
	args := make([]string, 1, len(servers)+1)
	args[0] = normalized
	return append(args, servers...), nil
}

// dnsPackagedHelper is the installed helper path. A package var (not a literal)
// so a test can point it at an absent path and reach the dev-checkout fallbacks.
var dnsPackagedHelper = "/usr/bin/ryoku-dns"

func dnsHelperPath() string {
	// Prefer the packaged helper: the polkit rule is installed for it and it is
	// the real path on an installed box.
	if _, err := os.Stat(dnsPackagedHelper); err == nil {
		return dnsPackagedHelper
	}
	if shellDir != "" {
		return filepath.Join(shellDir, "..", "..", "system", "hardware", "network", "ryoku-dns")
	}
	if executable, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(executable), "ryoku-dns")
	}
	return "ryoku-dns"
}

func dnsProviderForServers(servers []string) string {
	switch {
	case len(servers) == 0:
		return "dhcp"
	case sameDnsServers(servers, cloudflareDnsServers):
		return "cloudflare"
	case sameDnsServers(servers, googleDnsServers):
		return "google"
	default:
		return "custom"
	}
}

func sameDnsServers(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for _, expected := range want {
		found := false
		for _, actual := range got {
			if actual == expected {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// decodeSsid turns the raw SSID bytes NetworkManager reports into a string.
func decodeSsid(b []byte) string {
	return string(b)
}

// bandForFrequency labels an access point's radio band from its centre
// frequency in MHz for the reveal: 2.4 GHz below 2500, 5 GHz through 5924,
// 6 GHz at or above 5925, and "" when the frequency is unknown.
func bandForFrequency(mhz int) string {
	switch {
	case mhz <= 0:
		return ""
	case mhz < 2500:
		return "2.4"
	case mhz < 5925:
		return "5"
	default:
		return "6"
	}
}

// nmBandForFrequency maps a frequency to NetworkManager's 802-11-wireless.band
// value: "bg" for 2.4 GHz, "a" for 5 GHz. It returns "" for 6 GHz and unknown
// frequencies because NM's band property has no portable 6 GHz value across the
// supported versions and writing an invalid one makes AddAndActivateConnection
// fail, so the caller must omit the key rather than guess.
func nmBandForFrequency(mhz int) string {
	switch bandForFrequency(mhz) {
	case "2.4":
		return "bg"
	case "5":
		return "a"
	default:
		return ""
	}
}

// apBandLock is the band to lock a profile to for ap, or "" for none.
// NetworkManager's iwd backend lists every network it is not joined to with a
// made-up BSSID (00:01:02:00:00:xx) at 2417 MHz, so a lock from that data
// would pin a 5 GHz network to 2.4 GHz, or to a band the listing never shows.
func apBandLock(ap *apInfo) string {
	if ap == nil || strings.HasPrefix(strings.ToLower(ap.Bssid), "00:01:02:00:00:") {
		return ""
	}
	return nmBandForFrequency(ap.Frequency)
}

// apFrame flattens an apInfo into the JSON object the QML reveal binds to.
func apFrame(a *apInfo) map[string]any {
	return map[string]any{
		"ssid":        a.Ssid,
		"strength":    a.Strength,
		"security":    a.Security,
		"bssid":       a.Bssid,
		"frequency":   a.Frequency,
		"band":        bandForFrequency(a.Frequency),
		"saved":       a.Saved,
		"active":      a.Active,
		"autoconnect": a.Autoconnect,
	}
}

// wifiProfiles returns every stored wifi profile that joins ssid. Profiles are
// matched by the SSID they join, never by name: NetworkManager names a second
// profile for an SSID "<ssid> 1", and an imported one can carry any name. A
// hotspot (mode ap) that shares the name is not a saved network.
func wifiProfiles(ssid string, saved []savedConn) []savedConn {
	var out []savedConn
	for _, c := range saved {
		if c.typ == "802-11-wireless" && c.ssid == ssid && c.mode != "ap" {
			out = append(out, c)
		}
	}
	return out
}

// ssidSaved reports whether a stored wifi profile matches ssid.
func ssidSaved(ssid string, saved []savedConn) bool {
	return len(wifiProfiles(ssid, saved)) > 0
}

// ssidAutoconnect reports whether any stored wifi profile behind ssid
// autoconnects (one that does still rejoins), defaulting to true
// (NetworkManager's own default) when a profile leaves the key unset. It is
// meaningful only for a saved network.
func ssidAutoconnect(ssid string, saved []savedConn) bool {
	for _, c := range wifiProfiles(ssid, saved) {
		if c.autoconnect {
			return true
		}
	}
	return false
}

// connectivityFromState maps an NMDeviceState to the three-state connectivity
// the reveal shows: 100 activated is Connected, the 40..90 prepare/config/
// need-auth/ip range is Connecting, everything else Disconnected.
func connectivityFromState(state uint32) string {
	switch {
	case state == 100:
		return "Connected"
	case state >= 40 && state < 100:
		return "Connecting"
	default:
		return "Disconnected"
	}
}

// apSecurity derives the reference SecurityType from an access point's flags.
// SAE means WPA3, an 802.1X key-mgmt bit means Enterprise, any RSN bit means
// WPA2, any WPA bit means WPA, the privacy bit alone means WEP, else open.
func apSecurity(flags, wpa, rsn uint32) string {
	const (
		privacy = 0x1
		km8021x = 0x200
		kmSae   = 0x400
	)
	switch {
	case rsn&kmSae != 0 || wpa&kmSae != 0:
		return "Wpa3"
	case rsn&km8021x != 0 || wpa&km8021x != 0:
		return "Enterprise"
	case rsn != 0:
		return "Wpa2"
	case wpa != 0:
		return "Wpa"
	case flags&privacy != 0:
		return "Wep"
	default:
		return "None"
	}
}

// keyMgmtForSecurity picks the key-mgmt for a fresh profile from the security
// apSecurity reports: "sae" for WPA3 so a WPA3-only network can be joined,
// "wpa-psk" for WPA2/WPA and anything unknown (the safe default).
func keyMgmtForSecurity(security string) string {
	if security == "Wpa3" {
		return "sae"
	}
	return "wpa-psk"
}

// eapConfig is an 802.1X (WPA-Enterprise) join: the account's username, the
// outer EAP method and the inner (phase 2) one, and the optional CA
// certificate and server domain that pin the network's RADIUS server.
type eapConfig struct {
	Identity string `json:"identity"`
	Method   string `json:"method"`
	Phase2   string `json:"phase2"`
	CaCert   string `json:"caCert"`
	Domain   string `json:"domain"`
}

var errNeedsIdentity = errors.New("this network needs a username: join it from Settings")

// eapSettings builds the 802-1x block for an enterprise join. PEAP with
// MSCHAPv2 is the default (eduroam and most campus networks); only the
// methods a username and password can answer are accepted.
func eapSettings(e *eapConfig, password string) (map[string]dbus.Variant, error) {
	if e.Identity == "" {
		return nil, errNeedsIdentity
	}
	method := e.Method
	if method == "" {
		method = "peap"
	}
	if method != "peap" && method != "ttls" {
		return nil, fmt.Errorf("unsupported EAP method %q (use peap or ttls)", method)
	}
	phase2 := e.Phase2
	if phase2 == "" {
		phase2 = "mschapv2"
	}
	switch phase2 {
	case "mschapv2", "mschap", "pap", "chap", "gtc", "md5":
	default:
		return nil, fmt.Errorf("unsupported phase 2 method %q", phase2)
	}
	block := map[string]dbus.Variant{
		"eap":         dbus.MakeVariant([]string{method}),
		"identity":    dbus.MakeVariant(e.Identity),
		"password":    dbus.MakeVariant(password),
		"phase2-auth": dbus.MakeVariant(phase2),
	}
	if e.CaCert != "" {
		if !filepath.IsAbs(e.CaCert) {
			return nil, fmt.Errorf("CA certificate path must be absolute")
		}
		// NetworkManager takes a certificate path as a NUL-terminated file:// URI
		block["ca-cert"] = dbus.MakeVariant([]byte("file://" + e.CaCert + "\x00"))
	}
	if e.Domain != "" {
		block["domain-suffix-match"] = dbus.MakeVariant(e.Domain)
	}
	return block, nil
}

// wifiConnectSettings builds a minimal NetworkManager profile for a fresh
// connection: an open network gets no security block; a passphrase adds a
// security block whose key-mgmt follows the AP's advertised security so
// WPA3-SAE joins as sae instead of being forced to wpa-psk; an enterprise
// network takes wpa-eap and the 802-1x block eapSettings builds, and refuses
// to fall back to a passphrase profile when no username came with it. A
// caller-supplied bssid pins the profile to the resolved AP's band so
// autoconnect keeps the chosen radio. hidden marks a network that does not
// broadcast its SSID, which is the only way NetworkManager will ever probe for
// it. Pure so the shape is unit-tested without a bus.
func wifiConnectSettings(ssid, password, bssid string, ap *apInfo, hidden bool, eap *eapConfig) (map[string]map[string]dbus.Variant, error) {
	wireless := map[string]dbus.Variant{
		"ssid": dbus.MakeVariant([]byte(ssid)),
		"mode": dbus.MakeVariant("infrastructure"),
	}
	if hidden {
		wireless["hidden"] = dbus.MakeVariant(true)
	}
	if bssid != "" && ap != nil {
		if band := apBandLock(ap); band != "" {
			wireless["band"] = dbus.MakeVariant(band)
		}
	}
	settings := map[string]map[string]dbus.Variant{
		"connection": {
			"id":   dbus.MakeVariant(ssid),
			"type": dbus.MakeVariant("802-11-wireless"),
		},
		"802-11-wireless": wireless,
	}
	if eap == nil && ap != nil && ap.Security == "Enterprise" {
		return nil, errNeedsIdentity
	}
	if eap != nil {
		block, err := eapSettings(eap, password)
		if err != nil {
			return nil, err
		}
		settings["802-1x"] = block
		settings["802-11-wireless-security"] = map[string]dbus.Variant{"key-mgmt": dbus.MakeVariant("wpa-eap")}
		return settings, nil
	}
	if password != "" {
		keyMgmt := "wpa-psk"
		if ap != nil {
			keyMgmt = keyMgmtForSecurity(ap.Security)
		}
		settings["802-11-wireless-security"] = map[string]dbus.Variant{
			"key-mgmt": dbus.MakeVariant(keyMgmt),
			"psk":      dbus.MakeVariant(password),
		}
	}
	return settings, nil
}
