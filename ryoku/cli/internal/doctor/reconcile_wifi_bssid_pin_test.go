package doctor

import (
	"errors"
	"strings"
	"testing"
)

func TestPlanWifiBssidPins(t *testing.T) {
	noRepair := func(pinnedBssidProfile) error { t.Fatal("repair must not run"); return nil }

	t.Run("no pins passes", func(t *testing.T) {
		r := planWifiBssidPins(nil, nil, true, noRepair)
		if r.status != recOK {
			t.Fatalf("status = %v, want ok", r.status)
		}
	})

	t.Run("unreadable profiles warn without repairing", func(t *testing.T) {
		r := planWifiBssidPins(nil, errors.New("no nmcli"), true, noRepair)
		if r.status != recWarn {
			t.Fatalf("status = %v, want warn", r.status)
		}
	})

	t.Run("pinned profile reports in check mode", func(t *testing.T) {
		pinned := []pinnedBssidProfile{{name: "Home 5G", bssid: "AA:BB:CC:DD:EE:FF"}}
		r := planWifiBssidPins(pinned, nil, true, noRepair)
		if r.status != recWouldFix || !strings.Contains(r.detail, "Home 5G") {
			t.Fatalf("result = %v %q", r.status, r.detail)
		}
	})

	t.Run("pinned profiles unpin in apply mode", func(t *testing.T) {
		pinned := []pinnedBssidProfile{
			{name: "Home 5G", bssid: "AA:BB:CC:DD:EE:FF"},
			{name: "Office", bssid: "11:22:33:44:55:66"},
		}
		var got []string
		r := planWifiBssidPins(pinned, nil, false, func(p pinnedBssidProfile) error {
			got = append(got, p.name)
			return nil
		})
		if r.status != recFixed || len(got) != 2 || got[0] != "Home 5G" || got[1] != "Office" {
			t.Fatalf("status=%v repaired=%v", r.status, got)
		}
	})

	t.Run("a failed unpin names the profile", func(t *testing.T) {
		pinned := []pinnedBssidProfile{{name: "Home 5G", bssid: "AA:BB:CC:DD:EE:FF"}}
		r := planWifiBssidPins(pinned, nil, false, func(pinnedBssidProfile) error { return errors.New("denied") })
		if r.status != recFailed || !strings.Contains(r.detail, "Home 5G") {
			t.Fatalf("result = %v %q", r.status, r.detail)
		}
	})
}

func TestWifiBssidTerseFields(t *testing.T) {
	got := terseFields(`Carlos\302\222s iPhone:802-11-wireless`)
	if len(got) != 2 || got[1] != "802-11-wireless" {
		t.Fatalf("fields = %q", got)
	}
	got = terseFields(`a\\b\:c:802-11-wireless`)
	if len(got) != 2 || got[0] != `a\b:c` {
		t.Fatalf("escaped fields = %q, want name `a\\b:c`", got)
	}
}

// Under iwd the shell's band locks came from NetworkManager's made-up 2417 MHz
// listing, so a band-only profile is cleared too, and only what is set is
// cleared. Under wpa_supplicant no band is listed, so a band lock stays.
func TestWifiBandPinUnderIwd(t *testing.T) {
	for _, tc := range []struct {
		p    pinnedBssidProfile
		want string
	}{
		{pinnedBssidProfile{name: "Gamez_EXT", band: "bg"}, "nmcli connection modify Gamez_EXT 802-11-wireless.band "},
		{pinnedBssidProfile{name: "Home", bssid: "AA:BB:CC:DD:EE:FF"}, "nmcli connection modify Home 802-11-wireless.bssid "},
		{pinnedBssidProfile{name: "Both", bssid: "AA:BB:CC:DD:EE:FF", band: "a"}, "nmcli connection modify Both 802-11-wireless.bssid  802-11-wireless.band "},
	} {
		if got := strings.Join(unpinArgs(tc.p), " "); got != tc.want {
			t.Errorf("unpinArgs(%+v) = %q, want %q", tc.p, got, tc.want)
		}
	}

	var got []pinnedBssidProfile
	r := planWifiBssidPins([]pinnedBssidProfile{{name: "M", band: "bg"}}, nil, false, func(p pinnedBssidProfile) error {
		got = append(got, p)
		return nil
	})
	if r.status != recFixed || len(got) != 1 || got[0].band != "bg" {
		t.Fatalf("status=%v repaired=%v", r.status, got)
	}

	for out, want := range map[string]bool{
		"[device]\nwifi.backend=iwd\n":            true,
		"[device]\nwifi.backend = iwd\n":          true,
		"[device]\nwifi.backend=wpa_supplicant\n": false,
		"[main]\nplugins=keyfile\n":               false,
		"[device]\n# wifi.backend=iwd\n":          false,
	} {
		if got := printConfigNamesIwd(out); got != want {
			t.Errorf("printConfigNamesIwd(%q) = %v, want %v", out, got, want)
		}
	}
}
