package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"ryoku-i18n"
	installerplan "ryoku-installerplan"
)

const (
	variantUniversal = "universal"
	variantNixOS     = "nixos"
)

type onlineTarget struct {
	ID          string `json:"id"`
	Variant     string `json:"variant"`
	Kernel      string `json:"kernel"`
	Distro      string `json:"distro"`
	KernelLabel string `json:"kernelLabel"`
	Label       string `json:"label"`
	Detail      string `json:"detail"`
}

// The GUI and both text sessions share one set of supported pairs. Neither
// frontend can pass an arbitrary distribution or kernel to the dispatcher.
func onlineTargets() []onlineTarget {
	var targets []onlineTarget
	add := func(variant, kernel, distro, name, detail string) {
		targets = append(targets, onlineTarget{ID: variant + "-" + kernel, Variant: variant, Kernel: kernel, Distro: distro, KernelLabel: name, Label: distro + " · " + name, Detail: i18n.T(detail)})
	}
	add("plain", "linux", "Arch Linux", "Linux", "Stock Arch kernel")
	add("plain", "linux-cachyos", "Arch Linux", "CachyOS", "Arch with the CachyOS kernel")
	add(variantCachyOS, "linux-cachyos", "CachyOS", "CachyOS", "CachyOS kernel and tuning")
	add(variantVoid, "linux", "Void Linux", "Linux", "Stock Void kernel with runit")
	add(variantVoid, "linux-cachyos", "Void Linux", "CachyOS", "Enables UniversalRepository updates, retains the stock kernel")
	if stableImage() && !stableNixOS.Load() {
		return targets
	}
	add(variantNixOS, "default", "NixOS", "Default", "NixOS default kernel, whole disk only")
	add(variantNixOS, "latest", "NixOS", "Latest", "Latest NixOS kernel, whole disk only")
	add(variantNixOS, "zen", "NixOS", "Zen", "Zen kernel, whole disk only")
	return targets
}

func stableImage() bool {
	stamp := readTrim(filepath.Join(filepath.Dir(variantMarkerPath), ".payload"))
	return slices.Contains(strings.Split(stamp, "\n"), "channel=stable")
}

// A stable image offers NixOS only once CI has published a tested stable
// version. nixos.sh looks for it and checks its signature.
var (
	stableNixOS      atomic.Bool
	probeStableNixOS = func() bool {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		repo := filepath.Dir(variantMarkerPath)
		cmd := exec.CommandContext(ctx, filepath.Join(repo, "installation/iso/online/nixos.sh"), "available")
		cmd.Env = append(os.Environ(), "RYOKU_REPO="+repo)
		cmd.WaitDelay = time.Second
		return cmd.Run() == nil
	}
)

func (m model) refreshNixOS() {
	if m.universal() && m.netOnline && stableImage() && !stableNixOS.Load() {
		stableNixOS.Store(probeStableNixOS())
	}
}

func findTarget(id string) (onlineTarget, bool) {
	for _, target := range onlineTargets() {
		if target.ID == id {
			return target, true
		}
	}
	return onlineTarget{}, false
}

func (m model) universal() bool { return m.variant == variantUniversal || m.target.ID != "" }

func (m model) wizardFlow() []step {
	flow := stepsForVariant(m.variant)
	if !m.universal() {
		return flow
	}
	var choices []item
	for _, t := range onlineTargets() {
		choices = append(choices, item{t.ID, t.Label, t.Detail})
	}
	picker := step{key: "target", title: i18n.T("System and kernel"), kind: kSelect, items: choices, numbered: true,
		desc: []string{i18n.T("Choose the system to download and install.")}}
	// A Void-specific notice belongs after the choice on a universal image.
	insert := []step{picker}
	if flow[0].key == "void-notice" {
		insert = append(insert, flow[0])
		flow = flow[1:]
	}
	at := flowIndex(flow, "network") + 1
	if m.variant == variantUniversal {
		flow = flow[:at]
	}
	flow = slices.Insert(flow, at, insert...)
	if m.variant == variantNixOS {
		flow[flowIndex(flow, "diskpick")].desc = []string{i18n.T("Erase one whole disk, at least 40 GiB."), i18n.T("You will type its exact path at Review.")}
		flow[flowIndex(flow, "browser")].desc = []string{i18n.T("Choose Firefox or Chromium.")}
	}
	return flow
}

func (m *model) seedProducts() {
	plan := installerChoicesForVariant(m.variant)
	m.picks["compositor"] = installerplan.FreshSelection(installerplan.Compositor, plan.AvailableIDs(installerplan.Compositor))
	m.picks["browser"] = installerplan.FreshDefault(installerplan.Browser)
	m.picks["login-shell"] = installerplan.FreshDefault(installerplan.LoginShell)
	if m.variant != variantNixOS {
		m.picks["file-manager"] = installerplan.FreshDefault(installerplan.FileManager)
	}
	m.picks["gaming"] = "0"
}

// Answers from the old edition must not carry over to a new disk plan.
func (m *model) selectTarget(id, keymap string) error {
	t, ok := findTarget(id)
	if !m.universal() || !ok {
		return bridgeErr("Choose an available system and kernel.")
	}
	if t.Variant == variantNixOS {
		if reason := nixKeyboardProblem(keymap); reason != "" {
			return fmt.Errorf("%s", reason)
		}
	}
	if m.target.ID == id {
		return nil
	}
	m.target, m.variant = t, t.Variant
	prior := m.picks
	m.picks = map[string]string{"target": id}
	for _, k := range []string{"keyboard", "locale", "timezone", "network"} {
		if value, ok := prior[k]; ok {
			m.picks[k] = value
		}
	}
	m.seedProducts()
	m.cpuV3 = m.variant == "plain" && probeX8664V3()
	m.keep, m.accounts = nil, accountsState{}
	m.pwHash, m.luksPass, m.pass1, m.input = "", "", "", ""
	m.wipeStage, m.eraseInput, m.partitioned, m.retried = 0, "", false, false
	m.reviewPage, m.reviewScroll = 0, 0
	m.diskDev, m.diskTotal, m.diskBytes = "", 0, 0
	m.applyDiskLayout(diskLayout{})
	m.flow = m.wizardFlow()
	m.idx = flowIndex(m.flow, "target")
	return nil
}

func (m model) targetValid() bool {
	t, ok := findTarget(m.target.ID)
	return ok && m.picks["target"] == t.ID && m.variant == t.Variant && m.target.Kernel == t.Kernel
}

func (m model) minimumDiskGiB() int {
	if m.variant == variantNixOS {
		return 40
	}
	return minDiskGiB
}

func (m model) eraseConfirmed() bool {
	if m.variant == variantNixOS {
		return m.diskDev != "" && m.eraseInput == m.diskDev
	}
	return strings.EqualFold(m.eraseInput, "ERASE")
}

func nixKeyboardProblem(keymap string) string {
	if _, variant := xkbFromKeymap(keymap); variant != "" {
		return i18n.T("NixOS needs a base layout. Return to Keyboard to change it.")
	}
	return ""
}

func (m model) nixEnv() ([]string, error) {
	if reason := nixKeyboardProblem(m.picks["keyboard"]); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if m.picks["disk"] != "whole" || m.diskTotal < m.minimumDiskGiB() || m.wipeStage != 2 || !m.eraseConfirmed() {
		return nil, bridgeErr("Confirm the exact path of a whole disk of at least 40 GiB.")
	}
	if m.picks["encryption"] == "LUKS" || m.accounts.rootMode == rootModePassword || len(m.accounts.people) > 0 || m.picks["gpu"] != "" || m.picks["gaming"] == "1" {
		return nil, bridgeErr("NixOS does not support these install options.")
	}
	plan := installerChoicesForVariant(m.variant)
	selected := m.selectedApps()
	var apps []string
	for _, a := range plan.Components() {
		if selected[a.Component.ID] {
			apps = append(apps, a.Component.ID)
		}
	}
	for _, kind := range []string{installerplan.Browser, installerplan.LoginShell, installerplan.Compositor} {
		if opt, ok := plan.Lookup(kind, m.picks[kind]); !ok || !opt.Available {
			return nil, fmt.Errorf("%s", i18n.Tf("%s is not available on this edition.", m.picks[kind]))
		}
	}
	return []string{"RYOKU_WIPE_CONFIRMED=1", "RYOKU_CONFIRM_DISK=" + m.eraseInput, "RYOKU_NIX_APPS=" + def(strings.Join(apps, ","), "none")}, nil
}
