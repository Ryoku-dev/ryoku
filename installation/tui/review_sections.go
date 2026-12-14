package main

import (
	"fmt"
	"strings"

	"ryoku-i18n"
)

func (m model) reviewSectionVisible() int { return clamp(m.listRows()-7, 2, 8) }

func (m model) reviewSectionRows() []string {
	var rows []string
	add := func(label, value string) { rows = append(rows, fmt.Sprintf("%-12s %s", label, value)) }
	switch m.reviewPage {
	case 0:
		rows = append(rows, i18n.T("Your desktop"), "")
		if m.universal() {
			add(i18n.T("System"), m.target.Label)
		}
		add(i18n.T("Desktop"), compositorLabel(m.picks["compositor"]))
		add(i18n.T("Browser"), browserLabel(m.picks["browser"]))
		add(i18n.T("Shell"), loginShellLabel(m.picks["login-shell"]))
		if m.variant != variantNixOS {
			add(i18n.T("Files"), fileManagerLabel(m.picks["file-manager"]))
		}
		rows = append(rows, "", i18n.T("Your account"))
		add(i18n.T("Computer"), m.picks["hostname"])
		add(i18n.T("Admin"), accountReviewName(m.picks["username"], m.accounts.adminFullName))
		add(i18n.T("Root"), rootReviewLabel(m.accounts.rootMode))
		for _, person := range m.accounts.people {
			add(i18n.T("Person"), accountReviewName(person.Name, person.FullName)+" · "+roleLabel(person.Role))
		}
		rows = append(rows, "", i18n.T("Language and time"))
		add(i18n.T("Keyboard"), m.picks["keyboard"])
		add(i18n.T("Locale"), m.picks["locale"])
		add(i18n.T("Time zone"), m.picks["timezone"])
		if m.variant != variantNixOS {
			add(i18n.T("Profile"), m.picks["profile"])
		}
		if flowIndex(m.flow, "gaming") >= 0 {
			gaming := i18n.T("No")
			if m.picks["gaming"] == "1" {
				gaming = i18n.T("Yes")
			}
			add(i18n.T("Gaming"), gaming)
		}
	case 1:
		rows = append(rows, i18n.T("Storage"), "")
		add(i18n.T("Disk"), m.diskDev)
		strategy := i18n.T("Unset")
		switch m.picks["disk"] {
		case "whole":
			strategy = i18n.T("Erase whole disk")
		case "alongside":
			strategy = i18n.T("Alongside existing system")
		}
		add(i18n.T("Strategy"), strategy)
		add(i18n.T("Encryption"), m.picks["encryption"])
		if m.signsBoot() {
			add(i18n.T("Secure Boot"), i18n.T("Signed with this machine's keys"))
		}
		firmware := "UEFI"
		if m.hwBIOS {
			firmware = i18n.T("Legacy BIOS")
		}
		add(i18n.T("Firmware"), firmware)
		if m.variant == variantNixOS {
			add(i18n.T("Size"), humanSize(m.diskBytes))
			break
		}
		boot := fmt.Sprintf("%d GiB ESP", m.espG)
		if m.picks["disk"] == "alongside" {
			switch {
			case m.probeVerdict == "create-esp":
				boot = i18n.T("New 2 GiB EFI partition in free space")
			case m.espMode() == "dedicated":
				boot = i18n.T("Dedicated Ryoku ESP; existing ESP untouched")
			default:
				boot = i18n.Tf("Shared %s ESP, backed up first", m.espKind)
			}
		}
		add(i18n.T("Boot"), boot)
		if m.picks["disk"] == "alongside" && m.espMode() != "dedicated" && m.existingBoot == "none" {
			rows = append(rows, i18n.T("Existing system starts through the firmware menu only."))
		}
		if m.picks["disk"] == "alongside" && m.espCount > 1 {
			rows = append(rows, i18n.Tf("%d EFI partitions found; Ryoku shares the %s ESP.", m.espCount, m.espKind))
		}
		add(i18n.T("Root"), fmt.Sprintf("%d GiB", m.availRoot()-m.swapG))
		add(i18n.T("Swap"), fmt.Sprintf("%d GiB", m.swapG))
		if m.sepHome {
			add(i18n.T("Home"), i18n.T("Separate subvolume"))
		}
		if m.snapshots {
			add(i18n.T("Snapshots"), i18n.T("On"))
		}
		if m.backups {
			add(i18n.T("Backups"), i18n.T("On"))
		}
		if len(m.kept) > 0 {
			add(i18n.T("Keep"), i18n.Tf("%d existing partitions", len(m.kept)))
		}
		if len(m.reclaim) > 0 {
			add(i18n.T("Reclaim"), i18n.Tf("%d prior partitions · %d GiB", len(m.reclaim), m.reclaimG))
		}
	case 2:
		selections := m.selectedApps()
		for _, group := range appGroupsForVariant(m.variant) {
			if len(group) == 0 {
				continue
			}
			rows = append(rows, group[0].Group)
			for _, app := range group {
				state := i18n.T("Skipped")
				if selections[app.ID] {
					state = i18n.T("Selected")
				}
				if app.Req != "" {
					state = i18n.T("Required")
				}
				rows = append(rows, fmt.Sprintf("  %-20s %s", app.Name, state))
			}
			rows = append(rows, "")
		}
	}
	return rows
}

func (m model) reviewSectionBody(width int) string {
	sections := []string{i18n.T("Overview"), i18n.T("Storage"), i18n.T("Apps")}
	var tabs []string
	for i, name := range sections {
		if m.reviewPage == i {
			tabs = append(tabs, bold(cBrand, name))
		} else {
			tabs = append(tabs, fg(cSub, name))
		}
	}
	rows := m.reviewSectionRows()
	visible := m.reviewSectionVisible()
	start := clamp(m.reviewScroll, 0, max(0, len(rows)-visible))
	end := min(len(rows), start+visible)
	lines := []string{strings.Join(tabs, fg(cDim, "  /  ")), fg(cDim, i18n.T("[ ] change section · ↑↓ scroll")), ""}
	for _, row := range rows[start:end] {
		lines = append(lines, fg(cText, truncW(row, width)))
	}
	for i := end - start; i < visible; i++ {
		lines = append(lines, "")
	}
	if len(rows) > visible {
		lines = append(lines, fg(cSub, fmt.Sprintf("%d–%d of %d", start+1, end, len(rows))))
	}
	switch m.picks["disk"] {
	case "whole":
		lines = append(lines, bold(cRed, i18n.Tf("ERASE whole disk: %s", m.diskDev)))
	case "alongside":
		lines = append(lines, bold(cText, i18n.Tf("Alongside on %s", m.diskDev)))
	default:
		lines = append(lines, bold(cRed, i18n.T("Disk strategy is not set.")))
	}
	if m.bitlocker {
		lines = append(lines, fg(cYell, i18n.T("Windows may need its BitLocker recovery key.")))
	}
	if len(m.reclaim) > 0 {
		lines = append(lines, fg(cRed, i18n.Tf("%d previous Ryoku partitions will be reclaimed.", len(m.reclaim))))
	}
	if reason := m.reviewBlockReason(); reason != "" {
		lines = append(lines, bold(cRed, "⚠ "+reason))
	}
	question := i18n.T("Install with these choices?")
	if m.dry {
		question = i18n.T("Run a dry run with these choices?")
	}
	lines = append(lines, fg(cSub, question))
	if m.wipeStage == 1 {
		lines = append(lines, m.eraseAckLines()...)
	} else if m.variant == variantNixOS {
		lines = append(lines, fg(cYell, i18n.T("Confirming asks you to type the exact disk path.")))
	} else if m.needsEraseAck() {
		lines = append(lines, fg(cYell, i18n.T("Confirming asks you to type ERASE.")))
	}
	return strings.Join(lines, "\n")
}
