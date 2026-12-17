package secureboot

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"ryoku-cli/internal/sys"
	i18n "ryoku-i18n"
)

const (
	eacLabel = "Ryoku Easy Anti-Cheat"
	eacPath  = `\EFI\ryoku-eac\systemd-bootx64.efi`
)

type firmware struct {
	current, next, limine, eac string
	order                      []string
}

var (
	orderLine = regexp.MustCompile(`(?m)^BootOrder: ([0-9A-Fa-f]{4}(?:,[0-9A-Fa-f]{4})*)$`)
	nextLine  = regexp.MustCompile(`(?m)^BootNext: ([0-9A-Fa-f]{4})$`)
	entryLine = regexp.MustCompile(`(?mi)^Boot([0-9a-f]{4})([* ]) (.*?)\s+HD\([0-9]+,GPT,([^,]+),[^)]*\)/(?:File\()?([^\r\n)]+)\)?$`)
)

// A label alone can select a different disk or an obsolete loader.
func parseFirmware(raw, uuid string) (firmware, error) {
	var f firmware
	order, current := orderLine.FindStringSubmatch(raw), bootCurrent.FindStringSubmatch(raw)
	if order == nil || current == nil || uuid == "" {
		return f, errors.New(i18n.T("Could not read the UEFI boot order or the boot partition ID."))
	}
	f.order = strings.Split(strings.ToUpper(order[1]), ",")
	f.current = strings.ToUpper(current[1])
	if m := nextLine.FindStringSubmatch(raw); m != nil {
		f.next = strings.ToUpper(m[1])
	}
	for _, m := range entryLine.FindAllStringSubmatch(raw, -1) {
		if !strings.EqualFold(m[4], uuid) {
			continue
		}
		id := strings.ToUpper(m[1])
		switch {
		case strings.EqualFold(m[5], eacPath):
			if m[2] != "*" || m[3] != eacLabel || f.eac != "" {
				return f, errors.New(i18n.T("Check for duplicate or inactive Ryoku Easy Anti-Cheat firmware entries."))
			}
			f.eac = id
		case strings.EqualFold(m[5], `\EFI\limine\limine_x64.efi`) && m[2] == "*" && slices.Contains(f.order, id):
			if f.limine != "" {
				return f, errors.New(i18n.T("More than one active Limine entry uses this boot partition."))
			}
			f.limine = id
		}
	}
	if f.limine == "" {
		return f, errors.New(i18n.T("An active Ryoku Limine firmware entry is required for recovery."))
	}
	return f, nil
}

type esp struct{ dev, uuid string }

func bootESP() (esp, error) {
	dev := output("findmnt", "-nro", "SOURCE", "--mountpoint", "/boot", "-t", "vfat")
	if !strings.HasPrefix(dev, "/dev/") || output("bootctl", "--print-esp-path") != "/boot" {
		return esp{}, errors.New(i18n.T("Easy Anti-Cheat needs a dedicated EFI system partition mounted at /boot."))
	}
	return esp{dev, output("lsblk", "-ndo", "PARTUUID", dev)}, nil
}

func (p esp) read() (firmware, error) {
	return parseFirmware(output("efibootmgr"), p.uuid)
}

func (p esp) create(f firmware) (firmware, error) {
	if f.eac != "" {
		return f, nil
	}
	disk := output("lsblk", "-ndo", "PKNAME", p.dev)
	part := readText("/sys/class/block/" + filepath.Base(p.dev) + "/partition")
	if disk == "" || part == "" {
		return f, errors.New(i18n.T("Could not identify the disk and partition for /boot."))
	}
	if err := sys.Run("efibootmgr", "--quiet", "--create-only", "--disk", "/dev/"+disk, "--part", part, "--label", eacLabel, "--loader", eacPath); err != nil {
		return f, err
	}
	after, err := p.read()
	if err != nil {
		return after, err
	}
	if after.eac == "" || !slices.Equal(after.order, f.order) {
		return after, errors.New(i18n.T("Firmware did not create a separate entry with Limine still first. Check the boot order before restarting."))
	}
	return after, nil
}

func (f firmware) enabled() bool { return f.eac != "" && f.order[0] == f.eac }
func (f firmware) queued() bool  { return f.eac != "" && f.next == f.eac }

// Enabling prepends just our entry. Disabling drops it and preserves the
// relative order of Windows, recovery media and other firmware entries.
func (f firmware) normalOrder() []string {
	order := []string{f.limine}
	for _, id := range f.order {
		if id != f.limine && id != f.eac {
			order = append(order, id)
		}
	}
	return order
}

func (p esp) set(f firmware, action string) error {
	var args []string
	order, next := f.order, f.next
	switch action {
	case "trial":
		if f.next != "" || f.eac == "" || f.order[0] != f.limine || slices.Contains(f.order, f.eac) {
			return errors.New(i18n.T("Start with Limine first and no pending one-time boot."))
		}
		next = f.eac
		args = []string{"--bootnext", next}
	case "confirm":
		if f.next != "" || f.eac == "" || f.current != f.eac || f.order[0] != f.limine || slices.Contains(f.order, f.eac) {
			return errors.New(i18n.T("Start the one-time Easy Anti-Cheat boot before making it the default."))
		}
		order = append([]string{f.eac}, f.order...)
		args = []string{"--bootorder", strings.Join(order, ",")}
	case "disable":
		if f.queued() {
			next = ""
			args = []string{"--delete-bootnext"}
		} else if f.enabled() {
			order = f.normalOrder()
			args = []string{"--bootorder", strings.Join(order, ",")}
		} else {
			return nil
		}
	default:
		return errors.New(eacUsage())
	}
	if err := sys.Run("efibootmgr", append([]string{"--quiet"}, args...)...); err != nil {
		return err
	}
	after, err := p.read()
	if err != nil {
		return err
	}
	if !slices.Equal(after.order, order) || after.next != next || after.eac != f.eac || after.limine != f.limine {
		return fmt.Errorf(i18n.T("Firmware did not keep the requested change. Check the boot order before restarting."))
	}
	if action == "disable" && after.enabled() {
		return p.set(after, action)
	}
	return nil
}
