package secureboot

import (
	"slices"
	"strings"
	"testing"
)

func TestEACCmdlineKeepsTheSystemAndAddsWhatsAsked(t *testing.T) {
	proc := "BOOT_IMAGE=/EFI/Linux/ryoku_linux.efi initrd=/EFI/Linux/ryoku_linux.efi root=UUID=1234 rw quiet " +
		"lockdown=integrity intel_iommu=on iommu.passthrough=0 sysctl.kernel.kexec_load_disabled=1"
	got := eacCmdline(proc)
	if strings.Contains(got, "BOOT_IMAGE") || strings.Contains(got, "initrd=") {
		t.Fatalf("boot manager options survived: %q", got)
	}
	if strings.Count(got, "lockdown=integrity") != 1 || strings.Count(got, "intel_iommu=on") != 1 {
		t.Fatalf("Easy Anti-Cheat options repeated or missing: %q", got)
	}
	for _, want := range []string{"root=UUID=1234", "rw quiet", "module.sig_enforce=1", "lsm=landlock"} {
		if !strings.Contains(got, want) {
			t.Fatalf("%q is missing from %q", want, got)
		}
	}
	if !strings.HasSuffix(got, eacOptions) {
		t.Fatalf("the options do not end with Epic's: %q", got)
	}
}

const eacBoots = "BootCurrent: 000A\nBootOrder: 000A,0001,0002\n" +
	"Boot0001* Windows Boot Manager\tHD(1,GPT,x,0x800,0x2400)/\\EFI\\Microsoft\\Boot\\bootmgfw.efi\n" +
	"Boot000A* Ryoku\tHD(1,GPT,x,0x800,0x2400)/\\EFI\\limine\\limine_x64.efi\n" +
	"Boot000B* Ryoku Easy Anti-Cheat\tHD(1,GPT,x,0x800,0x2400)/\\EFI\\ryoku-eac\\systemd-bootx64.efi\n" +
	"Boot000C* Ryoku Easy Anti-Cheat\tHD(1,GPT,y,0x800,0x2400)/\\EFI\\ryoku-eac\\systemd-bootx64.efi\n"

func TestFirmwareRequiresRecoveryOnThisESP(t *testing.T) {
	for _, raw := range []string{
		strings.Replace(eacBoots, "000A*", "000A ", 1),
		strings.Replace(eacBoots, "000B*", "000B ", 1),
		strings.ReplaceAll(eacBoots, "GPT,y", "GPT,x"),
		strings.Replace(eacBoots, "BootOrder: 000A,", "BootOrder: ", 1),
		strings.Replace(eacBoots, "BootOrder:", "broken:", 1),
	} {
		if _, err := parseFirmware(raw, "X"); err == nil {
			t.Fatalf("accepted ambiguous or missing firmware entry: %s", raw)
		}
	}
	f, err := parseFirmware("BootNext: 000B\n"+eacBoots, "X")
	if err != nil || !f.queued() || f.enabled() || f.eac != "000B" || f.limine != "000A" {
		t.Fatalf("%+v %v", f, err)
	}
	f.order = []string{"000B", "0001", "000A", "0002"}
	if !slices.Equal(f.normalOrder(), []string{"000A", "0001", "0002"}) {
		t.Fatal("lost unrelated firmware entries")
	}
	wrong, err := parseFirmware(strings.Replace(eacBoots, eacPath, `\EFI\other.efi`, 1), "x")
	if err != nil || wrong.eac != "" {
		t.Fatal("trusted a label alone")
	}
}

func TestEACEntryDoesNotUseTheDirectoryDeletedByUKIMode(t *testing.T) {
	if _, err := entryText("cryptdevice=UUID=root=foo rw"); err == nil {
		t.Fatal("accepted missing root")
	}
	line := "root=/dev/mapper/root cryptdevice=UUID=abc:root rootflags=subvol=@ resume=UUID=old resume_offset=5 iommu.passthrough=1"
	entry, err := entryText(line)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"linux " + strings.TrimPrefix(eacImage, "/boot") + "\n", "initrd " + strings.TrimPrefix(eacInitrd, "/boot") + "\n", "root=/dev/mapper/root cryptdevice=UUID=abc:root rootflags=subvol=@ " + eacOptions} {
		if !strings.Contains(entry, want) {
			t.Fatalf("missing %q from %s", want, entry)
		}
	}
	if strings.Contains(entry, "resume") || eacCmdline(eacCmdline(line)) != eacCmdline(line) {
		t.Fatal("EAC options did not survive a refresh")
	}
}

func TestSignedDriverPackages(t *testing.T) {
	for _, suffix := range []string{"nvidia-open", "nvidia-580xx"} {
		pkgs := eacPackages("linux-cachyos\n" + suffix + "-dkms\nr8125-dkms\nzfs-utils\n")
		for _, name := range []string{eacKernel, eacKernel + "-" + suffix, eacKernel + "-r8125", eacKernel + "-zfs", "systemd-boot-cachyos-signed"} {
			if !slices.Contains(pkgs, name) {
				t.Fatalf("missing %s in %v", name, pkgs)
			}
		}
	}
}
