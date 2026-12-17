package secureboot

import (
	"bytes"
	"crypto/sha256"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"ryoku-cli/internal/sys"
	i18n "ryoku-i18n"
)

// Keep the signed kernel at the ESP path eac-status inspects. The Limine
// UKI hook deletes its old <machine-id>/<kernel> tree on every rebuild.
const (
	eacImage     = "/boot/vmlinuz-linux-cachyos-eac"
	eacDir       = "/boot/EFI/ryoku-eac"
	eacBoot      = eacDir + "/systemd-bootx64.efi"
	eacInitrd    = eacDir + "/initramfs.img"
	eacEntry     = "/boot/loader/entries/ryoku-eac.conf"
	eacLoader    = "/boot/loader/loader.conf"
	eacLoaderCfg = "default ryoku-eac.conf\ntimeout 0\neditor no\n"
	eacCA        = "/usr/share/cachyos-eac/cachyos-eac-ca.crt"
	// SHA-256 of the DER certificate published by cachyos-eac-signing-key.
	caDigest   = "2decb6430e3ad1221a4e6fd32000297f13be51dc76ab76f41f26fe44c5e836ad"
	eacSdboot  = "/usr/lib/systemd/boot/efi/systemd-bootx64.efi.signed"
	eacOptions = "lockdown=integrity lsm=landlock,lockdown,yama,integrity,bpf iommu.passthrough=0 intel_iommu=on module.sig_enforce=1 sysctl.kernel.kexec_load_disabled=1"
)

func eacPackages(installed string) []string {
	pkgs := []string{"cachyos-eac-signing-key", "systemd-boot-cachyos-signed", eacKernel, "sbsigntools", "tpm2-tools"}
	switch {
	case strings.Contains(installed, "nvidia-580xx"):
		pkgs = append(pkgs, eacKernel+"-nvidia-580xx")
	case strings.Contains(installed, "nvidia-open"):
		pkgs = append(pkgs, eacKernel+"-nvidia-open")
	}
	for _, name := range strings.Fields(installed) {
		switch name {
		case "r8125-dkms":
			pkgs = append(pkgs, eacKernel+"-r8125")
		case "zfs-utils":
			pkgs = append(pkgs, eacKernel+"-zfs")
		}
	}
	return pkgs
}

func installEAC() error {
	var fs syscall.Statfs_t
	if err := syscall.Statfs("/boot", &fs); err != nil {
		return err
	}
	if fs.Bavail*uint64(fs.Bsize) < 512<<20 {
		return errors.New(i18n.T("Free at least 512 MiB on /boot before setting up Easy Anti-Cheat."))
	}
	installed, err := sys.RunOut("pacman", "-Qq")
	if err != nil {
		return err
	}
	pkgs := eacPackages(installed)
	if err := sys.Run("pacman", append([]string{"-S", "--needed", "--noconfirm"}, pkgs...)...); err != nil {
		return fmt.Errorf(i18n.T("Could not install the signed EAC packages. Check the CachyOS repositories and update the system first: %w"), err)
	}
	return nil
}

func checkLoader() error {
	raw, err := os.ReadFile(eacLoader)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil && string(raw) != eacLoaderCfg {
		return errors.New(i18n.T("Another boot setup owns /boot/loader/loader.conf. Ryoku will not replace it."))
	}
	for _, name := range []string{"LoaderEntryDefault", "LoaderEntryOneShot"} {
		if sys.Exists(efiVars + name + "-4a67b082-0a4c-41cf-b6c7-440b29bb8c4f") {
			return errors.New(i18n.T("An existing systemd-boot selection overrides the EAC entry. Check bootctl status first."))
		}
	}
	return nil
}

func eacVersion() (string, error) {
	paths, _ := filepath.Glob("/usr/lib/modules/*-cachyos-eac/pkgbase")
	var version string
	for _, path := range paths {
		dir := filepath.Dir(path)
		if readText(path) != eacKernel || !sys.Exists(filepath.Join(dir, "vmlinuz")) {
			continue
		}
		if version != "" {
			return "", errors.New(i18n.T("More than one CachyOS EAC kernel is installed. Update the system first."))
		}
		version = filepath.Base(dir)
	}
	if version == "" {
		return "", errors.New(i18n.T("The linux-cachyos-eac kernel is missing."))
	}
	return version, nil
}

func eacCmdline(proc string) string {
	drop := map[string]bool{"BOOT_IMAGE": true, "initrd": true, "resume": true, "resume_offset": true}
	for _, opt := range strings.Fields(eacOptions) {
		name, _, _ := strings.Cut(opt, "=")
		drop[name] = true
	}
	var kept []string
	for _, opt := range strings.Fields(proc) {
		name, _, _ := strings.Cut(opt, "=")
		if !drop[name] {
			kept = append(kept, opt)
		}
	}
	return strings.Join(append(kept, eacOptions), " ")
}

func entryText(cmdline string) (string, error) {
	if !slices.ContainsFunc(strings.Fields(cmdline), func(v string) bool { return strings.HasPrefix(v, "root=") && len(v) > 5 }) || strings.ContainsAny(cmdline, "\r\n") {
		return "", errors.New(i18n.T("Could not identify the root filesystem on the running kernel command line."))
	}
	entry := "title " + eacLabel + "\nlinux /vmlinuz-linux-cachyos-eac\n"
	for _, ucode := range []string{"amd-ucode.img", "intel-ucode.img"} {
		if sys.Exists("/boot/" + ucode) {
			entry += "initrd /" + ucode + "\n"
		}
	}
	return entry + "initrd /EFI/ryoku-eac/initramfs.img\noptions " + eacCmdline(cmdline) + "\n", nil
}

func eacSigned(path string) bool {
	if exec.Command("sbverify", "--cert", eacCA, path).Run() != nil {
		return false
	}
	out, err := sys.RunOut("sbverify", "--list", path)
	return err == nil && strings.Count("\n"+out, "\nsignature ") == 1
}

func trustEAC(allowEnrollment bool) error {
	block, _ := pem.Decode([]byte(readText(eacCA)))
	if block == nil || fmt.Sprintf("%x", sha256.Sum256(block.Bytes)) != caDigest {
		return errors.New(i18n.T("The CachyOS EAC certificate does not match the expected fingerprint."))
	}
	db, err := os.ReadFile(dbVar)
	if err != nil {
		return err
	}
	if bytes.Contains(db, block.Bytes) {
		return nil
	}
	if !allowEnrollment {
		return errors.New(i18n.T("The CachyOS EAC certificate is missing from firmware. Run setup again."))
	}
	// --custom imports every custom db certificate. Consent covers only this one.
	const custom = "/var/lib/sbctl/keys/custom/db"
	files, err := os.ReadDir(custom)
	der, readErr := os.ReadFile(custom + "/cachyos-eac-ca.der")
	if err != nil || readErr != nil || len(files) != 1 || !bytes.Equal(der, block.Bytes) || sys.Exists("/etc/sbctl/sbctl.conf") {
		return errors.New(i18n.T("Custom sbctl settings or certificates detected. Enroll only the CachyOS EAC certificate manually first."))
	}
	if err := sys.Run("sbctl", "enroll-keys", "--append", "--partial", "db", "--custom", "--ignore-immutable"); err != nil {
		return err
	}
	return trustEAC(false)
}

func stageEAC(version string, enroll bool) error {
	if err := checkLoader(); err != nil {
		return err
	}
	entry, err := entryText(readText("/proc/cmdline"))
	if err != nil {
		return err
	}
	src := filepath.Join("/usr/lib/modules", version, "vmlinuz")
	if !eacSigned(src) || !eacSigned(eacSdboot) {
		return errors.New(i18n.T("Reinstall the EAC kernel and signed systemd-boot. Each needs exactly one CachyOS signature."))
	}
	listed, err := sys.RunOut("sbctl", "list-files")
	if err != nil {
		return err
	}
	for _, line := range strings.Split(listed, "\n") {
		path := strings.TrimSpace(line)
		if slices.Contains([]string{src, eacImage, eacBoot, eacSdboot, strings.TrimSuffix(eacSdboot, ".signed")}, path) {
			return fmt.Errorf(i18n.T("Remove %s from sbctl automatic signing first."), path)
		}
	}
	if err := os.MkdirAll(eacDir, 0755); err != nil {
		return err
	}
	tmp := eacInitrd + ".new"
	defer os.Remove(tmp)
	if err := sys.Run("/usr/bin/mkinitcpio", "-k", version, "-g", tmp); err != nil {
		return err
	}
	if info, err := os.Stat(tmp); err != nil || info.Size() == 0 {
		return errors.New(i18n.T("The EAC initramfs was not built."))
	}
	if err := sys.CopyFile(src, eacImage); err != nil {
		return err
	}
	if err := sys.CopyFile(eacSdboot, eacBoot); err != nil {
		return err
	}
	if err := os.Rename(tmp, eacInitrd); err != nil {
		return err
	}
	if err := sys.WriteFileAtomic(eacEntry, entry, 0644); err != nil {
		return err
	}
	if err := sys.WriteFileAtomic(eacLoader, eacLoaderCfg, 0644); err != nil {
		return err
	}
	if err := trustEAC(enroll); err != nil {
		return err
	}
	return verifyEAC(version)
}

func verifyEAC(version string) error {
	if err := checkLoader(); err != nil {
		return err
	}
	if err := trustEAC(false); err != nil {
		return err
	}
	entry, err := entryText(readText("/proc/cmdline"))
	if err != nil {
		return err
	}
	info, err := os.Stat(eacInitrd)
	if err != nil || info.Size() == 0 || readText(eacEntry) != strings.TrimSpace(entry) || readText(eacLoader) != strings.TrimSpace(eacLoaderCfg) ||
		!eacSigned(eacImage) || !eacSigned(eacBoot) || exec.Command("cmp", "-s", eacImage, filepath.Join("/usr/lib/modules", version, "vmlinuz")).Run() != nil ||
		exec.Command("cmp", "-s", eacBoot, eacSdboot).Run() != nil {
		return errors.New(i18n.T("The EAC boot files are missing or changed. Return to Limine and set up the test again."))
	}
	return nil
}
