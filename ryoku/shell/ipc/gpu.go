// gpu.go answers the two GPU questions Stage's resource poller used to decide
// itself: which NVIDIA card to name, and whether nvidia-smi may run. The
// decision reads driver and runtime_status, so it stays in this control plane.
// ResourceUsage.qml calls `ryoku-shell gpu model` once and `ryoku-shell gpu
// sample` on each tick, and it does not read those files.
//
// `model` prints `NVIDIA|<name>` or exits 1. Failure means nvidia-smi is not
// installed or no NVIDIA device was found, and the poller continues with AMD
// or Intel. A suspended card is named from lspci, because nvidia-smi would
// wake it. `sample` prints `utilization, temperature` for the first awake
// proprietary card, or `0, 0` when every such card is suspended. It never
// starts nvidia-smi in that case.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// nvidiaCard is one DRM node bound to the proprietary NVIDIA driver.
type nvidiaCard struct {
	pci       string
	suspended bool
}

// gpuEnv is the sysfs tree and the commands choose() and sample() may run.
// Tests substitute both.
type gpuEnv struct {
	sysfs     string
	hasSmi    bool
	smiName   func(pci string) string
	smiSample func(pci string) string
	lspci     func() (model string, found bool)
}

// nvidiaChoice is the card Stage may name. query is false when naming a
// suspended card, so the reading must stay at zero.
type nvidiaChoice struct {
	ok    bool
	model string
	pci   string
	query bool
}

func runGPU(args []string) int {
	if len(args) != 1 || (args[0] != "model" && args[0] != "sample") {
		fmt.Fprintln(os.Stderr, "usage: ryoku-shell gpu <model|sample>")
		return 2
	}
	env := liveGPUEnv()
	switch args[0] {
	case "model":
		choice := env.choose()
		if !choice.ok {
			return 1
		}
		fmt.Printf("NVIDIA|%s\n", choice.model)
	case "sample":
		line, ok := env.sample()
		if !ok {
			return 1
		}
		fmt.Println(line)
	}
	return 0
}

func liveGPUEnv() gpuEnv {
	_, err := exec.LookPath("nvidia-smi")
	return gpuEnv{
		sysfs:  "/sys",
		hasSmi: err == nil,
		smiName: func(pci string) string {
			return commandFirstLine("nvidia-smi", "-i", pci, "--query-gpu=name", "--format=csv,noheader")
		},
		smiSample: func(pci string) string {
			return commandFirstLine("nvidia-smi", "-i", pci,
				"--query-gpu=utilization.gpu,temperature.gpu",
				"--format=csv,noheader,nounits")
		},
		lspci: lspciNvidia,
	}
}

// commandFirstLine runs a command and returns its first non-empty line.
// A missing command or a non-zero exit is an empty string.
func commandFirstLine(name string, args ...string) string {
	out, err := exec.Command(name, args...).Output()
	if err != nil {
		return ""
	}
	return firstNonEmptyLine(string(out))
}

func firstNonEmptyLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			return line
		}
	}
	return ""
}

// lspciNvidia returns the first NVIDIA device's model, after the ": " that
// lspci puts between the slot and the description.
func lspciNvidia() (string, bool) {
	out, err := exec.Command("lspci").Output()
	if err != nil {
		return "", false
	}
	for _, line := range strings.Split(string(out), "\n") {
		if !strings.Contains(strings.ToLower(line), "nvidia") {
			continue
		}
		model := line
		if i := strings.LastIndex(line, ": "); i >= 0 {
			model = line[i+2:]
		}
		model = strings.TrimSpace(model)
		if model == "" {
			model = "NVIDIA GPU"
		}
		return model, true
	}
	return "", false
}

// choose picks the NVIDIA card Stage should name. The first awake card wins.
// With no awake card, a suspended card is still named when lspci sees NVIDIA,
// and query stays false.
func (e gpuEnv) choose() nvidiaChoice {
	pci, smi := e.awakePCI()
	if !smi {
		return nvidiaChoice{}
	}
	if pci != "" && e.smiName != nil {
		if name := firstNonEmptyLine(e.smiName(pci)); name != "" {
			return nvidiaChoice{ok: true, model: name, pci: pci, query: true}
		}
	}
	if e.lspci == nil {
		return nvidiaChoice{}
	}
	model, found := e.lspci()
	if !found {
		return nvidiaChoice{}
	}
	model = firstNonEmptyLine(model)
	if model == "" {
		model = "NVIDIA GPU"
	}
	return nvidiaChoice{ok: true, model: model, pci: pci, query: pci != ""}
}

// sample prints a reading for the awake card, or a zero reading when nvidia-smi
// exists but every proprietary card is suspended. It does not call nvidia-smi
// to decide that.
func (e gpuEnv) sample() (string, bool) {
	pci, smi := e.awakePCI()
	if !smi {
		return "", false
	}
	if pci == "" {
		return "0, 0", true
	}
	if e.smiSample == nil {
		return "", true
	}
	return firstNonEmptyLine(e.smiSample(pci)), true
}

// awakePCI returns the PCI id of the first proprietary card that is not
// suspended. smi is false when nvidia-smi is not on PATH, which is how a
// nouveau hybrid falls through to AMD or Intel.
func (e gpuEnv) awakePCI() (pci string, smi bool) {
	if !e.hasSmi {
		return "", false
	}
	for _, card := range nvidiaCards(e.sysfs) {
		if card.suspended || card.pci == "" {
			continue
		}
		return card.pci, true
	}
	return "", true
}

// nvidiaCards lists DRM nodes whose uevent says DRIVER=nvidia. Connector
// directories such as card0-DP-1 are not cards and are skipped.
func nvidiaCards(sysfs string) []nvidiaCard {
	entries, err := os.ReadDir(filepath.Join(sysfs, "class", "drm"))
	if err != nil {
		return nil
	}
	var cards []nvidiaCard
	for _, ent := range entries {
		if !drmCardName(ent.Name()) {
			continue
		}
		dev := filepath.Join(sysfs, "class", "drm", ent.Name(), "device")
		uevent := readText(filepath.Join(dev, "uevent"))
		if ueventField(uevent, "DRIVER") != "nvidia" {
			continue
		}
		cards = append(cards, nvidiaCard{
			pci:       ueventField(uevent, "PCI_SLOT_NAME"),
			suspended: strings.TrimSpace(readText(filepath.Join(dev, "power", "runtime_status"))) == "suspended",
		})
	}
	return cards
}

func drmCardName(name string) bool {
	rest, ok := strings.CutPrefix(name, "card")
	if !ok || rest == "" {
		return false
	}
	for _, r := range rest {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func ueventField(text, key string) string {
	prefix := key + "="
	for _, line := range strings.Split(text, "\n") {
		if value, ok := strings.CutPrefix(line, prefix); ok {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func readText(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}
