package demo

import (
	"slices"
	"strings"
	"time"

	"ryoku-i18n"

	"ryoku/oni/app/internal/protocol"
)

// answers an approval: runs what it would run, records the answer, and lets the task go on with what its agent would read
func (s *server) decideApproval(p protocol.ApprovalDecideParams) (protocol.Approval, error) {
	t := &s.data.teams
	index := t.approvalIndex(p.ID)
	if index < 0 {
		return protocol.Approval{}, notFound("approval")
	}
	approval := t.approvals[index]
	if approval.Status != protocol.ApprovalPending {
		return protocol.Approval{}, badRequest(i18n.T("This was already answered."))
	}
	request, choice := approval.Kind == protocol.ApprovalRequest, len(approval.Options) > 0
	switch {
	case p.Decision == protocol.DecideDeny:
	case p.Decision == protocol.DecideChoose && choice:
		if !slices.Contains(approval.Options, p.Choice) {
			return protocol.Approval{}, badRequest(i18n.T("Pick one of the options."))
		}
		t.approvals[index].Choice = p.Choice
	case p.Decision == protocol.DecideOnce && !choice:
	case p.Decision == protocol.DecideAlways && !request && !choice && approval.Always != "":
	default:
		return protocol.Approval{}, badRequest(i18n.T("That is not an answer to this."))
	}
	// a proposed team is made before the answer is kept, so a team the daemon refuses leaves the card open
	made := approval.Kind == protocol.ApprovalTeam && p.Decision == protocol.DecideOnce
	var team protocol.Team
	if made {
		var err error
		if team, err = s.makeProposedTeam(index); err != nil {
			return protocol.Approval{}, err
		}
	}
	t.approvals[index].Note = strings.TrimSpace(p.Note)
	text := s.approvalEffect(index, p.Decision)
	s.settleApproval(index, p.Decision, t.approvals[index].Note)
	if approval.Task != "" {
		s.releaseTeamTask(approval.Task, text)
	}
	decided := t.approvals[index]
	if made {
		s.askForKeys(team, approval.Proposal.Keys)
	}
	return decided, nil
}

// records an answer without running anything, as when a task stops or its team goes
func (s *server) settleApproval(index int, decision, note string) {
	t := &s.data.teams
	now := time.Now()
	approval := &t.approvals[index]
	approval.Decision, approval.Note, approval.Decided = decision, note, &now
	approval.Status = protocol.ApprovalApproved
	action, detail := "approval.approve", i18n.T("Approved once.")
	switch decision {
	case protocol.DecideDeny:
		approval.Status, action, detail = protocol.ApprovalDenied, "approval.deny", note
	case protocol.DecideAlways:
		detail = approval.Always
	case protocol.DecideChoose:
		action, detail = "approval.choose", note
	}
	s.record(protocol.Activity{Action: action, Target: approval.Title, OK: true, Team: approval.Team, Task: approval.Task, Detail: detail, Choice: approval.Choice})
	s.tellTeams(protocol.EvtApproval, *approval)
}

// does what an approved action does in the demo and returns what the agent would read; a denial does nothing
func (s *server) approvalEffect(index int, decision string) string {
	t := &s.data.teams
	approval := &t.approvals[index]
	action := t.actions[approval.ID]
	approved := decision != protocol.DecideDeny
	note := ""
	if approval.Note != "" {
		note = " " + i18n.Tf("Their note: %s", approval.Note)
	}
	no := i18n.Tf("The user said no: %s.", approval.Title) + note
	member := s.memberName(approval.Team, approval.Member)
	if decision == protocol.DecideChoose {
		chose := i18n.Tf("The user chose: %s", approval.Choice)
		if approval.Note != "" {
			chose += "\n" + i18n.Tf("Their note: %s", approval.Note)
		}
		return chose
	}
	switch approval.Kind {
	case protocol.ApprovalAction:
		switch {
		case !approved:
			return no
		case action.recipient != "":
			// a mail goes out through the mail program bound in Kura, which this computer has
			approval.Result = i18n.Tf("Sent to %s.", action.recipient)
			s.record(protocol.Activity{Actor: member, Initiator: protocol.InitiatorAgent, Action: "mail.send", Target: approval.Title, OK: true, Team: approval.Team, Task: approval.Task, Detail: approval.Result})
			return i18n.Tf("The user approved: %s. It was sent.", approval.Title) + note
		case action.key != "":
			approval.Result = i18n.Tf("%s answered 200.", action.host)
			s.record(protocol.Activity{Actor: member, Initiator: protocol.InitiatorAgent, Action: "key.use", Target: action.key, OK: true, Team: approval.Team, Task: approval.Task, Detail: i18n.Tf("Kura sent %s to %s.", action.key, action.host)})
			return i18n.Tf("The user approved: %s. Kura attached %s, the request went out and %s answered 200.", approval.Title, action.key, action.host) + note
		}
	case protocol.ApprovalRequest:
		request := action.request
		if !approved {
			return i18n.Tf("The user did not add %s.", request.Name) + note
		}
		if !slices.Contains(t.keys, request.Name) {
			t.keys = append(slices.Clone(t.keys), request.Name)
		}
		approval.Result = i18n.Tf("Added %s in Kura.", request.Name)
		return i18n.Tf("The user added %s in Kura. Use it with http_request.", request.Name) + note
	case protocol.ApprovalBudget:
		team := t.teamIndex(approval.Team)
		if !approved || team < 0 {
			return ""
		}
		raised := budgetRaise(t.teams[team].Budget.MonthTokens)
		t.teams[team].Budget.MonthTokens = raised
		approval.Result = i18n.Tf("Raised the limit to %d tokens a month.", raised)
		s.resumeTeam(team)
		return ""
	}
	if !approved {
		return no
	}
	return i18n.Tf("The user approved: %s.", approval.Title) + note
}

// raised by half, rounded up to a hundred thousand tokens
func budgetRaise(limit int64) int64 {
	raised := limit + (limit+1)/2
	return (raised + 99_999) / 100_000 * 100_000
}

// a held task goes on once nothing else of it waits on the user
func (s *server) releaseTeamTask(id, text string) {
	t := &s.data.teams
	index := t.taskIndex(id)
	if index < 0 || text == "" {
		return
	}
	task := t.tasks[index]
	if task.Status != protocol.TaskNeedsYou && task.Waiting != protocol.WaitingOnYou {
		return
	}
	for _, approval := range t.approvals {
		if approval.Task == id && approval.Status == protocol.ApprovalPending {
			return
		}
	}
	task.Status, task.Waiting, task.Updated = protocol.TaskWorking, "", time.Now()
	t.tasks[index] = task
	s.appendTeamEvents(task.Session,
		later(protocol.EvUser, protocol.UserData{Text: text, Goal: true}),
		later(protocol.EvTurnStart, protocol.TurnStartData{Turn: s.nextTurn(task.Session)}),
	)
	s.settleTeamSession(task)
	s.emitTask(task)
}
