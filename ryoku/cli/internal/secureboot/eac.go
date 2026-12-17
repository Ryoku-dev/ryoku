package secureboot

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"

	"ryoku-cli/internal/sys"
	i18n "ryoku-i18n"
)

const (
	eacKernel   = "linux-cachyos-eac"
	eacTrial    = "/var/lib/ryoku/eac-trial"
	eacRefresh  = "/run/ryoku-eac-refresh"
	eacPreHook  = "/usr/share/libalpm/hooks/05-ryoku-eac.hook"
	eacPostHook = "/usr/share/libalpm/hooks/99-ryoku-eac.hook"
)

func eacUsage() string {
	return i18n.T("Usage: ryoku secureboot eac <command>\n\n  state           show requirements and boot selection as JSON\n  enable [--yes]  install signed CachyOS files, trust its CA and queue one test boot\n  confirm         check the test boot and make it the default\n  disable         cancel the test or restore Limine as default\n")
}

func runEac(args []string) error {
	if len(args) == 0 || slices.Contains([]string{"-h", "--help", "help"}, args[0]) {
		fmt.Print(eacUsage())
		return nil
	}
	action := args[0]
	if len(args) != 1 && !(len(args) == 2 && action == "enable" && args[1] == "--yes") {
		return errors.New(eacUsage())
	}
	switch action {
	case "state":
		return json.NewEncoder(os.Stdout).Encode(eacState())
	case "before-update":
		if !sys.Exists(eacTrial) {
			return nil
		}
	case "after-update":
		if !sys.Exists(eacRefresh) {
			return nil
		}
	case "enable", "confirm", "disable":
	default:
		return errors.New(eacUsage())
	}
	if os.Geteuid() != 0 {
		self, err := os.Executable()
		if err != nil {
			return err
		}
		return sys.Sudo(append([]string{self, "secureboot", "eac"}, args...)...)
	}
	p, err := bootESP()
	if err != nil {
		return err
	}
	f, err := p.read()
	if err != nil {
		return err
	}
	if action == "disable" || action == "before-update" {
		if f.enabled() && (!sys.Exists(loader) || !sealed()) {
			return errors.New(i18n.T("Repair the Limine recovery entry with ryoku secureboot seal first."))
		}
		if err := p.set(f, "disable"); err != nil {
			return err
		}
		if action == "before-update" && (f.enabled() || f.queued()) {
			if err := sys.WriteFileAtomic(eacRefresh, "trial\n", 0600); err != nil {
				return err
			}
		} else if action == "disable" {
			os.Remove(eacRefresh)
		}
		return removeTrial()
	}
	if action == "after-update" {
		if err := os.Remove(eacRefresh); err != nil {
			return err
		}
		if !sys.PkgInstalled(eacKernel) {
			return nil
		}
	}
	if err := eacRequirements(); err != nil {
		return err
	}
	if f.next != "" || f.order[0] != f.limine || (f.eac != "" && slices.Contains(f.order, f.eac)) {
		return errors.New(i18n.T("Put Limine first and finish any pending one-time boot before testing Easy Anti-Cheat."))
	}
	if action == "enable" {
		if f.current != f.limine {
			return errors.New(i18n.T("Start Ryoku from its normal Limine entry first."))
		}
		if err := checkLoader(); err != nil {
			return err
		}
		if !sealed() || !enrolled() {
			return errors.New(i18n.T("Check the Limine seal and enrolled keys with ryoku secureboot status."))
		}
		fmt.Println(i18n.T("Install the signed CachyOS kernel and boot manager and trust the CachyOS EAC certificate in firmware? This trust remains after switching back. Save your BitLocker recovery key first."))
		if len(args) == 1 && !confirm() {
			return errors.New(i18n.T("Nothing changed."))
		}
		if err := removeTrial(); err != nil {
			return err
		}
		if err := installEAC(); err != nil {
			return err
		}
	}
	// Package hooks acquire this lock themselves. Only take it once pacman exits.
	lock, err := os.OpenFile(bootLock, os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	if !sealed() || !enrolled() {
		return errors.New(i18n.T("Check the Limine seal and enrolled keys with ryoku secureboot status."))
	}
	now, err := p.read()
	if err != nil {
		return err
	}
	if !slices.Equal(now.order, f.order) || now.next != "" || now.eac != f.eac || now.limine != f.limine {
		return errors.New(i18n.T("The firmware boot entries changed. Check them before trying again."))
	}
	version, err := eacVersion()
	if err != nil {
		return err
	}
	if action == "confirm" {
		if !trialBoot(f, version) {
			return errors.New(i18n.T("Only the tested Easy Anti-Cheat kernel can become the default."))
		}
		if err := verifyEAC(version); err != nil {
			return err
		}
		// eac-status only tests the running kernel on an EAC boot.
		if err := sys.Run("eac-status"); err != nil {
			return fmt.Errorf(i18n.T("CachyOS checks failed. Run sudo eac-status for details. Limine remains the default: %w"), err)
		}
		return p.set(f, "confirm")
	}
	if err := stageEAC(version, action == "enable"); err != nil {
		return err
	}
	f, err = p.create(f)
	if err != nil {
		return err
	}
	if err := sys.WriteFileAtomic(eacTrial, f.eac+" "+version+" "+readText("/proc/sys/kernel/random/boot_id")+"\n", 0644); err != nil {
		return err
	}
	if err := p.set(f, "trial"); err != nil {
		return err
	}
	fmt.Println(i18n.T("Restart to test Easy Anti-Cheat once. In Settings → About, choose Keep as default after the test. Otherwise the next restart returns to Limine."))
	return nil
}

func removeTrial() error {
	err := os.Remove(eacTrial)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func readText(path string) string {
	raw, _ := os.ReadFile(path)
	return strings.TrimSpace(string(raw))
}

func output(name string, args ...string) string {
	raw, err := sys.RunOut(name, args...)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(raw)
}

func trialBoot(f firmware, version string) bool {
	parts := strings.Fields(readText(eacTrial))
	return f.eac != "" && f.current == f.eac && len(parts) == 3 && parts[0] == f.eac && parts[1] == version &&
		parts[2] != readText("/proc/sys/kernel/random/boot_id") && strings.HasSuffix(version, "-cachyos-eac") && version == readText("/proc/sys/kernel/osrelease")
}

type eacReport struct {
	On      bool   `json:"on"`
	Pending bool   `json:"pending"`
	Trial   bool   `json:"trial"`
	Blocked string `json:"blocked"`
}

func eacState() eacReport {
	var st eacReport
	// Unprivileged. A missing prerequisite must never hide the way back.
	dev := output("findmnt", "-nro", "SOURCE", "--mountpoint", "/boot")
	p := esp{dev, output("lsblk", "-ndo", "PARTUUID", dev)}
	f, err := p.read()
	if err == nil {
		st.On = f.enabled()
		st.Pending = f.queued()
		st.Trial = !st.On && !st.Pending && trialBoot(f, readText("/proc/sys/kernel/osrelease"))
		if st.On || st.Pending || st.Trial {
			return st
		}
	}
	if req := eacRequirements(); req != nil {
		st.Blocked = req.Error()
	} else if err != nil {
		st.Blocked = err.Error()
	} else if f.current != f.limine || f.order[0] != f.limine {
		st.Blocked = i18n.T("Start with the normal Ryoku Limine entry first in the firmware boot order.")
	} else if f.next != "" {
		st.Blocked = i18n.T("Another one-time boot is pending. Restart first.")
	}
	return st
}

func eacRequirements() error {
	tpm := readText("/sys/class/tpm/tpm0/tpm_version_major")
	dmar, _ := filepath.Glob("/sys/firmware/acpi/tables/DMAR*")
	ivrs, _ := filepath.Glob("/sys/firmware/acpi/tables/IVRS*")
	var needs []string
	if runtime.GOARCH != "amd64" || !sys.Exists(efiVars) || !sys.Has("pacman") {
		return errors.New(i18n.T("Requires x86-64 UEFI and Ryoku on Arch or CachyOS."))
	}
	if !sys.PkgInstalled("linux-cachyos") {
		needs = append(needs, i18n.T("CachyOS kernel (linux-cachyos)"))
	}
	if !sys.Has("eac-status") || !sys.PkgInstalled("cachyos-settings") {
		needs = append(needs, i18n.T("updated cachyos-settings with eac-status"))
	}
	if !efiFlag("SecureBoot") || efiFlag("SetupMode") || !sealOn() {
		needs = append(needs, i18n.T("Ryoku Secure Boot"))
	}
	if tpm != "2" {
		needs = append(needs, i18n.T("TPM 2.0"))
	}
	if len(dmar)+len(ivrs) == 0 {
		needs = append(needs, i18n.T("IOMMU (VT-d or AMD-Vi)"))
	}
	if len(needs) > 0 {
		return fmt.Errorf(i18n.T("Required: %s."), strings.Join(needs, ", "))
	}
	if strings.Contains(readText("/proc/cmdline"), ".snapshots") {
		return errors.New(i18n.T("Leave the snapshot and boot Ryoku normally first."))
	}
	if !sys.Exists(eacPreHook) || !sys.Exists(eacPostHook) {
		return errors.New(i18n.T("Update Ryoku to install the Easy Anti-Cheat kernel update hooks."))
	}
	return supported(true)
}
