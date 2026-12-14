package mobile

import (
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalRoutes(t *testing.T) {
	for _, tt := range []struct{ device, host, kind string }{
		{"wlan0", "192.168.1.4", "lan"}, {"enp1s0", "10.1.1.2", "lan"},
		{"eth0", "172.31.10.2", "lan"}, {"tailscale0", "100.93.3.4", "tailscale"},
		{"tailscale0", "10.1.2.3", ""}, {"eth0", "100.64.0.1", ""}, {"wlan0", "203.0.113.1", ""},
		{"docker0", "172.17.0.1", ""}, {"tun0", "10.4.1.2", ""}, {"wlan0", "fd00::1", ""},
	} {
		if got := classify(tt.device, netip.MustParseAddr(tt.host)); got != tt.kind {
			t.Errorf("%s %s: got %q", tt.device, tt.host, got)
		}
	}
	lan := route{networkAddress{"lan", "192.168.1.2"}, "wlan0", netip.MustParsePrefix("192.168.1.2/24")}
	vpn := route{networkAddress{"tailscale", "100.67.1.1"}, "tailscale0", netip.MustParsePrefix("100.67.1.1/32")}
	if !lan.accepts(netip.MustParseAddr("192.168.1.99")) || lan.accepts(netip.MustParseAddr("192.168.2.9")) ||
		!vpn.accepts(netip.MustParseAddr("100.100.4.5")) || vpn.accepts(netip.MustParseAddr("192.168.1.99")) {
		t.Fatal("unexpected route scope")
	}
}

func TestOnlyAdvertiseBoundHosts(t *testing.T) {
	f := setup(t)
	if err := f.change(func(st *state) error {
		st.Loopback = false
		st.Networks = []networkAddress{{"lan", "192.168.1.4"}, {"tailscale", "100.66.1.4"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	f.command("pair", "--host", "100.66.1.4")
	for _, host := range []string{"127.0.0.1", "10.0.2.2", "192.168.1.99", "203.0.113.1"} {
		if f.Run([]string{"pair", "--host", host}, io.Discard) == nil {
			t.Errorf("advertised %s", host)
		}
	}
	standalone := Service{Dir: t.TempDir() + "/mobile", Write: os.WriteFile}
	if standalone.Run([]string{"serve", "--listen", "0.0.0.0:0"}, io.Discard) == nil {
		t.Fatal("wildcard listener accepted")
	}
}

func TestPreviewRequiresNewConsent(t *testing.T) {
	f := setup(t)
	if err := os.WriteFile(filepath.Join(f.Dir, "state.json"), []byte(`{"clipboard":true,"keys":{}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if f.command("status")["preview"] != false {
		t.Fatal("older grant includes desktop preview")
	}
}
