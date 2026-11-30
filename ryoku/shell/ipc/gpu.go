// gpu.go answers the two GPU questions Stage's resource poller used to decide
// itself: which NVIDIA card to name, and whether nvidia-smi may run. The
// decision reads driver and runtime_status, so it stays in this control plane.
// ResourceUsage.qml calls `ryoku-shell gpu model` once and `ryoku-shell gpu
// sample` on each tick, and it does not read those files.
//
// `model` prints `NVIDIA|<name>|<pci>` or exits 1. Failure means nvidia-smi is
// not installed or no proprietary NVIDIA card was found, and the poller
// continues with AMD or Intel. lspci supplies the name only after that card
// is found, and only when nvidia-smi must not run because the card is
// suspended. `sample <pci>` reads that same card: the utilization line while
// it is awake, or `0, 0` while it is suspended or the query fails. It does
// not switch to a different card. nvidia-smi and lspci are killed if they
// run longer than gpuCommandTimeout.
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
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
	env := liveGPUEnv()
	switch {
	case len(args) == 1 && args[0] == "model":
		choice := env.choose()
		if !choice.ok {
			return 1
		}
		fmt.Printf("NVIDIA|%s|%s\n", choice.model, choice.pci)
		return 0
	case len(args) == 2 && args[0] == "sample":
		line, ok := env.sample(args[1])
		if !ok {
			return 1
		}
		fmt.Println(line)
		return 0
	default:
		fmt.Fprintln(os.Stderr, "usage: ryoku-shell gpu model")
		fmt.Fprintln(os.Stderr, "       ryoku-shell gpu sample <pci>")
		return 2
	}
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

// gpuCommandTimeout bounds nvidia-smi and lspci. A hung child used to leave
// Stage's poller blocked, so the process group is killed when this elapses.
var gpuCommandTimeout = 3 * time.Second

// commandOutput runs a command and kills its process group when the timeout
// elapses. A missing command, a non-zero exit, or a timeout is an error.
func commandOutput(name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gpuCommandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 200 * time.Millisecond
	return cmd.Output()
}

// commandFirstLine runs a command and returns its first non-empty line.
// A missing command, a non-zero exit, or a timeout is an empty string.
func commandFirstLine(name string, args ...string) string {
	out, err := commandOutput(name, args...)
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
	out, err := commandOutput("lspci")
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

// choose picks the proprietary card Stage should name. The first awake card
// wins. When every such card is suspended, the first one is still named and
// query stays false. lspci is only a name for a card already bound to the
// nvidia driver, so a nouveau machine is not labeled NVIDIA.
func (e gpuEnv) choose() nvidiaChoice {
	if !e.hasSmi {
		return nvidiaChoice{}
	}
	chosen, ok := preferAwake(e.proprietary())
	if !ok {
		return nvidiaChoice{}
	}
	model := ""
	if !chosen.suspended && e.smiName != nil {
		model = firstNonEmptyLine(e.smiName(chosen.pci))
	}
	if model == "" {
		model = e.lspciModel()
	}
	if model == "" {
		model = "NVIDIA GPU"
	}
	return nvidiaChoice{ok: true, model: model, pci: chosen.pci, query: !chosen.suspended}
}

func (e gpuEnv) lspciModel() string {
	if e.lspci == nil {
		return ""
	}
	model, found := e.lspci()
	if !found {
		return ""
	}
	return firstNonEmptyLine(model)
}

// sample reads the PCI id model already chose. A different awake card is not
// a substitute. A suspended card or a failed query is `0, 0`, and neither
// starts nvidia-smi.
func (e gpuEnv) sample(pci string) (string, bool) {
	if !e.hasSmi || pci == "" {
		return "", false
	}
	var card nvidiaCard
	found := false
	for _, candidate := range e.proprietary() {
		if candidate.pci == pci {
			card = candidate
			found = true
			break
		}
	}
	if !found || card.suspended || e.smiSample == nil {
		if !found {
			return "", false
		}
		return "0, 0", true
	}
	line := firstNonEmptyLine(e.smiSample(pci))
	if line == "" {
		return "0, 0", true
	}
	return line, true
}

// proprietary is the DRM cards bound to the nvidia driver that have a PCI id.
func (e gpuEnv) proprietary() []nvidiaCard {
	var cards []nvidiaCard
	for _, card := range nvidiaCards(e.sysfs) {
		if card.pci == "" {
			continue
		}
		cards = append(cards, card)
	}
	return cards
}

// preferAwake returns the first awake card, or the first card when every
// proprietary card is suspended.
func preferAwake(cards []nvidiaCard) (nvidiaCard, bool) {
	var suspended nvidiaCard
	haveSuspended := false
	for _, card := range cards {
		if !card.suspended {
			return card, true
		}
		if !haveSuspended {
			suspended = card
			haveSuspended = true
		}
	}
	return suspended, haveSuspended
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
