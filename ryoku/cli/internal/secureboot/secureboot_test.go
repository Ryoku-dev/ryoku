package secureboot

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSealedFollowsMenuAndSignature(t *testing.T) {
	if _, err := exec.LookPath("b2sum"); err != nil {
		t.Skip("no b2sum")
	}
	dir := t.TempDir()
	menu, loader = filepath.Join(dir, "limine.conf"), filepath.Join(dir, "limine.efi")
	isSigned := true
	signed = func(string) bool { return isSigned }
	write := func(path, text string) {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(menu, "timeout: 3\n")
	sum, _ := exec.Command("b2sum", menu).Output()
	write(loader, "MZ"+strings.Fields(string(sum))[0]+"end")
	if !sealed() {
		t.Fatal("a signed loader holding the menu's checksum reads as unsealed")
	}
	isSigned = false
	if sealed() {
		t.Fatal("an unsigned loader reads as sealed")
	}
	isSigned = true
	write(menu, "timeout: 4\n")
	if sealed() {
		t.Fatal("an edited menu reads as sealed")
	}
}

func TestSetSealKeepsTheRestAndOneKey(t *testing.T) {
	defaults = filepath.Join(t.TempDir(), "limine")
	body := "ESP_PATH=\"/boot\"\n#ENABLE_ENROLL_LIMINE_CONFIG=no\nENABLE_UKI=yes\n"
	if err := os.WriteFile(defaults, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if sealOn() {
		t.Fatal("a commented key reads as on")
	}
	for _, value := range []string{"yes", "no", "yes"} {
		if err := setSeal(value); err != nil {
			t.Fatal(err)
		}
		if sealOn() != (value == "yes") {
			t.Fatalf("after setSeal(%s) sealOn is %v", value, sealOn())
		}
	}
	raw, _ := os.ReadFile(defaults)
	if want := body + "ENABLE_ENROLL_LIMINE_CONFIG=yes\n"; string(raw) != want {
		t.Fatalf("got %q, want %q", raw, want)
	}
}

func TestBootedLimine(t *testing.T) {
	const entries = "BootCurrent: %s\nBootOrder: 000A,0001\n" +
		"Boot0001* UEFI OS\tHD(1,GPT,x)/\\EFI\\BOOT\\BOOTX64.EFI\n" +
		"Boot000A* Ryoku\tHD(1,GPT,x)/\\EFI\\limine\\limine_x64.efi\n"
	for current, want := range map[string]bool{"000A": true, "0001": false, "0009": false} {
		if got := bootedLimine(strings.Replace(entries, "%s", current, 1)); got != want {
			t.Errorf("BootCurrent %s: got %v, want %v", current, got, want)
		}
	}
}
