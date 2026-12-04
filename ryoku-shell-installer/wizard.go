package main

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/term"
	"ryoku-i18n"
)

var wizardTheme = term.NewTheme(palette.Dark)
var wizardReducedMotion bool

func initWizardTheme() {
	desktop := palette.ReadDesktop()
	wizardTheme = term.NewThemeFor(desktop)
	wizardReducedMotion = desktop.ReduceMotion
	r := wizardTheme.Roles
	cBg, cText, cSub, cDim, cLine = r.Ground, r.Fg, r.Fg2, r.Fg3, r.Vein
	cSelection, cBrand = r.Select(), r.GoldInk
}

type wizardTickMsg struct{ epoch int }

func (m model) wizardTick() tea.Cmd {
	epoch := m.wizardEpoch
	return tea.Tick(25*time.Millisecond, func(time.Time) tea.Msg { return wizardTickMsg{epoch} })
}
func (m *model) wizardMovePage(delta int) tea.Cmd {
	before := m.wizardPage
	m.wizardPage = clamp(m.wizardPage+delta, 0, 4)
	if before == m.wizardPage {
		return nil
	}
	m.wizardSelectFirst()
	m.wizardEpoch++
	if wizardReducedMotion {
		m.wizardAnim = 6
		return nil
	}
	m.wizardAnim = 0
	return m.wizardTick()
}

func (m model) wizardGroups() []string {
	var groups []string
	for _, it := range m.items {
		if it.on == nil || it.group == "" {
			continue
		}
		found := false
		for _, g := range groups {
			if g == it.group {
				found = true
				break
			}
		}
		if !found {
			groups = append(groups, it.group)
		}
	}

	// Lead with the project's own apps, then keep the rest in catalogue order.
	for i, g := range groups {
		if g == i18n.T("Ryoku apps") && i > 0 {
			groups = append([]string{g}, append(groups[:i], groups[i+1:]...)...)
			break
		}
	}
	return groups
}

func (m model) wizardIndices() []int {
	var indices []int
	groups := m.wizardGroups()
	for i, it := range m.items {
		switch m.wizardPage {
		case 1:
			if it.pick != nil {
				indices = append(indices, i)
			}
		case 2:
			if it.on != nil && len(groups) > 0 && it.group == groups[clamp(m.wizardGroup, 0, len(groups)-1)] {
				indices = append(indices, i)
			}
		case 3:
			if it.on != nil && it.group == "" {
				indices = append(indices, i)
			}
		}
	}
	return indices
}
func (m *model) wizardSelectFirst() {
	if rows := m.wizardIndices(); len(rows) > 0 {
		m.sel = rows[0]
	}
}
func (m *model) wizardKey(key tea.Key) tea.Cmd {
	if key.Mod&^(tea.ModCapsLock|tea.ModNumLock|tea.ModScrollLock|tea.ModShift) != 0 {
		return nil
	}
	if key.Code == 'q' {
		return tea.Quit
	}
	if key.Code == tea.KeyEscape || key.Code == tea.KeyBackspace {
		return m.wizardMovePage(-1)
	}
	if key.Code == tea.KeyEnter {
		if m.wizardPage == 4 {
			m.confirm = true
			return nil
		}
		return m.wizardMovePage(1)
	}
	if m.wizardPage == 2 && (key.Code == tea.KeyTab || key.Code == ']' || key.Code == '[') {
		groups := m.wizardGroups()
		if len(groups) > 0 {
			delta := 1
			if key.Code == '[' || key.Mod&tea.ModShift != 0 {
				delta = -1
			}
			m.wizardGroup = (m.wizardGroup + delta + len(groups)) % len(groups)
			m.wizardSelectFirst()
		}
		return nil
	}
	if m.wizardPage == 4 {
		if key.Code == tea.KeyTab || key.Code == ']' || key.Code == '[' {
			delta := 1
			if key.Code == '[' || key.Mod&tea.ModShift != 0 {
				delta = -1
			}
			m.wizardReviewPage = (m.wizardReviewPage + delta + 3) % 3
			m.wizardReviewScroll = 0
			return nil
		}
		rows := m.wizardReviewRows()
		switch key.Code {
		case tea.KeyDown, 'j':
			m.wizardReviewScroll = min(m.wizardReviewScroll+1, max(0, len(rows)-m.wizardReviewVisible()))
		case tea.KeyUp, 'k':
			m.wizardReviewScroll = max(0, m.wizardReviewScroll-1)
		}
		return nil
	}
	rows := m.wizardIndices()
	if len(rows) == 0 {
		return nil
	}
	pos := 0
	for i, row := range rows {
		if row == m.sel {
			pos = i
			break
		}
	}
	switch key.Code {
	case tea.KeyDown, 'j':
		m.sel = rows[min(pos+1, len(rows)-1)]
	case tea.KeyUp, 'k':
		m.sel = rows[max(pos-1, 0)]
	case tea.KeyLeft, 'h':
		if m.items[m.sel].pick != nil {
			cyclePlanChoice(m.items[m.sel], -1)
			m.syncPlanConstraints()
		}
	case tea.KeyRight, 'l':
		if m.items[m.sel].pick != nil {
			cyclePlanChoice(m.items[m.sel], 1)
			m.syncPlanConstraints()
		}
	case tea.KeySpace:
		it := m.items[m.sel]
		if it.on != nil && !it.locked {
			*it.on = !*it.on
			if m.p != nil {
				m.p.azertyExclusive(it.on)
			}
		}
	}
	return nil
}

func (m model) wizardFooter() string {
	if m.confirm {
		return keyHint("Enter / y", i18n.T("confirm")) + hintSep() + keyHint("Esc / n", i18n.T("cancel"))
	}
	hints := keyHint("Enter", i18n.T("continue"))
	switch m.wizardPage {
	case 1:
		hints = keyHint("↑↓", i18n.T("move")) + hintSep() + keyHint("←→", i18n.T("choose")) + hintSep() + hints
	case 2:
		hints = keyHint("↑↓", i18n.T("move")) + fg(cLine, " · ") + keyHint("Space", i18n.T("select")) + fg(cLine, " · ") + keyHint("Tab", i18n.T("category")) + fg(cLine, " · ") + keyHint("Enter", i18n.T("next"))
	case 3:
		hints = keyHint("↑↓", i18n.T("move")) + hintSep() + keyHint("Space", i18n.T("change")) + hintSep() + hints
	case 4:
		hints = keyHint("Tab", i18n.T("section")) + hintSep() + keyHint("↑↓", i18n.T("scroll")) + hintSep() + keyHint("Enter", i18n.T("continue"))
	}
	if m.wizardPage > 0 {
		hints += hintSep() + keyHint("Esc", i18n.T("back"))
	}
	return hints + hintSep() + keyHint("q", i18n.T("quit"))
}

func (m model) viewWizardWizard() string {
	width := clamp(m.w-8, 64, 104)
	pages := []string{i18n.T("Welcome"), i18n.T("Desktop"), i18n.T("Apps"), i18n.T("System"), i18n.T("Review")}
	var trail []string
	for i, name := range pages {
		label := fmt.Sprintf("%d %s", i+1, name)
		if i == m.wizardPage {
			label = bold(cBrand, label)
		} else if i < m.wizardPage {
			label = fg(cText, label)
		} else {
			label = fg(cSub, label)
		}
		trail = append(trail, label)
	}
	frac := float64(m.wizardPage+1) / float64(len(pages))
	if m.wizardAnim < 6 && m.wizardPage > 0 {
		frac = (float64(m.wizardPage) + float64(m.wizardAnim)/6) / float64(len(pages))
	}
	var b strings.Builder
	b.WriteString(strings.Join(trail, fg(cLine, "  ·  ")) + "\n")
	b.WriteString(term.RenderBlade(wizardTheme, width, frac, palette.Idle) + "\n\n")
	switch m.wizardPage {
	case 0:
		b.WriteString(bold(cText, i18n.T("A desktop that feels like yours")) + "\n")
		b.WriteString(fg(cSub, i18n.T("Choose your tools, review the plan, and explore Ryoku.")) + "\n\n")
		b.WriteString(bold(cText, i18n.T("Your machine")) + "\n")
		if m.f != nil {
			b.WriteString(fg(cText, truncWords(m.f.hostname+" · "+m.f.distroName+" · "+m.f.gpuSummary(), width)) + "\n")
			if m.f.filteredDNS {
				b.WriteString(fg(cText, i18n.T("DNS for ryoku.dev is being filtered on this network.")) + "\n")
			} else if !m.f.online {
				b.WriteString(fg(cText, i18n.T("The Ryoku repository is unreachable; installation needs a network connection.")) + "\n")
			}
		}
		b.WriteString(fg(cSub, i18n.T("Your existing system has been inspected.")) + "\n\n")
		b.WriteString(term.RenderPlaque(wizardTheme, term.Plaque{Label: i18n.T("Begin"), Kind: term.PlaqueGold, Focused: true}) + "\n")
		b.WriteString(fg(cSub, i18n.T("You can review every choice before installing.")))
	case 1:
		b.WriteString(bold(cText, i18n.T("Choose your desktop")) + "\n")
		b.WriteString(fg(cSub, i18n.T("Choose the foundations. Use left and right to change a selection.")) + "\n\n")
		b.WriteString(m.wizardRows(width))
	case 2:
		b.WriteString(bold(cText, i18n.T("Make it yours")) + "\n")
		b.WriteString(fg(cSub, i18n.T("Choose the apps and tools you want. Required tools stay on.")) + "\n\n")
		groups := m.wizardGroups()
		if len(groups) > 0 {
			at := clamp(m.wizardGroup, 0, len(groups)-1)
			b.WriteString(bold(cText, fmt.Sprintf("%s  ·  %d / %d", groups[at], at+1, len(groups))) + fg(cSub, "   "+i18n.T("Tab next category · [ previous")) + "\n")
			b.WriteString(fg(cLine, strings.Repeat(ruleCh(), width)) + "\n")
		}
		b.WriteString(m.wizardRows(width))
	case 3:
		b.WriteString(bold(cText, i18n.T("Shape the handover")) + "\n")
		b.WriteString(fg(cSub, i18n.T("Review how Ryoku would work with your existing system.")) + "\n\n")
		b.WriteString(m.wizardRows(width))
	case 4:
		b.WriteString(bold(cText, i18n.T("Review your choices")) + "\n")
		sections := []string{i18n.T("Desktop"), i18n.T("Apps"), i18n.T("System")}
		var tabs []string
		for i, label := range sections {
			if i == m.wizardReviewPage {
				tabs = append(tabs, bold(cBrand, label))
			} else {
				tabs = append(tabs, fg(cSub, label))
			}
		}
		b.WriteString(strings.Join(tabs, fg(cLine, "  /  ")) + fg(cSub, "    "+i18n.T("Tab changes section")) + "\n")
		b.WriteString(fg(cLine, strings.Repeat(ruleCh(), width)) + "\n")
		rows := m.wizardReviewRows()
		visible := m.wizardReviewVisible()
		start := clamp(m.wizardReviewScroll, 0, max(0, len(rows)-visible))
		end := min(len(rows), start+visible)
		for _, row := range rows[start:end] {
			b.WriteString(truncWords(row, width) + "\n")
		}
		for i := end - start; i < visible; i++ {
			b.WriteString("\n")
		}
		if len(rows) > visible {
			b.WriteString(fg(cSub, fmt.Sprintf("  %d–%d of %d  ·  ↑↓ scroll", start+1, end, len(rows))) + "\n")
		}
		b.WriteString("\n" + bold(cText, i18n.T("No changes have been made yet.")) + "\n")
		if m.confirm {
			question := i18n.T("Start installation?")
			if m.dry {
				question = i18n.T("Start the dry run?")
			}
			b.WriteString(bold(cText, question))
		} else {
			b.WriteString(fg(cSub, i18n.T("Choose Continue to confirm your install.")))
		}
	}
	return m.header(strings.TrimRight(b.String(), "\n"))
}

func choiceOptionFor(it planItem) string {
	if it.pick == nil {
		return ""
	}
	for _, opt := range it.options {
		if opt.key == *it.pick {
			return opt.label
		}
	}
	return *it.pick
}

func (m model) wizardRows(width int) string {
	rows := m.wizardIndices()
	if len(rows) == 0 {
		return fg(cSub, i18n.T("No choices in this section."))
	}
	current := 0
	for i, row := range rows {
		if row == m.sel {
			current = i
			break
		}
	}
	visible := clamp(m.h-18, 3, 12)
	start, end := stepWindow(len(rows), current, visible)
	var b strings.Builder
	for _, index := range rows[start:end] {
		it := m.items[index]
		focused := index == m.sel
		cursor := "  "
		if focused {
			cursor = bold(cText, "▸ ")
		}
		label := it.label
		if focused {
			label = bold(cText, label)
		} else {
			label = fg(cText, label)
		}
		value := ""
		if it.pick != nil {
			value = "‹  " + choiceOptionFor(it) + "  ›"
		} else if it.locked {
			value = i18n.T("Required")
		} else if *it.on {
			value = "●  " + i18n.T("Selected")
		} else {
			value = "○  " + i18n.T("Skipped")
		}
		gap := max(2, width-4-lipgloss.Width(label)-lipgloss.Width(value))
		b.WriteString(cursor + label + strings.Repeat(" ", gap) + fg(cSub, value) + "\n")
	}
	if len(rows) > visible {
		b.WriteString(fg(cSub, fmt.Sprintf("  %d–%d of %d", start+1, end, len(rows))) + "\n")
	} else {
		b.WriteString("\n")
	}
	it := m.items[rows[current]]
	detail := it.detail
	if it.pick != nil {
		detail = choiceDetail(it)
	}
	if detail == "" {
		detail = i18n.T("Choose what fits the way you work.")
	}
	lines := wrapWords(detail, width)
	for i, line := range lines {
		if i >= 2 {
			break
		}
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(fg(cSub, line))
	}
	return b.String()
}

func (m model) wizardReviewVisible() int { return clamp(m.h-15, 4, 14) }
func (m model) wizardReviewRows() []string {
	var rows []string
	switch m.wizardReviewPage {
	case 0:
		rows = append(rows, i18n.T("Desktop choices"), "")
		for _, it := range m.items {
			if it.pick != nil {
				rows = append(rows, fmt.Sprintf("%-18s %s", it.label, choiceOptionFor(it)))
			}
		}
	case 1:
		for _, group := range m.wizardGroups() {
			rows = append(rows, group)
			for _, it := range m.items {
				if it.group != group || it.on == nil {
					continue
				}
				state := i18n.T("Skipped")
				if *it.on {
					state = i18n.T("Selected")
				}
				if it.locked {
					state = i18n.T("Required")
				}
				rows = append(rows, fmt.Sprintf("  %-22s %s", it.label, state))
			}
			rows = append(rows, "")
		}
	case 2:
		rows = append(rows, i18n.T("Existing system"), "")
		if m.f != nil {
			rows = append(rows, i18n.T("Existing configuration will be backed up."))
			if m.f.btrfsRoot && (m.f.distro == nil || m.f.distro.id != "fedora") {
				rows = append(rows, i18n.T("Snapshot rollback is ready."))
			} else {
				rows = append(rows, i18n.T("Snapshot rollback is unavailable."))
			}
			if m.f.filteredDNS {
				rows = append(rows, i18n.T("DNS for ryoku.dev is being filtered on this network."))
			} else if !m.f.online {
				rows = append(rows, i18n.T("The Ryoku repository is unreachable; installation needs a network connection."))
			}
			rows = append(rows, editionNotice(m.f, m.editionCompositors)...)
			rows = append(rows, "")
		}

		for _, it := range m.items {
			if it.on != nil && it.group == "" {
				state := i18n.T("Off")
				if *it.on {
					state = i18n.T("On")
				}
				rows = append(rows, fmt.Sprintf("  %-30s %s", it.label, state))
			}
		}
	}
	return rows
}
