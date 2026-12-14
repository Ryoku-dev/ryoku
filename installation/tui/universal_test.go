package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	wm "ryoku-wm"
)

func universalHarness(t *testing.T) bridgeHarness {
	t.Helper()
	dir := t.TempDir()
	old := variantMarkerPath
	t.Cleanup(func() { variantMarkerPath = old })
	variantMarkerPath = filepath.Join(dir, "variant")
	for file, data := range map[string]string{"variant": "universal\n", ".payload": "channel=testing\nmode=online\n"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return newBridgeHarness(t, "echo @@RYOKU_DONE\n")
}

func TestUniversalBridgeInstallsEveryOfferedPair(t *testing.T) {
	h := universalHarness(t)
	f := h.facts(t)
	if !f.Universal || f.Target != "" || f.Variant != variantUniversal || f.Offline || len(f.Disks) > 0 || len(f.Choices) > 0 {
		t.Fatalf("unselected target leaked edition settings: variant=%q target=%q", f.Variant, f.Target)
	}
	var ids []string
	for _, target := range f.Targets {
		ids = append(ids, target.ID)
		t.Run(target.ID, func(t *testing.T) {
			if target.Distro == "" || target.KernelLabel == "" || target.Detail == "" {
				t.Fatal("unnamed target")
			}
			extra := map[string]any{"target": target.ID, "compositor": wm.ProviderUmbriel}
			if target.Variant == variantNixOS {
				extra["confirmDisk"] = bridgeTestDisk
			}
			msgs := h.run(t, map[string]any{"id": 1, "op": "facts", "target": target.ID}, map[string]any{"id": 2, "op": "install", "answers": bridgeAnswersFor(extra)})
			if len(msgs) < 3 || msgs[0]["ok"] != true || msgs[1]["ok"] != true || msgs[len(msgs)-1]["event"] != "done" {
				t.Fatalf("handoff failed: %v", msgs[len(msgs)-1])
			}
			raw, _ := json.Marshal(msgs[0]["result"])
			var got bridgeFacts
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatal(err)
			}
			if got.Target != target.ID || got.Kernel != target.Kernel || got.Variant != target.Variant || len(got.Disks) != 1 || got.Offline {
				t.Fatalf("wrong facts for %s", target.ID)
			}
			env := h.backendEnv(t)
			for _, want := range []string{"RYOKU_DRYRUN=1", "RYOKU_UNIVERSAL=1", "RYOKU_ONLINE=1", "RYOKU_KERNEL=" + target.Kernel, "RYOKU_VARIANT=" + target.Variant, "RYOKU_COMPOSITOR=" + wm.ProviderUmbriel} {
				if !envHas(env, want) {
					t.Errorf("missing %q", want)
				}
			}
			if target.Variant == variantNixOS {
				d := got.Disks[0]
				if !d.Ack.Whole || d.Alongside.Possible || len(d.Layouts) != 0 || len(got.Choices["file-manager"]) != 0 || len(got.Choices["browser"]) != 2 || len(got.Choices["login-shell"]) != 2 || got.Gaming.Offered || len(got.Profiles) > 0 {
					t.Fatal("NixOS offers unsupported options")
				}
				if !envHas(env, "RYOKU_CONFIRM_DISK="+bridgeTestDisk) || !envHas(env, "RYOKU_WIPE_CONFIRMED=1") || !envHas(env, "RYOKU_NIX_APPS=prompt,fastfetch,yazi,cli-tools,pavucontrol,songrec,openrgb,upscale,gamescope,gamemode,mangohud,vm,mise") {
					t.Fatal("NixOS app defaults or disk acknowledgment missing")
				}
			}
		})
	}
	if !slices.Equal(ids, []string{"plain-linux", "plain-linux-cachyos", "cachyos-linux-cachyos", "void-linux", "void-linux-cachyos", "nixos-default", "nixos-latest", "nixos-zen"}) {
		t.Fatalf("unexpected target choices %v", ids)
	}
}

func TestStableImageOffersNixOSOnceItIsPublished(t *testing.T) {
	h := universalHarness(t)
	stamp := filepath.Join(filepath.Dir(variantMarkerPath), ".payload")
	if err := os.WriteFile(stamp, []byte("channel=stable\nmode=online\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	published, old := false, probeStableNixOS
	t.Cleanup(func() { probeStableNixOS = old; stableNixOS.Store(false) })
	probeStableNixOS = func() bool { return published }
	for _, published = range []bool{false, true} {
		targets := h.facts(t).Targets
		offered := slices.ContainsFunc(targets, func(t onlineTarget) bool { return t.Variant == variantNixOS })
		_, accepted := findTarget("nixos-default")
		if offered != published || accepted != published || len(targets) < 5 {
			t.Fatalf("published=%v: stable image offers %v", published, targets)
		}
	}
}

func TestUniversalRejectsMismatchedOrUnsafePlans(t *testing.T) {
	h := universalHarness(t)
	facts := func(id string) any { return map[string]any{"id": 1, "op": "facts", "target": id} }
	install := func(overrides map[string]any) any {
		return map[string]any{"id": 2, "op": "install", "answers": bridgeAnswersFor(overrides)}
	}
	reject := func(reqs ...any) {
		t.Helper()
		msgs := h.run(t, reqs...)
		if msgs[len(msgs)-1]["ok"] != false {
			t.Fatal("unsafe plan was not rejected")
		}
		if _, err := os.Stat(h.envFile); !os.IsNotExist(err) {
			t.Fatal("backend launched for invalid answers")
		}
	}
	reject(install(nil))
	reject(facts("cachyos-linux"))
	reject(facts("void-linux"), install(map[string]any{"target": "plain-linux"}))
	reject(facts("plain-linux"), install(map[string]any{"target": "plain-linux", "kernel": "linux-cachyos"}))
	reject(facts("void-linux"), install(map[string]any{"target": "void-linux", "compositor": wm.ProviderHyprland}))
	for key, value := range map[string]any{
		"strategy": "alongside", "confirmDisk": "/dev/other", "encrypt": true, "rootMode": "password", "browser": "none", "loginShell": "bash", "fileManager": "nautilus",
		"components": map[string]bool{"codex": true}, "people": []map[string]string{{"username": "extra"}}, "layout": map[string]int{"swapGiB": 8},
	} {
		overrides := map[string]any{"target": "nixos-zen", "confirmDisk": bridgeTestDisk}
		overrides[key] = value
		reject(facts("nixos-zen"), install(overrides))
	}
	reject(facts("nixos-latest"), install(map[string]any{"target": "nixos-latest", "wipeConfirmed": true}))
	bridgeDiskBytes = func(string) int64 { return 39 << 30 }
	reject(facts("nixos-default"), install(map[string]any{"target": "nixos-default", "confirmDisk": bridgeTestDisk}))
	stubGamingProbes(t, false, true)
	reject(facts("plain-linux"), install(map[string]any{"target": "plain-linux"}))
	msg := h.run(t, map[string]any{"id": 3, "op": "network"})[0]
	if msg["result"].(map[string]any)["online"] != false {
		t.Fatal("wired refresh missed network change")
	}
}

func TestUniversalTextPickerAndNixConfirmation(t *testing.T) {
	h := universalHarness(t)
	m := h.base
	m.state, m.idx = "wizard", flowIndex(m.flow, "target")
	if m.idx <= 0 || m.flow[m.idx-1].key != "network" || m.idx != len(m.flow)-1 {
		t.Fatal("wizard can pass the picker without choosing a target")
	}
	old := nerd
	t.Cleanup(func() { nerd = old })
	for _, nerd = range []bool{false, true} {
		for _, size := range gridSizes {
			m.w, m.h = size[0], size[1]
			m.loadStep()
			m.enterPos = 1
			frame := m.fittedFrame()
			if w, h := frameBox(frame); w > m.w || h > m.h || !strings.Contains(stripSGR(frame), "Arch Linux") {
				t.Errorf("missing or oversized picker at %v", size)
			}
		}
	}
	m.picks["keyboard"] = "de"
	for _, id := range []string{"void-linux", "plain-linux-cachyos", "nixos-latest"} {
		m.idx = flowIndex(m.flow, "target")
		m.loadStep()
		m.wipeStage, m.pwHash, m.keep = 2, "stale", map[string]bool{"codex": true}
		for i, item := range m.pick.items {
			if item.key == id {
				got, _ := m.onKey(string(rune('1' + i)))
				m = got.(model)
				break
			}
		}
		if !m.targetValid() || m.target.ID != id || m.picks["keyboard"] != "de" || m.wipeStage != 0 || m.pwHash != "" || m.keep != nil {
			t.Fatalf("target switch retained incompatible choices: %s", id)
		}
	}
	for _, key := range []string{"file-manager", "profile", "gpu", "disk", "partitions", "root-account", "other-people", "encryption"} {
		if m.stepActive(flowIndex(m.flow, key)) {
			t.Errorf("NixOS exposes %s", key)
		}
	}
	m.hwBIOS = true
	m.diskDev, m.diskTotal, m.picks["disk"] = bridgeTestDisk, 40, "whole"
	m.picks["username"] = "owner"
	m.pwHash = sha512Crypt("fixture", "salt")
	m.idx = flowIndex(m.flow, "review")
	m.loadStep()
	m.yes = true
	got, _ := m.onKey("enter")
	m = got.(model)
	if m.wipeStage != 1 || m.biosBlocked() {
		t.Fatal("BIOS NixOS needs a whole-disk confirmation")
	}
	m.eraseInput = "/dev/wrong"
	for _, size := range gridSizes {
		m.w, m.h, m.enterPos = size[0], size[1], 1
		frame := stripSGR(m.fittedFrame())
		if !strings.Contains(frame, "Type "+bridgeTestDisk) || !strings.Contains(frame, m.eraseInput) {
			t.Errorf("missing path or input field at %v:\n%s", size, frame)
		}
	}
	m.eraseInput = "ERASE"
	got, _ = m.onKey("enter")
	m = got.(model)
	if m.state != "wizard" || m.wipeStage != 1 {
		t.Fatal("generic erase bypassed exact confirmation")
	}
	m.eraseInput = ""
	for _, key := range bridgeTestDisk {
		got, _ = m.onKey(string(key))
		m = got.(model)
	}
	got, _ = m.onKey("enter")
	m = got.(model)
	if m.state != "install" || m.istream == nil {
		t.Fatal("exact path did not start a dry run")
	}
	<-m.istream.procDone
	env := h.backendEnv(t)
	if !envHas(env, "RYOKU_CONFIRM_DISK="+bridgeTestDisk) || !envHas(env, "RYOKU_KERNEL=latest") || !envHas(env, "RYOKU_FIRMWARE_MODE=bios") {
		t.Fatal("NixOS console handoff failed")
	}
}

func TestUniversalNixKeyboardGateAndRestore(t *testing.T) {
	t.Setenv("RYOKU_KB_PRESET", "dvorak")
	h := universalHarness(t)
	m := h.base
	if m.cur().key != "locale" || flowIndex(m.flow, "keyboard") < 0 {
		t.Fatal("preset hid the only way to change keyboard")
	}
	m.idx = flowIndex(m.flow, "target")
	m.loadStep()
	if !m.pick.disabled["nixos-default"] || m.pick.disabled["plain-linux"] {
		t.Fatal("keyboard variant did not restrict only NixOS")
	}
	m.picks["keyboard"] = "us"
	m.loadStep()
	for _, opt := range m.pick.items {
		if opt.key == "nixos-default" && (m.pick.disabled[opt.key] || !strings.Contains(opt.hint, "whole disk")) {
			t.Fatal("NixOS is still restricted after selecting a base layout")
		}
	}
	selectNix := map[string]any{"id": 1, "op": "facts", "target": "nixos-default", "keymap": "dvorak"}
	if msg := h.run(t, selectNix)[0]; msg["ok"] != false || !strings.Contains(msg["error"].(string), "Keyboard") {
		t.Fatal("NixOS selection accepted incompatible layout")
	}
	delete(selectNix, "keymap")
	msgs := h.run(t, selectNix, map[string]any{"id": 2, "op": "install", "answers": bridgeAnswersFor(map[string]any{"keymap": "dvorak", "target": "nixos-default", "confirmDisk": bridgeTestDisk})})
	if len(msgs) != 2 || msgs[0]["ok"] != true || msgs[1]["ok"] != false || !strings.Contains(msgs[1]["error"].(string), "Keyboard") {
		t.Fatal("restore did not retain selection while blocking a mismatching keyboard")
	}
}
