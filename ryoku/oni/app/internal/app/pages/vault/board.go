package vault

import (
	"image"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/kit"
	"github.com/ryoku-dev/ryoku/docs/lithic/library/go/palette"
	"ryoku-i18n"

	"ryoku/oni/app/internal/app/env"
	"ryoku/oni/app/internal/app/look"
	"ryoku/oni/app/internal/app/pages/teamsui"
	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/protocol"
)

// the board's column, as wide as a page reads
const boardWidth unit.Dp = 960

// the row of the mail account among the credentials
const mailRow = "mail"

// the vault with nothing selected: what a team asks for, then the credentials and the mail account
type board struct {
	header   look.PaneHeader
	list     look.SideList
	rowMenu  kit.Menu
	requests map[string]*request
	// the requests answered here, gone before the daemon says so
	answered map[string]bool
	testing  bool
}

// a team asks for a credential: its value is pasted here once
type request struct {
	value     kit.TextField
	add, deny kit.Plaque
}

func (b *board) layout(gtx layout.Context, e *env.Env, p *Page) layout.Dimensions {
	th := e.Theme
	snapshot := e.Snapshot()
	vault := snapshot.Vault
	open := vault.State == protocol.VaultOpen
	waiting := b.waiting(snapshot)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			content := look.PaneHeaderContent{
				Title:   i18n.T("Vault"),
				State:   stateSentence(gtx.Now, vault),
				Actions: []look.HeaderAction{{Icon: look.Icon.Add, Label: i18n.T("Add credential"), Description: i18n.T("Add credential"), Disabled: !open}},
			}
			dimensions := b.header.Layout(gtx, th, e.Overlays, content)
			if _, ok := b.header.ActionClicked(); ok {
				p.openAdd(e, protocol.CredentialHeader, nil)
			}
			return dimensions
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return look.Centred(gtx, e.Class, boardWidth, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = gtx.Constraints.Max
				children := make([]layout.FlexChild, 0, len(waiting)+1)
				for index, approval := range waiting {
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: th.Sp.S3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return b.layoutRequest(gtx, e, approval, index == 0)
						})
					}))
				}
				children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: th.Sp.S2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min = gtx.Constraints.Max
						return b.layoutList(gtx, e, p, snapshot)
					})
				}))
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
		}),
	)
}

// the credential requests among what needs the user, oldest first
func (b *board) waiting(snapshot state.Snapshot) []protocol.Approval {
	var requests []protocol.Approval
	for _, need := range teamsui.Needs(snapshot) {
		if need.Approval != nil && need.Approval.Kind == protocol.ApprovalRequest && !b.answered[need.Approval.ID] {
			requests = append(requests, *need.Approval)
		}
	}
	return requests
}

// a short card: who asks for what and why, the field the value goes in and the two answers; the first holds the page's gold
func (b *board) layoutRequest(gtx layout.Context, e *env.Env, approval protocol.Approval, gold bool) layout.Dimensions {
	th := e.Theme
	if b.requests == nil {
		b.requests = make(map[string]*request)
	}
	card := b.requests[approval.ID]
	if card == nil {
		card = new(request)
		card.value.Secret, card.value.Mono = true, true
		b.requests[approval.ID] = card
	}
	open := e.Snapshot().Vault.State == protocol.VaultOpen
	value := strings.TrimSpace(card.value.Text())
	card.value.Placeholder = i18n.T("Paste the value")
	card.add.Kind, card.add.Small, card.add.Label = kit.PlaqueTonal, true, i18n.T("Add to the vault")
	if gold {
		card.add.Kind = kit.PlaqueGold
	}
	card.deny.Kind, card.deny.Small, card.deny.Label = kit.PlaqueQuiet, true, i18n.T("Deny")
	if card.add.Clicked(gtx) && open && value != "" {
		// the value goes to the vault once and never stays in the field
		card.value.SetText("")
		b.decide(e, approval.ID, protocol.ApprovalDecideParams{ID: approval.ID, Decision: protocol.DecideProvide, Value: value}, i18n.T("Added to the vault"))
	}
	if card.deny.Clicked(gtx) {
		card.value.SetText("")
		b.decide(e, approval.ID, protocol.ApprovalDecideParams{ID: approval.ID, Decision: protocol.DecideDeny}, i18n.T("Request denied"))
	}
	return teamsui.NotchedSlab(gtx, th, palette.Attention, th.Sp.S4, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return kit.Label{Style: th.T.Row, Color: th.R.Fg, MaxLines: 1}.Layout(gtx, th.Theme, approval.Title)
					}),
					layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
					layout.Rigid(kit.Text(th.Theme, th.T.Caption, th.R.Fg3, look.Ago(gtx.Now, approval.Created))),
				)
			}),
		}
		if approval.Detail != "" {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.Label{Style: th.T.Detail, Color: th.R.Fg2, MaxLines: 2}.Layout(gtx, th.Theme, approval.Detail)
			}))
		}
		children = append(children,
			layout.Rigid(layout.Spacer{Height: th.Sp.S3}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(360))
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						if !open {
							gtx = gtx.Disabled()
						}
						return card.value.Layout(gtx, th.Theme)
					}),
					layout.Rigid(layout.Spacer{Width: th.Sp.S3}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !open || value == "" {
							gtx = gtx.Disabled()
						}
						return card.add.Layout(gtx, th.Theme)
					}),
					layout.Rigid(layout.Spacer{Width: th.Sp.S2}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return card.deny.Layout(gtx, th.Theme) }),
				)
			}),
		)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

// the card goes at once and comes back with the reason if the daemon refused
func (b *board) decide(e *env.Env, id string, params protocol.ApprovalDecideParams, notice string) {
	if b.answered == nil {
		b.answered = make(map[string]bool)
	}
	b.answered[id] = true
	e.Call(protocol.MTeamsApprovalDecide, params, new(protocol.Approval), func(err error) {
		if err != nil {
			delete(b.answered, id)
			e.Notify(err.Error())
			return
		}
		e.Notify(notice)
	})
}

// the credentials by name with where each may go and who uses it, then the mail account
func (b *board) layoutList(gtx layout.Context, e *env.Env, p *Page, snapshot state.Snapshot) layout.Dimensions {
	th := e.Theme
	vault := snapshot.Vault
	var groups []look.SideGroup
	b.list.Empty = teamsui.VaultState(vault)
	if vault.State == protocol.VaultOpen {
		credentials := sortedCredentials(vault)
		rows := make([]look.SideRow, 0, len(credentials))
		for _, credential := range credentials {
			rows = append(rows, look.SideRow{
				ID: credential.ID, Title: credential.Name, Facts: whereItGoes(credential), Menu: true,
				Trail: kit.Text(th.Theme, th.T.Caption, th.R.Fg3, usedBy(snapshot.Teams, credential.Teams)),
			})
		}
		if len(rows) == 0 {
			rows = append(rows, look.SideRow{ID: "add", Title: i18n.T("Add a credential your teams need"), Icon: look.Icon.Add})
		}
		groups = append(groups,
			look.SideGroup{Title: i18n.T("Credentials"), Count: len(credentials), Rows: rows},
			look.SideGroup{Title: i18n.T("Mail account"), Rows: []look.SideRow{mailAccountRow(vault)}},
		)
	}
	dimensions := b.list.Layout(gtx, th, e.Overlays, groups, "")
	for _, event := range b.list.Events() {
		switch {
		case event.Kind == look.SideOpen && event.ID == mailRow:
			p.account.open(vault)
		case event.Kind == look.SideOpen && event.ID == "add":
			p.openAdd(e, protocol.CredentialHeader, nil)
		case event.Kind == look.SideOpen:
			p.openCredential(e, event.ID)
		case event.Kind == look.SideMenu:
			b.openRowMenu(e, p, event.ID, event.Anchor)
		}
	}
	return dimensions.Dimensions
}

// the mail account's row: its address and server, or the way to set it up
func mailAccountRow(vault protocol.VaultInfo) look.SideRow {
	account := vault.Mail
	if account == nil {
		return look.SideRow{ID: mailRow, Title: i18n.T("Set up the mail account"), Icon: look.Icon.Add}
	}
	facts := account.Host + ":" + strconv.Itoa(account.Port)
	if credential, ok := mailCredential(vault, account.Credential); ok {
		facts = look.Clauses(facts, credential.Name)
	}
	return look.SideRow{ID: mailRow, Title: account.Address, Facts: facts, Menu: true}
}

func (b *board) openRowMenu(e *env.Env, p *Page, id string, anchor image.Rectangle) {
	vault := e.Snapshot().Vault
	var items []kit.MenuItem
	var act []func()
	if id == mailRow {
		items = []kit.MenuItem{{Icon: look.Icon.Rename, Label: i18n.T("Change")}, {Icon: look.Icon.Check, Label: i18n.T("Test the login")}}
		act = []func(){func() { p.account.open(vault) }, func() { b.check(e) }}
	} else {
		credential, ok := credentialByID(vault, id)
		if !ok {
			return
		}
		items = []kit.MenuItem{
			{Icon: look.Icon.Key, Label: i18n.T("Replace value")},
			{Divider: true},
			{Icon: look.Icon.Delete, Label: i18n.T("Remove"), Danger: true},
		}
		act = []func(){func() { p.replace.open(credential) }, nil, func() { p.remove.open(credential) }}
	}
	tag := &b.rowMenu
	e.Overlays.Open(tag, anchor, look.Placement{}, func(gtx layout.Context) layout.Dimensions {
		dimensions := b.rowMenu.Layout(gtx, e.Theme.Theme, items)
		if item, ok := b.rowMenu.Clicked(gtx); ok {
			e.Overlays.Close(tag)
			if item < len(act) && act[item] != nil {
				act[item]()
			}
		}
		return dimensions
	})
}

// connects and logs in without sending anything, and says how it went
func (b *board) check(e *env.Env) {
	if b.testing {
		return
	}
	b.testing = true
	var result protocol.MailTestResult
	e.Call(protocol.MVaultMailTest, nil, &result, func(err error) {
		b.testing = false
		switch {
		case err != nil:
			e.Notify(err.Error())
		case result.OK:
			e.Notify(i18n.T("The mail login works."))
		default:
			e.Notify(i18n.Tf("The mail login failed: %s", result.Text))
		}
	})
}

// how many credentials there are and how many teams used this week, in one sentence
func stateSentence(now time.Time, vault protocol.VaultInfo) string {
	if vault.State != protocol.VaultOpen {
		return teamsui.VaultState(vault)
	}
	used := 0
	for _, credential := range vault.Credentials {
		if credential.LastUsed != nil && now.Sub(*credential.LastUsed) < 7*24*time.Hour {
			used++
		}
	}
	switch {
	case len(vault.Credentials) == 0:
		return i18n.T("No credential yet.")
	case used == 0:
		return i18n.T("None was used this week.")
	case used == 1:
		return i18n.T("One was used this week.")
	}
	return i18n.Tf("%s were used this week.", look.CountStart(used))
}

// the hosts a header credential may go to, or what a mail password is for
func whereItGoes(credential protocol.Credential) string {
	if credential.Use == protocol.CredentialMail {
		return i18n.T("Mail account password")
	}
	return strings.Join(credential.Hosts, " ")
}

// who may use a credential: the one team by name, else how many
func usedBy(teams []protocol.Team, ids []string) string {
	if len(ids) == 1 {
		return teamsui.TeamName(teams, ids[0])
	}
	return teamCount(len(ids))
}

func teamCount(count int) string {
	switch count {
	case 0:
		return i18n.T("No team")
	case 1:
		return i18n.T("1 team")
	}
	return i18n.Tf("%d teams", count)
}
