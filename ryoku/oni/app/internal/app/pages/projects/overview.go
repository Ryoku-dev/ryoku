package projects

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	appstate "ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/paths"
	"ryoku/oni/app/internal/protocol"
)

type overviewState struct {
	list     look.Scroller
	detail   look.Scroller
	rows     map[string]*worktreeRowState
	fresh    kit.Plaque
	more     kit.IconPlaque
	toolMenu kit.Menu

	create  createWorktree
	move    moveWorktree
	remove  removeWorktree
	prune   pruneWorktrees
	cleanup cleanupWorktrees

	commits recentCommits
}

type worktreeRowState struct {
	row      listRow
	session  kit.Plaque
	changes  kit.Plaque
	terminal kit.IconPlaque
	folder   kit.IconPlaque
	more     kit.IconPlaque
	menu     kit.Menu

	showLog, trust, rerun kit.Plaque
	log                   kit.Disclosure
	logOpen               bool
	setup                 protocol.SetupResult
	ports                 protocol.PortsResult
	portsLoaded           bool
	portOpen              map[int]*kit.Plaque
	sessions              map[string]*listRow
}

func (o *overviewState) init() { o.rows = make(map[string]*worktreeRowState) }

func (o *overviewState) row(path string) *worktreeRowState {
	row := o.rows[path]
	if row == nil {
		row = &worktreeRowState{portOpen: make(map[int]*kit.Plaque), sessions: make(map[string]*listRow)}
		o.rows[path] = row
	}
	return row
}

func (o *overviewState) layout(gtx layout.Context, e *env.Env, page *pageState) layout.Dimensions {
	snapshot := e.Snapshot()
	worktrees := snapshot.Worktrees[page.project]
	selected, ok := page.selectedWorktree(e)
	if !ok {
		return o.layoutEmpty(gtx, e, page)
	}
	page.worktree = selected.Path
	list := func(gtx layout.Context) layout.Dimensions { return o.layoutList(gtx, e, page, worktrees, selected) }
	detail := func(gtx layout.Context) layout.Dimensions { return o.layoutDetail(gtx, e, page, selected) }
	return (splitPane{List: worktreeListWidth, Stacked: 200}).Layout(gtx, e.Theme, list, detail)
}

func (o *overviewState) layoutEmpty(gtx layout.Context, e *env.Env, page *pageState) layout.Dimensions {
	info, _ := page.projectInfo(e)
	body := i18n.T("Its worktrees appear here once the repository is read.")
	if !info.Git {
		body = i18n.T("This folder has no Git repository; agents can still work in it.")
	}
	return kit.Empty{Icon: look.Icon.Branch, Title: i18n.T("No worktrees"), Body: body}.Layout(gtx, e.Theme.Theme)
}

func (o *overviewState) layoutList(
	gtx layout.Context,
	e *env.Env,
	page *pageState,
	worktrees []protocol.WorktreeInfo,
	selected protocol.WorktreeInfo,
) layout.Dimensions {
	th := e.Theme
	snapshot := e.Snapshot()
	return layout.Inset{Top: th.Sp.S3, Left: th.Sp.S2, Right: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return o.layoutTools(gtx, e, page) }),
			layout.Rigid(layout.Spacer{Height: th.Sp.S2}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				o.list.Gap = gtx.Dp(look.SideRowGap)
				return o.list.Layout(gtx, th, len(worktrees), func(gtx layout.Context, index int) layout.Dimensions {
					worktree := worktrees[index]
					state := o.row(worktree.Path)
					if state.row.Clicked(gtx) {
						e.NavigateWork(page.project, TabOverview, worktree.Path)
					}
					return state.row.Layout(gtx, th, worktreeContent(snapshot, worktree), worktree.Path == selected.Path)
				})
			}),
		)
	})
}

func (o *overviewState) layoutTools(gtx layout.Context, e *env.Env, page *pageState) layout.Dimensions {
	th := e.Theme
	o.fresh.Kind, o.fresh.Small, o.fresh.Icon, o.fresh.Label = kit.PlaqueQuiet, true, look.Icon.Add, i18n.T("New worktree")
	if o.fresh.Clicked(gtx) {
		info, _ := page.projectInfo(e)
		o.openNew(e, page, info)
	}
	o.more.Kind, o.more.Small, o.more.Icon, o.more.Description = kit.PlaqueQuiet, true, look.Icon.More, i18n.T("Clean up, prune and repair")
	if o.more.Clicked(gtx) {
		o.openTools(gtx, e, page)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return o.fresh.Layout(gtx, th.Theme) }),
		layout.Flexed(1, layout.Spacer{}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return o.more.Layout(gtx, th.Theme) }),
	)
}

func (o *overviewState) openTools(gtx layout.Context, e *env.Env, page *pageState) {
	items := []kit.MenuItem{
		{Label: i18n.T("Clean up finished worktrees")},
		{Label: i18n.T("Prune records of missing folders")},
		{Label: i18n.T("Repair worktree links")},
	}
	tag := &o.toolMenu
	box := gtx.Dp(32)
	anchor := e.Overlays.AnchorOf(&o.more.Clickable, image.Pt(box, box))
	e.Overlays.Open(tag, anchor, look.Placement{Align: look.End}, func(gtx layout.Context) layout.Dimensions {
		dimensions := o.toolMenu.Layout(gtx, e.Theme.Theme, items)
		if item, ok := o.toolMenu.Clicked(gtx); ok {
			e.Overlays.Close(tag)
			switch item {
			case 0:
				o.cleanup.open(e, page)
			case 1:
				o.prune.open(e, page)
			case 2:
				o.repair(e, page)
			}
		}
		return dimensions
	})
}

func (o *overviewState) repair(e *env.Env, page *pageState) {
	var result protocol.WorktreesResult
	e.Call(protocol.MWorktreesRepair, protocol.ProjectRef{Project: page.project}, &result, func(err error) {
		if err != nil {
			page.fail(err)
			return
		}
		e.Store.SetWorktrees(result)
		e.Notify(i18n.T("Worktree links repaired."))
	})
}

// a worktree's row says how it stands; its branch and folder are in its detail
func worktreeContent(snapshot appstate.Snapshot, worktree protocol.WorktreeInfo) rowContent {
	content := rowContent{Title: worktree.Name}
	content.Detail, content.Tone = worktreeClaim(snapshot, worktree)
	if status := worktree.Status; status != nil {
		switch {
		case status.Added+status.Removed > 0:
			content.TrailDiff = [2]int{status.Added, status.Removed}
		case status.AheadBase+status.BehindBase > 0:
			content.Trail = aheadWords(status.AheadBase, status.BehindBase)
		}
	}
	return content
}

func worktreeBranch(worktree protocol.WorktreeInfo) string {
	if worktree.Detached {
		return i18n.Tf("detached at %s", shortHash(worktree.Head))
	}
	return worktree.Branch
}

func worktreeClaim(snapshot appstate.Snapshot, worktree protocol.WorktreeInfo) (string, palette.Tone) {
	status := worktree.Status
	switch {
	case worktree.Missing:
		return i18n.T("Missing"), palette.Failed
	case status != nil && status.Conflicted > 0:
		return i18n.Tf("%d conflicts", status.Conflicted), palette.Attention
	}
	working := false
	for _, id := range worktree.Sessions {
		switch snapshot.Sessions[id].State {
		case protocol.StateWaiting, protocol.StateFailed:
			return i18n.T("Needs you"), palette.Attention
		case protocol.StateWorking:
			working = true
		}
	}
	switch {
	case working:
		return i18n.T("Working"), palette.Becoming
	case status == nil:
		return "", palette.Idle
	case status.Staged+status.Modified+status.Untracked > 0:
		return i18n.Tf("%d changed", status.Staged+status.Modified+status.Untracked), palette.Idle
	default:
		return i18n.T("Clean"), palette.Idle
	}
}

func (o *overviewState) layoutDetail(gtx layout.Context, e *env.Env, page *pageState, worktree protocol.WorktreeInfo) layout.Dimensions {
	th := e.Theme
	row := o.row(worktree.Path)
	o.loadPorts(e, worktree, row)
	o.commits.load(e, page.project, worktree.Path)
	sections := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions { return o.layoutLead(gtx, e, page, worktree, row) },
	}
	if state := setupState(worktree, row); state != protocol.SetupDone && state != protocol.SetupNone && state != "" {
		sections = append(sections, func(gtx layout.Context) layout.Dimensions {
			return o.layoutSetup(gtx, e, page, worktree, row, state)
		})
	}
	sections = append(sections, func(gtx layout.Context) layout.Dimensions { return look.Facts(gtx, th, worktreeFacts(th, worktree)) })
	if len(worktree.Sessions) > 0 {
		sections = append(sections, func(gtx layout.Context) layout.Dimensions { return o.layoutSessions(gtx, e, worktree, row) })
	}
	if len(row.ports.Ports) > 0 {
		sections = append(sections, func(gtx layout.Context) layout.Dimensions { return o.layoutPorts(gtx, e, row) })
	}
	sections = append(sections, func(gtx layout.Context) layout.Dimensions {
		return look.Section(gtx, th, look.Head{Title: i18n.T("Commits")}, func(gtx layout.Context) layout.Dimensions {
			return o.commits.layout(gtx, th, worktree.Path)
		})
	})
	return o.detail.Layout(gtx, th, len(sections), func(gtx layout.Context, index int) layout.Dimensions {
		top, bottom := detailGap(th, index), unit.Dp(0)
		if index == len(sections)-1 {
			bottom = th.Sp.S5
		}
		return detailColumn(gtx, th, top, bottom, sections[index])
	})
}

// the worktree's name, how its files stand, and what to do in it
func (o *overviewState) layoutLead(
	gtx layout.Context,
	e *env.Env,
	page *pageState,
	worktree protocol.WorktreeInfo,
	row *worktreeRowState,
) layout.Dimensions {
	th := e.Theme
	o.handleActs(gtx, e, page, worktree, row)
	state := worktreeState(worktree)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(kit.Text(th.Theme, th.T.Section, th.R.Fg, worktree.Name)),
		layout.Rigid(layout.Spacer{Height: th.Sp.S1}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{layout.Rigid(kit.Text(th.Theme, th.T.Body, th.R.Fg2, state))}
			if status := worktree.Status; status != nil && status.Added+status.Removed > 0 {
				children = append(children,
					layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
					layout.Rigid(look.DiffCount(th, status.Added, status.Removed, false)),
				)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		}),
		layout.Rigid(layout.Spacer{Height: th.Sp.S4}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return o.layoutActs(gtx, e, worktree, row) }),
	)
}

func (o *overviewState) layoutActs(gtx layout.Context, e *env.Env, worktree protocol.WorktreeInfo, row *worktreeRowState) layout.Dimensions {
	th := e.Theme
	row.session.Kind, row.session.Icon, row.session.Label = kit.PlaqueGold, look.Icon.Agents, i18n.T("New session here")
	// a script waiting to be trusted holds the pane's one gold
	if setupState(worktree, row) == protocol.SetupUntrusted && row.setup.Hash != "" {
		row.session.Kind = kit.PlaqueTonal
	}
	row.changes.Kind, row.changes.Icon, row.changes.Label = kit.PlaqueQuiet, look.Icon.Diff, i18n.T("Open changes")
	icons := [...]struct {
		plaque *kit.IconPlaque
		tip    string
	}{
		{&row.terminal, i18n.T("Open a terminal here")},
		{&row.folder, i18n.T("Open the folder")},
		{&row.more, i18n.T("Lock, move, set up or remove")},
	}
	row.terminal.Icon, row.folder.Icon, row.more.Icon = look.Icon.Terminal, look.Icon.Folder, look.Icon.More
	widgets := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions { return row.session.Layout(gtx, th.Theme) },
		func(gtx layout.Context) layout.Dimensions { return row.changes.Layout(gtx, th.Theme) },
	}
	for _, icon := range icons {
		icon.plaque.Kind, icon.plaque.Description = kit.PlaqueQuiet, icon.tip
		widgets = append(widgets, func(gtx layout.Context) layout.Dimensions {
			return icon.plaque.Layout(gtx, th.Theme)
		})
	}
	return look.Flow{Gap: 8, LineGap: 8}.Layout(gtx, len(widgets), func(gtx layout.Context, index int) layout.Dimensions {
		return widgets[index](gtx)
	})
}

func (o *overviewState) handleActs(gtx layout.Context, e *env.Env, page *pageState, worktree protocol.WorktreeInfo, row *worktreeRowState) {
	if row.session.Clicked(gtx) {
		page.newSession(e, worktree.Path)
	}
	if row.changes.Clicked(gtx) {
		e.NavigateWork(page.project, TabChanges, worktree.Path)
	}
	if row.terminal.Clicked(gtx) {
		e.OpenTerminal(worktree.Path)
	}
	if row.folder.Clicked(gtx) {
		e.OpenFolder(worktree.Path)
	}
	if row.more.Clicked(gtx) {
		o.openWorktreeMenu(gtx, e, page, worktree, row)
	}
}

func (o *overviewState) openWorktreeMenu(gtx layout.Context, e *env.Env, page *pageState, worktree protocol.WorktreeInfo, row *worktreeRowState) {
	lock := i18n.T("Lock")
	if worktree.Locked {
		lock = i18n.T("Unlock")
	}
	items := []kit.MenuItem{
		{Icon: look.Icon.Lock, Label: lock},
		{Icon: look.Icon.Folder, Label: i18n.T("Move")},
		{Icon: look.Icon.Play, Label: i18n.T("Run setup")},
		{Divider: true},
		{Icon: look.Icon.Delete, Label: i18n.T("Remove"), Danger: true, Disabled: worktree.Main},
	}
	tag := &row.menu
	size := gtx.Dp(40)
	anchor := e.Overlays.AnchorOf(&row.more.Clickable, image.Pt(size, size))
	e.Overlays.Open(tag, anchor, look.Placement{}, func(gtx layout.Context) layout.Dimensions {
		dimensions := row.menu.Layout(gtx, e.Theme.Theme, items)
		item, ok := row.menu.Clicked(gtx)
		if !ok {
			return dimensions
		}
		e.Overlays.Close(tag)
		switch item {
		case 0:
			params := protocol.WorktreeLockParams{Path: worktree.Path, Lock: !worktree.Locked, Reason: i18n.T("Locked in Rashin")}
			e.Call(protocol.MWorktreesLock, params, new(protocol.WorktreeInfo), func(err error) {
				page.fail(err)
				e.LoadWorktrees(page.project, nil)
			})
		case 1:
			o.move.open(worktree)
		case 2:
			o.runSetup(e, page, worktree, row, true)
		case 4:
			o.remove.open(e, page, worktree)
		}
		return dimensions
	})
}

// the working tree in words, with what sets the worktree apart when something does
func worktreeState(worktree protocol.WorktreeInfo) string {
	parts := make([]string, 0, 4)
	if worktree.Missing {
		parts = append(parts, i18n.T("Its folder is missing"))
	} else if status := worktree.Status; status != nil {
		parts = append(parts, workingTreeWords(status))
	}
	if worktree.Locked {
		parts = append(parts, i18n.T("Locked"))
	}
	if worktree.Prunable {
		parts = append(parts, i18n.T("Can be pruned"))
	}
	return strings.Join(parts, " · ")
}

func worktreeFacts(th *look.Theme, worktree protocol.WorktreeInfo) []look.FactRow {
	rows := []look.FactRow{{Label: i18n.T("Branch"), Value: worktreeBranch(worktree), Mono: true}}
	if status := worktree.Status; status != nil {
		if status.Upstream != "" {
			rows = append(rows, look.FactRow{Label: i18n.T("Upstream"), Widget: refFact(th, status.Upstream, status.Ahead, status.Behind)})
		}
		if worktree.Base != "" {
			rows = append(rows, look.FactRow{Label: i18n.T("Base"), Widget: refFact(th, worktree.Base, status.AheadBase, status.BehindBase)})
		}
	}
	return append(rows, look.FactRow{Label: i18n.T("Folder"), Value: paths.Short(worktree.Path), Mono: true})
}

// the ref is literal and stays mono, how far apart they are is said in words beside it
func refFact(th *look.Theme, ref string, ahead, behind int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(kit.RawText(th.Theme, th.T.Mono, th.R.Fg, ref)),
			layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
			layout.Flexed(1, kit.RawText(th.Theme, th.T.Body, th.R.Fg2, aheadWords(ahead, behind))),
		)
	}
}

func aheadWords(ahead, behind int) string {
	switch {
	case ahead == 0 && behind == 0:
		return i18n.T("Up to date")
	case behind == 0:
		return i18n.Tf("%d ahead", ahead)
	case ahead == 0:
		return i18n.Tf("%d behind", behind)
	}
	return i18n.Tf("%d ahead, %d behind", ahead, behind)
}

func workingTreeWords(status *protocol.WorktreeStatus) string {
	parts := make([]string, 0, 5)
	add := func(count int, format string) {
		if count > 0 {
			parts = append(parts, i18n.Tf(format, count))
		}
	}
	add(status.Conflicted, "%d in conflict")
	add(status.Staged, "%d staged")
	add(status.Modified, "%d modified")
	add(status.Untracked, "%d untracked")
	if status.Operation != "" {
		parts = append(parts, i18n.Tf("%s in progress", status.Operation))
	}
	if len(parts) == 0 {
		return i18n.T("Clean")
	}
	return strings.Join(parts, ", ")
}

func (o *overviewState) layoutSessions(gtx layout.Context, e *env.Env, worktree protocol.WorktreeInfo, row *worktreeRowState) layout.Dimensions {
	return layoutSessionRows(gtx, e, worktree.Sessions, row.sessions)
}

// sessions as rows under a quiet head; a row opens its session
func layoutSessionRows(gtx layout.Context, e *env.Env, ids []string, rows map[string]*listRow) layout.Dimensions {
	th := e.Theme
	snapshot := e.Snapshot()
	return look.Section(gtx, th, look.Head{Title: i18n.T("Sessions")}, func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, len(ids))
		for _, id := range ids {
			info, ok := snapshot.Sessions[id]
			if !ok {
				continue
			}
			row := rows[id]
			if row == nil {
				row = new(listRow)
				rows[id] = row
			}
			if row.Clicked(gtx) {
				e.Navigate(protocol.TabAgent, id)
			}
			claim, tone := sessionClaim(info)
			detail := info.Activity
			if detail == "" {
				detail = info.Preview
			}
			if claim != "" && detail != "" {
				detail = claim + " · " + detail
			} else if claim != "" {
				detail = claim
			}
			content := rowContent{Title: info.Title, Detail: detail, Tone: tone}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: look.SideRowGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return row.Layout(gtx, th, content, false)
				})
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func sessionClaim(info protocol.SessionInfo) (string, palette.Tone) {
	switch info.State {
	case protocol.StateWorking:
		return i18n.T("Working"), palette.Becoming
	case protocol.StateWaiting:
		return i18n.T("Needs you"), palette.Attention
	case protocol.StateFailed:
		return i18n.T("Failed"), palette.Failed
	case protocol.StateStopped:
		return i18n.T("Stopped"), palette.Idle
	default:
		if info.Unread {
			return i18n.T("Done"), palette.Alive
		}
		return "", palette.Idle
	}
}

func (o *overviewState) loadPorts(e *env.Env, worktree protocol.WorktreeInfo, row *worktreeRowState) {
	if row.portsLoaded {
		return
	}
	row.portsLoaded = true
	e.Call(protocol.MWorktreesPorts, protocol.WorktreeRef{Path: worktree.Path}, &row.ports, func(error) {})
}

func (o *overviewState) layoutPorts(gtx layout.Context, e *env.Env, row *worktreeRowState) layout.Dimensions {
	th := e.Theme
	ports := row.ports.Ports
	return look.Section(gtx, th, look.Head{Title: i18n.T("Listening")}, func(gtx layout.Context) layout.Dimensions {
		return look.Flow{Gap: 8, LineGap: 8}.Layout(gtx, len(ports), func(gtx layout.Context, index int) layout.Dimensions {
			port := ports[index]
			plaque := row.portOpen[port.Port]
			if plaque == nil {
				plaque = new(kit.Plaque)
				row.portOpen[port.Port] = plaque
			}
			plaque.Kind, plaque.Small, plaque.Icon = kit.PlaqueTonal, true, look.Icon.OpenInNew
			plaque.Label = fmt.Sprintf("%d  %s", port.Port, port.Command)
			if plaque.Clicked(gtx) {
				e.Open(port.URL)
			}
			return plaque.Layout(gtx, th.Theme)
		})
	})
}

func setupState(worktree protocol.WorktreeInfo, row *worktreeRowState) string {
	if row.setup.State != "" {
		return row.setup.State
	}
	return worktree.Setup
}

func (o *overviewState) runSetup(e *env.Env, page *pageState, worktree protocol.WorktreeInfo, row *worktreeRowState, rerun bool) {
	if rerun {
		row.setup.State = protocol.SetupRunning
	}
	params := protocol.WorktreeSetupParams{Path: worktree.Path, Rerun: rerun}
	e.Call(protocol.MWorktreesSetup, params, &row.setup, func(err error) {
		page.fail(err)
		row.logOpen = row.setup.State == protocol.SetupFailed || row.setup.State == protocol.SetupUntrusted
		e.LoadWorktrees(page.project, nil)
	})
}

func (o *overviewState) layoutSetup(
	gtx layout.Context,
	e *env.Env,
	page *pageState,
	worktree protocol.WorktreeInfo,
	row *worktreeRowState,
	state string,
) layout.Dimensions {
	th := e.Theme
	if row.showLog.Clicked(gtx) {
		row.logOpen = !row.logOpen
		if row.setup.State == "" {
			o.runSetup(e, page, worktree, row, false)
		}
	}
	if row.rerun.Clicked(gtx) {
		o.runSetup(e, page, worktree, row, true)
	}
	if row.trust.Clicked(gtx) {
		params := protocol.TrustParams{Path: worktree.Path, Hash: row.setup.Hash}
		e.Call(protocol.MWorktreesTrust, params, &row.setup, func(err error) {
			page.fail(err)
			e.LoadWorktrees(page.project, nil)
		})
	}
	tone, word, actions := palette.Becoming, i18n.T("Setting up"), []*kit.Plaque(nil)
	row.showLog.Kind, row.showLog.Small, row.showLog.Label = kit.PlaqueTonal, true, i18n.T("Show log")
	if row.logOpen {
		row.showLog.Label = i18n.T("Hide log")
	}
	row.rerun.Kind, row.rerun.Small, row.rerun.Label = kit.PlaqueTonal, true, i18n.T("Run again")
	row.trust.Kind, row.trust.Small, row.trust.Label = kit.PlaqueGold, true, i18n.T("Trust and run")
	switch state {
	case protocol.SetupFailed:
		tone, word, actions = palette.Failed, i18n.T("Setup failed"), []*kit.Plaque{&row.rerun, &row.showLog}
	case protocol.SetupUntrusted:
		tone, word = palette.Attention, i18n.T("Setup waits for you")
		row.showLog.Label = i18n.T("Review the script")
		actions = []*kit.Plaque{&row.showLog}
		if row.setup.Hash != "" {
			actions = []*kit.Plaque{&row.trust, &row.showLog}
		}
	}
	return kit.SlabContent(gtx, th.Theme, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if state == protocol.SetupRunning {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return look.Working{Active: true, Size: 16}.Layout(gtx, th.Theme)
						}),
						layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
						layout.Rigid(kit.Text(th.Theme, th.T.Label, th.R.Fg2, word)),
					)
				}
				return kit.Claim(th.Theme, tone, word)(gtx)
			}),
		}
		if len(actions) > 0 {
			children = append(children,
				layout.Rigid(layout.Spacer{Height: th.Sp.S3}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return look.Flow{Gap: 8, LineGap: 8}.Layout(gtx, len(actions), func(gtx layout.Context, index int) layout.Dimensions {
						return actions[index].Layout(gtx, th.Theme)
					})
				}),
			)
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			row.log.Open = row.logOpen
			return row.log.Layout(gtx, th.Theme, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: th.Sp.S3}.Layout(gtx, look.Paragraph(th, th.T.Mono, th.R.Fg2, setupLog(row.setup)))
			})
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func setupLog(result protocol.SetupResult) string {
	parts := make([]string, 0, 3)
	for _, part := range []string{result.Command, result.Script, result.Log} {
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return i18n.T("Nothing was written yet.")
	}
	return strings.Join(parts, "\n\n")
}
