package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	i18n "ryoku-i18n"
)

// stubDgpu swaps the one seam the reconciler reads (the whole gathered state)
// for a fixture, restoring the real gatherer when the test ends. Every case is
// hermetic: no real /sys, DRM, PCI, or nvidia-smi is touched.
func stubDgpu(t *testing.T, s dgpuState) {
	t.Helper()
	orig := gatherDgpuState
	t.Cleanup(func() { gatherDgpuState = orig })
	gatherDgpuState = func() dgpuState { return s }
}

// The reconciler fires when the internal panel pins the discrete GPU awake, or
// when the panel is elsewhere, no output is attached to the dGPU, and the card
// still never sleeps. An attached dGPU output is expected load, not idle drain.
func TestDgpuPanelReconcile(t *testing.T) {
	cases := []struct {
		name      string
		state     dgpuState
		fires     bool
		remedyHas string
	}{
		{
			name:  "desktop stays silent",
			state: dgpuState{laptop: false},
		},
		{
			name:  "laptop with no discrete GPU stays silent",
			state: dgpuState{laptop: true, present: false},
		},
		{
			// Healthy hybrid: panel on the iGPU AND the dGPU actually sleeps.
			name:  "laptop with the panel on the iGPU stays silent",
			state: dgpuState{laptop: true, present: true, slot: "0000:01:00.0", panelOnDgpu: false, status: "suspended", suspended: 900},
		},
		{
			name:  "hybrid laptop whose dGPU has slept before stays silent",
			state: dgpuState{laptop: true, present: true, slot: "0000:01:00.0", panelOnDgpu: false, status: "active", suspended: 4200},
		},
		{
			name:  "laptop with the dGPU suspended stays silent",
			state: dgpuState{laptop: true, present: true, slot: "0000:01:00.0", panelOnDgpu: true, status: "suspended", suspended: 900},
		},
		{
			name:  "laptop dGPU awake but it has suspended before stays silent",
			state: dgpuState{laptop: true, present: true, slot: "0000:01:00.0", panelOnDgpu: true, status: "active", suspended: 120000},
		},
		{
			name:      "laptop with the panel on an awake, never-suspended dGPU fires",
			state:     dgpuState{laptop: true, present: true, slot: "0000:01:00.0", panelOnDgpu: true, dgpuOutputs: []string{"eDP-1"}, status: "active", suspended: 0, watts: 10.4},
			fires:     true,
			remedyHas: "ryoku-gpu-mux set hybrid",
		},
		{
			// The regression this branch exists for: the MUX was switched, the
			// panel moved off the dGPU, and the card still never sleeps. Runtime
			// D3 is on, so the remedy must point at real usage, never at killing
			// the compositor -- fine-grained mode tolerates an idle open device.
			name:      "hybrid laptop whose dGPU still never sleeps fires",
			state:     dgpuState{laptop: true, present: true, slot: "0000:01:00.0", panelOnDgpu: false, status: "active", suspended: 0, watts: 9.9, rtd3: "Enabled (fine-grained)", holders: []string{"Hyprland", "qs"}},
			fires:     true,
			remedyHas: "CUDA",
		},
		{
			name:      "hybrid laptop never sleeping with no readable draw still fires",
			state:     dgpuState{laptop: true, present: true, slot: "0000:01:00.0", panelOnDgpu: false, status: "active", suspended: 0, watts: -1, rtd3: "Enabled (fine-grained)"},
			fires:     true,
			remedyHas: "CUDA",
		},
		{
			// Driver says the feature is off: closing applications cannot help,
			// so the remedy has to be the module parameter instead.
			name:      "runtime D3 switched off in the driver fires with the module fix",
			state:     dgpuState{laptop: true, present: true, slot: "0000:01:00.0", panelOnDgpu: false, status: "active", suspended: 0, watts: 9.4, rtd3: "Disabled"},
			fires:     true,
			remedyHas: "NVreg_DynamicPowerManagement=0x02",
		},
		{
			// An unreadable status must not be read as a fault we cannot see, so
			// this still lands on the usage remedy rather than the module one.
			name:      "hybrid laptop never sleeping with unreadable rtd3 uses the usage remedy",
			state:     dgpuState{laptop: true, present: true, slot: "0000:01:00.0", panelOnDgpu: false, status: "active", suspended: 0, watts: -1, rtd3: ""},
			fires:     true,
			remedyHas: "CUDA",
		},
		{
			// Pre-Turing cards (e.g. Pascal) report "Not supported", so
			// NVreg_DynamicPowerManagement cannot help and no hint is shown.
			name:  "hybrid laptop whose GPU does not support runtime D3 stays silent",
			state: dgpuState{laptop: true, present: true, slot: "0000:01:00.0", panelOnDgpu: false, status: "active", suspended: 0, watts: 5.0, rtd3: "Not supported"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stubDgpu(t, tc.state)
			got := reconcileDgpuPanel(true)
			if tc.fires {
				if got.status != recNote {
					t.Fatalf("expected a note, got %v (%s)", got.status, got.detail)
				}
				if !strings.Contains(got.remedy, tc.remedyHas) {
					t.Errorf("remedy must name %q, got %q", tc.remedyHas, got.remedy)
				}
				return
			}
			if got.status != recOK {
				t.Errorf("expected ok, got %v (%s)", got.status, got.detail)
			}
		})
	}
}

func TestDgpuExternalOutputExplainsNeverSuspendedCard(t *testing.T) {
	got := planDgpuPanel(dgpuState{
		laptop:      true,
		present:     true,
		slot:        "0000:01:00.0",
		panelOnDgpu: false,
		dgpuOutputs: []string{"HDMI-A-1"},
		status:      "active",
		suspended:   0,
		watts:       4.7,
		rtd3:        "Enabled (fine-grained)",
		holders:     []string{"Hyprland", "Xwayland"},
	})

	if got.status != recOK {
		t.Fatalf("expected an informational result, got %v (%s)", got.status, got.detail)
	}
	want := "the discrete GPU is driving HDMI-A-1 and drawing 4.7 W; it cannot runtime-suspend while that display is attached"
	if got.detail != want {
		t.Fatalf("detail = %q, want %q", got.detail, want)
	}
	if got.remedy != "" {
		t.Errorf("an attached dGPU display needs no idle-drain remedy, got %q", got.remedy)
	}
	for _, process := range []string{"Hyprland", "Xwayland"} {
		if strings.Contains(got.detail, process) {
			t.Errorf("expected display must not blame %s: %q", process, got.detail)
		}
	}
}

func TestDgpuRtd3OffFixMatchesHost(t *testing.T) {
	t.Run("Arch names the rebuild this box uses", func(t *testing.T) {
		t.Setenv("RYOKU_HOST_PKGMGR", "pacman")
		hint := bootImageRebuildHint
		t.Cleanup(func() { bootImageRebuildHint = hint })
		bootImageRebuildHint = func() string { return "sudo limine-mkinitcpio" }

		want := "the NVIDIA driver reports runtime D3 power management off for this card, so it can never power down. Enable fine-grained control with `NVreg_DynamicPowerManagement=0x02` in a /etc/modprobe.d/nvidia.conf `options nvidia` line, rebuild the initramfs (`sudo limine-mkinitcpio`), and reboot."
		if got := dgpuRtd3OffFix(); got != want {
			t.Errorf("Arch repair advice changed:\ngot:  %q\nwant: %q", got, want)
		}
	})

	t.Run("Void uses XBPS and dracut advice", func(t *testing.T) {
		t.Setenv("RYOKU_HOST_PKGMGR", "xbps")

		got := dgpuRtd3OffFix()
		for _, want := range []string{"XBPS", "xbps-reconfigure", "dracut"} {
			if !strings.Contains(got, want) {
				t.Errorf("Void repair advice must mention %q: %q", want, got)
			}
		}
		if strings.Contains(got, "mkinitcpio") {
			t.Errorf("Void repair advice must not mention mkinitcpio: %q", got)
		}
	})
}

// A measured draw is quoted; an unreadable one is never turned into a made-up
// wattage.
func TestDgpuPanelWattageOnlyWhenMeasured(t *testing.T) {
	measured := planDgpuPanel(dgpuState{laptop: true, present: true, slot: "0000:01:00.0", panelOnDgpu: true, status: "active", suspended: 0, watts: 10.4})
	if !strings.Contains(measured.detail, "10.4 W") {
		t.Errorf("a measured draw must appear in the detail, got %q", measured.detail)
	}
	unread := planDgpuPanel(dgpuState{laptop: true, present: true, slot: "0000:01:00.0", panelOnDgpu: true, status: "active", suspended: 0, watts: -1})
	if unread.status != recNote {
		t.Fatalf("still a note when the draw is unreadable, got %v", unread.status)
	}
	if strings.Contains(unread.detail, " W") {
		t.Errorf("an unreadable draw must not fabricate a wattage, got %q", unread.detail)
	}
}

func TestDgpuPanelDetailUsesOneTranslatableSentence(t *testing.T) {
	got := dgpuNeverSuspendedDetail(dgpuState{
		watts: 13.3, rtd3: "Enabled (fine-grained)", holders: []string{"Hyprland", "Xwayland", "qs"},
	})
	want := "the discrete GPU does not drive the panel yet has never runtime-suspended and is drawing 13.3 W, with the card open in Hyprland, Xwayland, qs"
	if got != want {
		t.Fatalf("detail = %q, want %q", got, want)
	}
}

func TestDgpuPanelDetailTranslatesAsOneSentence(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("RYOKU_I18N_DIR", root)
	key := "the discrete GPU does not drive the panel yet has never runtime-suspended and is drawing %.1f W, with the card open in %s"
	body := `{"` + key + `":"die separate GPU steuert das Panel nicht, hat noch nie geschlafen und zieht %.1f W, geöffnet in: %s"}`
	if err := os.WriteFile(filepath.Join(root, "de.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	i18n.Use("de")
	t.Cleanup(func() { i18n.Use("en") })

	got := dgpuNeverSuspendedDetail(dgpuState{watts: 13.3, holders: []string{"Xwayland", "qs"}})
	if got != "die separate GPU steuert das Panel nicht, hat noch nie geschlafen und zieht 13.3 W, geöffnet in: Xwayland, qs" {
		t.Fatalf("detail = %q", got)
	}
}

func TestDgpuCanSuspend(t *testing.T) {
	cases := []struct {
		status    string
		suspended int64
		want      bool
	}{
		{"active", 0, false},     // pinned awake, never slept -> not suspendable
		{"suspended", 0, true},   // asleep now
		{"active", 120000, true}, // awake but has slept before
		{"active", -1, true},     // suspend time unreadable -> treat as suspendable
	}
	for _, c := range cases {
		if got := dgpuCanSuspend(c.status, c.suspended); got != c.want {
			t.Errorf("dgpuCanSuspend(%q, %d) = %v, want %v", c.status, c.suspended, got, c.want)
		}
	}
}

func TestDgpuConnectorParsing(t *testing.T) {
	if !isCardName("card0") || !isCardName("card1") {
		t.Error("cardN must be recognized as a card node")
	}
	for _, bad := range []string{"card0-eDP-1", "renderD128", "controlD64", "card", "cardX"} {
		if isCardName(bad) {
			t.Errorf("%q must not be a card node", bad)
		}
	}
	if got := connectorCard("card1-eDP-1"); got != "card1" {
		t.Errorf("connectorCard(card1-eDP-1) = %q, want card1", got)
	}
	if got := connectorCard("card0-DP-2"); got != "card0" {
		t.Errorf("connectorCard(card0-DP-2) = %q, want card0", got)
	}
	if got := connectorCard("card0"); got != "" {
		t.Errorf("a bare card node is not a connector, got %q", got)
	}
	if got := connectorCard("renderD128"); got != "" {
		t.Errorf("a render node is not a connector, got %q", got)
	}
}

func TestDgpuParseUevent(t *testing.T) {
	body := "DRIVER=nvidia\nPCI_SLOT_NAME=0000:01:00.0\nMODALIAS=pci:v000010DE\n"
	driver, slot := parseUevent(body)
	if driver != "nvidia" || slot != "0000:01:00.0" {
		t.Errorf("parseUevent = (%q, %q), want (nvidia, 0000:01:00.0)", driver, slot)
	}
	if d, s := parseUevent(""); d != "" || s != "" {
		t.Errorf("empty uevent must yield empties, got (%q, %q)", d, s)
	}
}

func TestDgpuAllConnectorsOnDgpu(t *testing.T) {
	if allConnectorsOnDgpu("card1", nil) {
		t.Error("no connected connector must not read as panel-on-dGPU")
	}
	if !allConnectorsOnDgpu("card1", []connectorInfo{{card: "card1", output: "eDP-1"}}) {
		t.Error("the sole connected connector on the dGPU is panel-on-dGPU")
	}
	connected := []connectorInfo{
		{card: "card1", output: "HDMI-A-1"},
		{card: "card2", output: "eDP-1"},
	}
	if allConnectorsOnDgpu("card1", connected) {
		t.Error("a connector on the iGPU means the panel is not solely on the dGPU")
	}
	outputs := outputsOnCard("card1", connected)
	if len(outputs) != 1 || outputs[0] != "HDMI-A-1" {
		t.Errorf("outputsOnCard(card1) = %v, want [HDMI-A-1]", outputs)
	}
}

func TestDgpuDiscreteCard(t *testing.T) {
	cards := map[string]cardInfo{
		"card0": {driver: "amdgpu", slot: "0000:65:00.0"},
		"card1": {driver: "nvidia", slot: "0000:01:00.0"},
	}
	name, info, ok := discreteCard(cards)
	if !ok || name != "card1" || info.slot != "0000:01:00.0" {
		t.Errorf("discreteCard picked (%q, %+v, %v), want card1 / nvidia slot", name, info, ok)
	}
	if _, _, ok := discreteCard(map[string]cardInfo{"card0": {driver: "amdgpu"}}); ok {
		t.Error("a single amdgpu iGPU must not be read as a discrete GPU")
	}
}

// The driver's own runtime-D3 verdict is what separates "the feature is off" from
// "something is using the card", so the parse has to survive the real procfs
// layout (indented sub-keys, a blank line, other sections).
func TestParseRuntimeD3(t *testing.T) {
	body := `Runtime D3 status:          Enabled (fine-grained)
Tegra iGPU Rail-Gating:     Disabled
Video Memory:               Active

GPU Hardware Support:
 Video Memory Self Refresh: Supported
 Video Memory Off:          Supported
`
	if got := parseRuntimeD3(body); got != "Enabled (fine-grained)" {
		t.Errorf("parseRuntimeD3 = %q, want %q", got, "Enabled (fine-grained)")
	}
	if got := parseRuntimeD3("Runtime D3 status: Disabled\n"); got != "Disabled" {
		t.Errorf("parseRuntimeD3 = %q, want Disabled", got)
	}
	if got := parseRuntimeD3("Video Memory: Active\n"); got != "" {
		t.Errorf("a body without the key must yield \"\", got %q", got)
	}
	if got := parseRuntimeD3(""); got != "" {
		t.Errorf("an empty body must yield \"\", got %q", got)
	}
}

// An unreadable status must never be reported as a fault: we do not invent a
// defect we cannot observe.
func TestRtd3Off(t *testing.T) {
	for _, v := range []string{
		"Enabled (fine-grained)",
		"Enabled (coarse-grained)",
		"",
		"Not supported",
		"not supported (pre-Turing)",
		"  NOT SUPPORTED",
	} {
		if rtd3Off(v) {
			t.Errorf("rtd3Off(%q) = true, want false", v)
		}
	}
	for _, v := range []string{"Disabled"} {
		if !rtd3Off(v) {
			t.Errorf("rtd3Off(%q) = false, want true", v)
		}
	}
}

// #1363: runtime D3 starts at Turing, so an older card gets no hint about it.
func TestDgpuPreTuring(t *testing.T) {
	for name, old := range map[string]bool{
		"01:00.0 3D controller: NVIDIA Corporation GP107GLM [Quadro P2000 Mobile]":               true,
		"01:00.0 3D controller: NVIDIA Corporation GM107M [GeForce GTX 950M]":                    true,
		"01:00.0 VGA compatible controller: NVIDIA Corporation TU117M [GeForce GTX 1650 Mobile]": false,
		"01:00.0 VGA compatible controller: NVIDIA Corporation GA106M [GeForce RTX 3060]":        false,
		"00:02.0 VGA compatible controller: Intel Corporation GP107 lookalike":                   false,
	} {
		if got := preTuringNvidia(name); got != old {
			t.Errorf("preTuringNvidia(%q) = %v, want %v", name, got, old)
		}
	}
	res := planDgpuPanel(dgpuState{laptop: true, present: true, preTuring: true, rtd3: "Disabled by default", suspended: 0, status: "active"})
	if res.remedy != "" || res.status != okRes("").status {
		t.Errorf("a pre-Turing card must pass with nothing to do, got %+v", res)
	}
}
