package main

import (
	"os"
	"path/filepath"
	"testing"
)

func writeNvidiaCard(t *testing.T, root, name, driver, pci, runtime string) {
	t.Helper()
	dev := filepath.Join(root, "class", "drm", name, "device")
	if err := os.MkdirAll(filepath.Join(dev, "power"), 0o755); err != nil {
		t.Fatal(err)
	}
	uevent := "DRIVER=" + driver + "\n"
	if pci != "" {
		uevent += "PCI_SLOT_NAME=" + pci + "\n"
	}
	if err := os.WriteFile(filepath.Join(dev, "uevent"), []byte(uevent), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dev, "power", "runtime_status"), []byte(runtime+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestChooseNvidiaRequiresSmi(t *testing.T) {
	root := t.TempDir()
	writeNvidiaCard(t, root, "card1", "nvidia", "0000:01:00.0", "active")
	env := gpuEnv{sysfs: root, hasSmi: false, lspci: func() (string, bool) {
		return "NVIDIA GeForce", true
	}}
	if env.choose().ok {
		t.Fatal("choose() reported NVIDIA without nvidia-smi")
	}
	if _, ok := env.sample(); ok {
		t.Fatal("sample() ran without nvidia-smi")
	}
}

func TestChooseNvidiaUsesAwakeCard(t *testing.T) {
	root := t.TempDir()
	writeNvidiaCard(t, root, "card0", "amdgpu", "0000:65:00.0", "active")
	writeNvidiaCard(t, root, "card0-eDP-1", "nvidia", "0000:01:00.0", "active")
	writeNvidiaCard(t, root, "card1", "nvidia", "0000:01:00.0", "suspended")
	writeNvidiaCard(t, root, "card2", "nvidia", "0000:02:00.0", "active")
	var sampled []string
	env := gpuEnv{
		sysfs:  root,
		hasSmi: true,
		smiName: func(pci string) string {
			return "NVIDIA GeForce RTX 5050"
		},
		smiSample: func(pci string) string {
			sampled = append(sampled, pci)
			return "12, 40"
		},
		lspci: func() (string, bool) { return "", false },
	}
	got := env.choose()
	if !got.ok || !got.query || got.pci != "0000:02:00.0" || got.model != "NVIDIA GeForce RTX 5050" {
		t.Fatalf("choose() = %+v", got)
	}
	line, ok := env.sample()
	if !ok || line != "12, 40" || len(sampled) != 1 || sampled[0] != "0000:02:00.0" {
		t.Fatalf("sample() = %q ok=%v calls=%v", line, ok, sampled)
	}
}

func TestSampleSkipsSuspendedNVIDIA(t *testing.T) {
	root := t.TempDir()
	writeNvidiaCard(t, root, "card1", "nvidia", "0000:01:00.0", "suspended")
	called := false
	env := gpuEnv{
		sysfs:  root,
		hasSmi: true,
		smiName: func(pci string) string {
			t.Fatal("name query ran against a suspended card")
			return ""
		},
		smiSample: func(pci string) string {
			called = true
			return "99, 70"
		},
		lspci: func() (string, bool) { return "NVIDIA GeForce RTX 5050", true },
	}
	got := env.choose()
	if !got.ok || got.query || got.model != "NVIDIA GeForce RTX 5050" {
		t.Fatalf("choose() = %+v", got)
	}
	line, ok := env.sample()
	if !ok || line != "0, 0" || called {
		t.Fatalf("sample() = %q ok=%v called=%v", line, ok, called)
	}
}

func TestChooseFallsThroughWhenUnnamed(t *testing.T) {
	root := t.TempDir()
	writeNvidiaCard(t, root, "card1", "nvidia", "0000:01:00.0", "active")
	env := gpuEnv{
		sysfs:   root,
		hasSmi:  true,
		smiName: func(string) string { return "" },
		lspci:   func() (string, bool) { return "", false },
	}
	if env.choose().ok {
		t.Fatal("choose() named a card nvidia-smi and lspci both missed")
	}
}
