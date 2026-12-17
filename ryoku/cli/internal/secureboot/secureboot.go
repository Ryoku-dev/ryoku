// Package secureboot is `ryoku secureboot`: Secure Boot with keys made on this
// machine. sbctl owns the keys and limine-entry-tool signs every boot file it
// writes once they exist; what is left here is the order that never strands the
// machine, and keeping Limine sealed to a menu several tools write.
//
// EFI/BOOT/BOOTX64.EFI stays unsigned and unsealed on purpose. Firmware refuses
// it while Secure Boot is on, and with it off that loader still boots when a
// broken seal makes the signed one halt.
package secureboot

import (
	"bufio"
	"bytes"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"ryoku-cli/internal/sys"
	i18n "ryoku-i18n"
)

const (
	sealKey  = "ENABLE_ENROLL_LIMINE_CONFIG"
	efiVars  = "/sys/firmware/efi/efivars/"
	globalID = "-8be4df61-93ca-11d2-aa0d-00e098032b8c"
	dbVar    = efiVars + "db-d719b2cb-3d3a-4596-a3bc-dad00e67656f"
	dbCert   = "/var/lib/sbctl/keys/db/db.pem"
	// the lock limine-entry-tool and limine-snapper-sync hold while they write
	bootLock = "/run/lock/boot-partition.lock"
)

var (
	defaults = "/etc/default/limine"
	menu     = "/boot/limine.conf"
	loader   = "/boot/EFI/limine/limine_x64.efi"
	ukiDir   = "/boot/EFI/Linux"

	sealUnits = []string{"ryoku-boot-seal.path", "ryoku-boot-seal-shutdown.service"}

	signed = signedBySbctl
)

func Run(args []string) error {
	if len(args) == 0 {
		return errors.New(usage())
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Print(usage())
		return nil
	case "eac":
		return runEac(args[1:])
	case "state":
		// what Ryoku Hub shows; it reads only what any user may read
		return json.NewEncoder(os.Stdout).Encode(readState())
	case "enable", "disable", "status", "seal":
	default:
		return errors.New(usage())
	}
	// /boot and the keys are root's.
	if os.Geteuid() != 0 {
		self, err := os.Executable()
		if err != nil {
			return err
		}
		return sys.Sudo(append([]string{self, "secureboot"}, args...)...)
	}
	switch args[0] {
	case "enable":
		mode := ""
		if len(args) > 1 {
			mode = args[1]
		}
		return enable(mode)
	case "disable":
		return disable()
	case "status":
		return status()
	}
	return seal()
}

func usage() string {
	return i18n.T("Usage: ryoku secureboot <command>\n\n  status          show whether Secure Boot is on and every boot file is signed\n  state           the same in brief, as JSON, for Ryoku Hub\n  enable [--yes]  make this machine's keys, sign its boot files and enroll the keys\n  disable         stop sealing the boot menu; needs Secure Boot off in the firmware\n  eac <command>   test Easy Anti-Cheat mode or restore Limine\n  seal            reseal Limine after /boot/limine.conf changed (runs on its own)\n")
}

type state struct {
	On        bool   `json:"on"`
	SetupMode bool   `json:"setupMode"`
	Prepared  bool   `json:"prepared"`
	Blocked   string `json:"blocked"`
}

func readState() state {
	st := state{On: efiFlag("SecureBoot"), SetupMode: efiFlag("SetupMode"), Prepared: sealOn()}
	if err := supported(false); err != nil && !st.On {
		st.Blocked = err.Error()
	}
	return st
}

// enable takes "", "--yes", or "--installer": the installer runs it inside the
// new system, where the firmware started the USB and may still hold its keys.
func enable(mode string) error {
	installing := mode == "--installer"
	if err := supported(installing); err != nil {
		return err
	}
	setup := efiFlag("SetupMode")
	if !setup && !enrolled() && !installing {
		return errors.New(i18n.T("the firmware already holds other keys (usually the factory ones), so this machine's\ncannot be added.\n\n  1. Windows with BitLocker? Suspend it and save the recovery key first.\n  2. Run `systemctl reboot --firmware-setup`.\n  3. Under Secure Boot, clear or delete all keys (often called Setup Mode). Do not\n     pick \"restore factory keys\".\n  4. Boot Ryoku and run `ryoku secureboot enable` again."))
	}

	fmt.Println(i18n.T("This makes signing keys on this machine, signs its boot files and adds the keys\nto the firmware beside Microsoft's, so Windows and graphics cards keep working.\nSnapshots taken before now will boot only with Secure Boot off."))
	if src, _ := sys.RunOut("findmnt", "-no", "SOURCE", "/"); !strings.HasPrefix(src, "/dev/mapper/") {
		fmt.Println(i18n.T("This disk is not encrypted: anyone holding it can copy the signing key."))
	}
	if b, _ := os.ReadFile(menu); bytes.Contains(b, []byte("\n/Windows")) {
		fmt.Println(i18n.T("Windows may ask for its BitLocker recovery key on the next start."))
	}
	if mode == "" && !confirm() {
		return errors.New(i18n.T("nothing was changed"))
	}

	if !sys.Has("sbctl") {
		if err := sys.Run("pacman", "-S", "--needed", "--noconfirm", "sbctl"); err != nil {
			return fmt.Errorf(i18n.T("could not install sbctl: %w"), err)
		}
	}
	if !sys.Exists(dbCert) {
		if err := sys.Run("sbctl", "create-keys"); err != nil {
			return err
		}
	}
	// Everything is signed and checked before the firmware learns the keys: until
	// then a failure leaves a machine that boots as it did.
	if err := signAll(); err != nil {
		// An unsealed Limine starts under Secure Boot and then checks nothing.
		if efiFlag("SecureBoot") {
			return err
		}
		return errors.Join(err, unseal())
	}
	if setup {
		if err := sys.Run("sbctl", "enroll-keys", "--microsoft"); err != nil {
			return fmt.Errorf(i18n.T("the firmware refused the keys, and Secure Boot is still off: %w"), err)
		}
	}
	if !setup && !enrolled() {
		fmt.Println(i18n.T("The boot files are signed. Clear the Secure Boot keys in the firmware, start Ryoku\nand run `ryoku secureboot enable` to add this machine's."))
		return nil
	}
	fmt.Println(i18n.T("\nReady. Reboot, turn Secure Boot on in the firmware if it is not on already, then\ncheck with `ryoku secureboot status`.\nIf Ryoku ever fails to start: turn Secure Boot off and pick the disk itself, not\n\"Ryoku\", in the firmware's boot menu."))
	return nil
}

func signAll() error {
	if err := setSeal("yes"); err != nil {
		return err
	}
	if err := sys.Run("limine-update"); err != nil {
		return fmt.Errorf(i18n.T("could not rebuild the signed boot files: %w"), err)
	}
	if err := seal(); err != nil {
		return err
	}
	for _, uki := range kernels() {
		if !signed(uki) {
			return fmt.Errorf(i18n.T("%s was not signed"), uki)
		}
	}
	return sys.Run("systemctl", append([]string{"enable", "--now"}, sealUnits...)...)
}

// supported names the layouts whose whole chain is ours to sign.
func supported(installing bool) error {
	raw, _ := os.ReadFile(menu)
	boots, _ := sys.RunOut("efibootmgr")
	switch {
	case !sys.Exists(efiVars):
		return errors.New(i18n.T("this machine did not start through UEFI, which Secure Boot needs"))
	case !sys.Has("limine-enroll-config"):
		return errors.New(i18n.T("this works on Arch and CachyOS installs that boot with Limine"))
	case sys.Exists("/boot/ryoku-limine.efi"):
		return errors.New(i18n.T("an install that shares another system's boot partition is not supported yet"))
	case !sys.Exists("/usr/lib/systemd/system/" + sealUnits[0]):
		return errors.New(i18n.T("run `ryoku update` first; this install is missing the boot menu seal"))
	case !bytes.Contains(raw, []byte("boot():/EFI/Linux/")) || len(kernels()) == 0:
		return errors.New(i18n.T("the boot menu still starts a plain kernel, which firmware cannot check; run `ryoku doctor` first"))
	case !installing && !bootedLimine(boots):
		return errors.New(i18n.T("the firmware starts the fallback loader instead of the \"Ryoku\" or \"Limine\" entry; put that entry first in its boot order, reboot and try again"))
	}
	return nil
}

func disable() error {
	if efiFlag("SecureBoot") {
		return errors.New(i18n.T("Secure Boot is still on, and without the seal it would protect nothing; turn it off in\nthe firmware first (`systemctl reboot --firmware-setup`), then run this again"))
	}
	if err := unseal(); err != nil {
		return err
	}
	fmt.Println(i18n.T("The boot menu is no longer sealed. Keep Secure Boot off until you run\n`ryoku secureboot enable` again."))
	return nil
}

func unseal() error {
	if err := setSeal("no"); err != nil {
		return err
	}
	return errors.Join(
		sys.Run("limine-enroll-config"),
		sys.Run("systemctl", append([]string{"disable", "--now"}, sealUnits...)...))
}

func status() error {
	// A tool may have written the menu a moment ago; settle it before judging.
	sealErr := seal()
	ok := true
	line := func(good bool, yes, no string) {
		if good {
			fmt.Println(sys.Green("✓"), yes)
			return
		}
		ok = false
		fmt.Println(sys.Red("✗"), no)
	}
	line(efiFlag("SecureBoot"), i18n.T("Secure Boot is on"), i18n.T("Secure Boot is off; turn it on in the firmware"))
	line(enrolled(), i18n.T("the firmware trusts this machine's keys"), i18n.T("the firmware does not trust this machine's keys; run `ryoku secureboot enable`"))
	line(sealOn() && sealed(), i18n.T("the boot menu is sealed"), i18n.T("the boot menu is not sealed; run `ryoku secureboot enable`"))
	for _, uki := range kernels() {
		line(signed(uki), fmt.Sprintf(i18n.T("%s is signed"), uki), fmt.Sprintf(i18n.T("%s is not signed"), uki))
	}
	if !ok {
		return errors.Join(sealErr, errors.New(i18n.T("Secure Boot does not protect this machine")))
	}
	return nil
}

// seal enrolls the menu's checksum into the signed Limine. limine-entry-tool
// does it for its own writes; the doctor, the boot guard, the Windows entry and
// a user's editor write the same file, and Limine halts on any mismatch.
func seal() error {
	if !sealOn() {
		return nil
	}
	// the installer's chroot starts with an empty /run
	if err := os.MkdirAll(filepath.Dir(bootLock), 0o755); err != nil {
		return err
	}
	lock, err := os.OpenFile(bootLock, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	if sealed() {
		return nil
	}
	err = sys.Run("limine-enroll-config")
	if sealed() {
		return nil
	}
	return errors.Join(err, fmt.Errorf(i18n.T("%s does not match %s; do not reboot before `ryoku secureboot seal` succeeds"), loader, menu))
}

func sealed() bool {
	sum, err := sys.RunOut("b2sum", menu)
	if err != nil || len(strings.Fields(sum)) == 0 {
		return false
	}
	bin, err := os.ReadFile(loader)
	return err == nil && bytes.Contains(bin, []byte(strings.Fields(sum)[0])) && signed(loader)
}

var sealLine = regexp.MustCompile(`(?m)^\s*` + sealKey + `\s*=\s*"?(\w*)"?\s*$`)

func sealOn() bool {
	raw, _ := os.ReadFile(defaults)
	found := sealLine.FindAllSubmatch(raw, -1)
	return len(found) > 0 && string(found[len(found)-1][1]) == "yes"
}

func setSeal(value string) error {
	raw, err := os.ReadFile(defaults)
	if err != nil {
		return err
	}
	kept := strings.TrimRight(string(sealLine.ReplaceAll(raw, nil)), "\n")
	return sys.WriteFileAtomic(defaults, kept+"\n"+sealKey+"="+value+"\n", 0o644)
}

// signedBySbctl reads the JSON: `sbctl verify` exits 0 for an unsigned file too.
func signedBySbctl(path string) bool {
	out, err := exec.Command("sbctl", "verify", "--json", path).Output()
	var files []struct {
		Signed int `json:"is_signed"`
	}
	return err == nil && json.Unmarshal(out, &files) == nil && len(files) == 1 && files[0].Signed == 1
}

func kernels() []string {
	found, _ := filepath.Glob(filepath.Join(ukiDir, "*.efi"))
	return found
}

var bootCurrent = regexp.MustCompile(`(?m)^BootCurrent: ([0-9A-Fa-f]{4})`)

// bootedLimine says the entry that started this boot loads the signed Limine.
func bootedLimine(efibootmgr string) bool {
	current := bootCurrent.FindStringSubmatch(efibootmgr)
	if current == nil {
		return false
	}
	for _, line := range strings.Split(efibootmgr, "\n") {
		if strings.HasPrefix(line, "Boot"+current[1]) {
			return strings.Contains(strings.ToLower(line), "limine_x64.efi")
		}
	}
	return false
}

// efiFlag reads a one-byte global variable behind its four attribute bytes.
func efiFlag(name string) bool {
	raw, err := os.ReadFile(efiVars + name + globalID)
	return err == nil && len(raw) == 5 && raw[4] == 1
}

func enrolled() bool {
	cert, err := os.ReadFile(dbCert)
	if err != nil {
		return false
	}
	block, _ := pem.Decode(cert)
	db, err := os.ReadFile(dbVar)
	return err == nil && block != nil && bytes.Contains(db, block.Bytes)
}

func confirm() bool {
	fmt.Print(i18n.T("Continue? [y/N] "))
	answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes"
}
