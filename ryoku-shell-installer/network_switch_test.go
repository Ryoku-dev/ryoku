package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// switchNetworkLines runs the NetworkManager switch dry and returns what it
// would have run, one DRYRUN line each.
func switchNetworkLines(t *testing.T, f *facts) []string {
	t.Helper()
	e := &engine{f: f, p: defaultPlan(f), dry: true, events: make(chan any, 64)}
	if err := switchNetworkStack(e); err != nil {
		t.Fatal(err)
	}
	close(e.events)
	var lines []string
	for ev := range e.events {
		if l, ok := ev.(evLine); ok {
			lines = append(lines, l.line)
		}
	}
	return lines
}

func linesContain(lines []string, s string) bool {
	for _, l := range lines {
		if strings.Contains(l, s) {
			return true
		}
	}
	return false
}

func switchItem(f *facts) (planItem, bool) {
	for _, it := range buildItems(f, defaultPlan(f)) {
		if it.label == "Switch to NetworkManager" {
			return it, true
		}
	}
	return planItem{}, false
}

// A box whose NetworkManager already works must not be moved to iwd: the
// switch stays off and no wifi.backend pin is written.
func TestSwitchNetworkLeavesWorkingNetworkManagerAlone(t *testing.T) {
	t.Setenv("RYOKU_HOST_INIT", "systemd")
	f := &facts{nmEnabled: true}
	if defaultPlan(f).switchNet {
		t.Fatal("switchNet is on for a box that already runs NetworkManager")
	}
	if _, shown := switchItem(f); shown {
		t.Fatal("the plan shows a NetworkManager switch that has nothing to do")
	}
	if lines := switchNetworkLines(t, f); linesContain(lines, "wifi.backend") {
		t.Fatalf("pinned a Wi-Fi backend on a working NetworkManager: %q", lines)
	}
}

// NM enabled beside another stack: the other stack goes, the backend stays,
// unless NetworkManager is already on iwd.
func TestSwitchNetworkKeepsLiveBackend(t *testing.T) {
	t.Setenv("RYOKU_HOST_INIT", "systemd")
	for _, tc := range []struct {
		backend string
		pin     bool
	}{{"", false}, {"wpa_supplicant", false}, {"iwd", true}} {
		f := &facts{nmEnabled: true, nmBackend: tc.backend, otherNet: []string{"systemd-networkd.service"}}
		lines := switchNetworkLines(t, f)
		if !linesContain(lines, "systemctl disable systemd-networkd.service") {
			t.Fatalf("backend %q: other stack not disabled: %q", tc.backend, lines)
		}
		if got := linesContain(lines, "wifi.backend=iwd"); got != tc.pin {
			t.Fatalf("backend %q: iwd pin = %v, want %v: %q", tc.backend, got, tc.pin, lines)
		}
	}
}

func TestSwitchNetworkPinsIwdWhenEnablingNetworkManager(t *testing.T) {
	t.Setenv("RYOKU_HOST_INIT", "systemd")
	f := &facts{otherNet: []string{"systemd-networkd.service"}}
	item, shown := switchItem(f)
	if !shown || !defaultPlan(f).switchNet {
		t.Fatal("enabling NetworkManager must be a visible, default-on plan item")
	}
	if !strings.Contains(item.detail, "(at reboot)") || !strings.Contains(item.detail, "iwd") {
		t.Fatalf("detail = %q", item.detail)
	}
	lines := switchNetworkLines(t, f)
	for _, want := range []string{"systemctl enable NetworkManager.service", "wifi.backend=iwd"} {
		if !linesContain(lines, want) {
			t.Fatalf("missing %q in %q", want, lines)
		}
	}
	if linesContain(lines, "wifi-iwd.enabled") {
		t.Fatalf("systemd host got the runit iwd marker: %q", lines)
	}

	// No other stack and no NetworkManager: the switch still has work, so it shows.
	if _, shown := switchItem(&facts{}); !shown {
		t.Fatal("a box without NetworkManager hides the switch that enables it")
	}
}

// Void: iwd only runs while the marker exists, so pinning iwd without it
// leaves NetworkManager with no Wi-Fi after the reboot.
func TestSwitchNetworkRunitMarksIwdForSupervision(t *testing.T) {
	t.Setenv("RYOKU_HOST_INIT", "runit")
	f := &facts{distro: voidLinux, otherNet: []string{"dhcpcd", "wpa_supplicant"}}
	item, shown := switchItem(f)
	if !shown || strings.Contains(item.detail, "at reboot") || !strings.Contains(item.detail, "during the install") {
		t.Fatalf("runit stops the services now; detail = %q", item.detail)
	}
	lines := switchNetworkLines(t, f)
	for _, want := range []string{"wifi.backend=iwd", "mkdir -p /var/lib/ryoku", "touch /var/lib/ryoku/wifi-iwd.enabled", "svc reconcile --system"} {
		if !linesContain(lines, want) {
			t.Fatalf("missing %q in %q", want, lines)
		}
	}

	// NetworkManager already on wpa_supplicant: no pin, no marker.
	f = &facts{distro: voidLinux, nmEnabled: true, nmBackend: "wpa_supplicant", otherNet: []string{"dhcpcd"}}
	if lines := switchNetworkLines(t, f); linesContain(lines, "wifi-iwd.enabled") || linesContain(lines, "wifi.backend") {
		t.Fatalf("kept backend but still pinned or marked: %q", lines)
	}
}

func TestNMWifiBackendFollowsMergeOrder(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := nmWifiBackend(root); got != "" {
		t.Fatalf("no config: %q", got)
	}
	write("etc/NetworkManager/NetworkManager.conf", "[device]\nwifi.backend=iwd\n")
	if got := nmWifiBackend(root); got != "iwd" {
		t.Fatalf("NetworkManager.conf: %q", got)
	}
	write("usr/lib/NetworkManager/conf.d/20-backend.conf", "[device]\nwifi.backend = wpa_supplicant\n")
	if got := nmWifiBackend(root); got != "wpa_supplicant" {
		t.Fatalf("drop-in must beat NetworkManager.conf: %q", got)
	}
	write("etc/NetworkManager/conf.d/20-backend.conf", "[device]\nwifi.backend=iwd\n")
	if got := nmWifiBackend(root); got != "iwd" {
		t.Fatalf("/etc must hide the same name in /usr/lib: %q", got)
	}
	write("etc/NetworkManager/conf.d/90-later.conf", "[device]\nwifi.backend=wpa_supplicant\n")
	if got := nmWifiBackend(root); got != "wpa_supplicant" {
		t.Fatalf("the later file name wins: %q", got)
	}
}
