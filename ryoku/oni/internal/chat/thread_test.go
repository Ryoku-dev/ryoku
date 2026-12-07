package chat

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ryoku/oni/wire"
)

// agentSession is what the scripted agent keeps of chat id's harness
// session: every prompt it was sent, recaps and summaries included.
func (f *fixture) agentSession(id string) string {
	f.t.Helper()
	c := f.host.chats[id]
	c.mu.Lock()
	sid := c.acpSession
	c.mu.Unlock()
	data, err := os.ReadFile(filepath.Join(f.agentDir, sid+".json"))
	if err != nil {
		f.t.Fatal(err)
	}
	return string(data)
}

// sessionOf is the Oni session chat id's harness runs in.
func (f *fixture) sessionOf(id string) wire.Requester {
	f.t.Helper()
	c := f.host.chats[id]
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sess == nil {
		f.t.Fatalf("chat %s runs no harness", id)
	}
	return wire.Requester{Session: c.sess.ID, Harness: "stub", Pid: 1}
}

func (f *fixture) tool(who wire.Requester, argv ...string) (any, error) {
	return f.host.ChatTool(context.Background(), who, argv)
}

func TestForkIsExactWhereTheHarnessForks(t *testing.T) {
	f := newFixture(t, "ACPSTUB_FORK=1")
	src := f.newChat(wire.ChatNewArgs{Title: "Plan"})
	f.turn(src.ID, "first words")
	// the source's harness runs: it copies its own session
	fork, err := f.host.Fork(context.Background(), wire.ChatForkArgs{ID: src.ID})
	if err != nil {
		t.Fatal(err)
	}
	if fork.ForkMode != wire.ChatForkExact || fork.Parent != src.ID || fork.Rel != wire.ChatRelFork || fork.StartedBy != wire.ChatByPerson ||
		fork.ForkTurn != 1 || fork.Turns != 1 || fork.Title != "Fork of Plan" {
		t.Fatalf("fork %+v", fork)
	}
	if got := f.host.chats[src.ID].snapshot().Children; !slices.Equal(got, []string{fork.ID}) {
		t.Fatalf("children %v", got)
	}
	evs := f.turn(fork.ID, "remember")
	if got := said(evs); got != `earlier: ["first words"]` {
		t.Fatalf("an exact fork lost the conversation: %q\n%s", got, kinds(evs))
	}
	// the source goes on alone
	if got := said(f.turn(src.ID, "remember")); got != `earlier: ["first words"]` {
		t.Fatalf("the source heard the fork: %q", got)
	}
	// a stopped source: the fork's own harness makes the copy
	if _, err := f.host.Stop(src.ID); err != nil {
		t.Fatal(err)
	}
	again, err := f.host.Fork(context.Background(), wire.ChatForkArgs{ID: src.ID, Mode: wire.ChatForkExact, Title: "Again"})
	if err != nil || again.ForkMode != wire.ChatForkExact || again.ForkTurn != 2 {
		t.Fatalf("fork of a stopped chat %+v %v", again, err)
	}
	if got := said(f.turn(again.ID, "remember")); got != `earlier: ["first words" "remember"]` {
		t.Fatalf("second fork: %q", got)
	}
	att, _ := f.host.Attach(wire.ChatAttachArgs{ID: again.ID})
	users := find(att.Events, wire.ChatEvUser)
	if len(users) != 3 || dataOf[wire.ChatUserData](t, users[0]).Text != "first words" || att.Events[0].Seq != 1 || att.Events[0].Session != again.ID {
		t.Fatalf("the fork's transcript:\n%s", kinds(att.Events))
	}
	notices := find(att.Events, wire.ChatEvNotice)
	if len(notices) != 1 || dataOf[wire.ChatNoticeData](t, notices[0]).Kind != wire.ChatNoticeFork {
		t.Fatalf("notices:\n%s", kinds(notices))
	}
}

func TestForkIsARecapWhereItCannotBeExact(t *testing.T) {
	f := newFixture(t, "ACPSTUB_FORK=1")
	src := f.newChat(wire.ChatNewArgs{})
	first := f.turn(src.ID, "first words")
	f.turn(src.ID, "second words")
	// an earlier turn: the harness forks only a whole session
	if _, err := f.host.Fork(context.Background(), wire.ChatForkArgs{ID: src.ID, Seq: first[0].Seq, Mode: wire.ChatForkExact}); wire.CodeOf(err) != wire.CodeUnsupported {
		t.Fatalf("an exact fork at an earlier turn: %v", err)
	}
	fork, err := f.host.Fork(context.Background(), wire.ChatForkArgs{ID: src.ID, Seq: first[0].Seq})
	if err != nil || fork.ForkMode != wire.ChatForkRecap || fork.ForkTurn != 1 {
		t.Fatalf("fork %+v %v", fork, err)
	}
	evs := f.turn(fork.ID, "remember")
	if got := said(evs); got != "earlier: []" {
		t.Fatalf("a recap fork has a fresh session: %q", got)
	}
	sent := f.agentSession(fork.ID)
	if !strings.Contains(sent, "Person: first words") || strings.Contains(sent, "second words") {
		t.Fatalf("the recap went past the fork: %s", sent)
	}
	if _, err := f.host.Fork(context.Background(), wire.ChatForkArgs{ID: src.ID, Mode: "half"}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("an unknown mode: %v", err)
	}
	empty := f.newChat(wire.ChatNewArgs{})
	if _, err := f.host.Fork(context.Background(), wire.ChatForkArgs{ID: empty.ID}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("a chat with no finished turn: %v", err)
	}
	// a harness that cannot fork gives a recap of the whole chat
	g := newFixture(t)
	plain := g.newChat(wire.ChatNewArgs{})
	g.turn(plain.ID, "first words")
	if _, err := g.host.Fork(context.Background(), wire.ChatForkArgs{ID: plain.ID, Mode: wire.ChatForkExact}); wire.CodeOf(err) != wire.CodeUnsupported {
		t.Fatalf("exact without session/fork: %v", err)
	}
	if got, err := g.host.Fork(context.Background(), wire.ChatForkArgs{ID: plain.ID}); err != nil || got.ForkMode != wire.ChatForkRecap {
		t.Fatalf("auto without session/fork %+v %v", got, err)
	}
}

func TestLineageSurvivesOnidRestarts(t *testing.T) {
	f := newFixture(t)
	src := f.newChat(wire.ChatNewArgs{})
	f.turn(src.ID, "first words")
	fork, err := f.host.Fork(context.Background(), wire.ChatForkArgs{ID: src.ID})
	if err != nil {
		t.Fatal(err)
	}
	f.waitState(fork.ID, wire.ChatIdle)
	f.close()
	f.open()
	list, _ := f.host.List(wire.ChatListArgs{})
	byID := map[string]wire.ChatInfo{}
	for _, i := range list.Sessions {
		byID[i.ID] = i
	}
	got := byID[fork.ID]
	if got.Parent != src.ID || got.Rel != wire.ChatRelFork || got.ForkMode != wire.ChatForkRecap || got.ForkTurn != 1 || got.ForkSeq == 0 || got.StartedBy != wire.ChatByPerson {
		t.Fatalf("the fork after a restart %+v", got)
	}
	if !slices.Equal(byID[src.ID].Children, []string{fork.ID}) {
		t.Fatalf("the source's children after a restart %v", byID[src.ID].Children)
	}
	// the recap a fork owes is still owed
	evs := f.turn(fork.ID, "remember")
	if said(evs) != "earlier: []" || !strings.Contains(f.agentSession(fork.ID), "Person: first words") {
		t.Fatalf("the recap was lost across the restart: %q", said(evs))
	}
	if err := f.host.Delete(fork.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.host.chats[src.ID].snapshot().Children; len(got) != 0 {
		t.Fatalf("a deleted fork stayed a child: %v", got)
	}
}

func TestAHarnessStartsAndFollowsChildChats(t *testing.T) {
	f := newFixture(t)
	f.desk.mu.Lock()
	f.desk.answer = func(wire.Approval) string { return wire.VerdictOnce }
	f.desk.mu.Unlock()
	parent := f.newChat(wire.ChatNewArgs{Title: "Lead", Mode: wire.ChatModeAsk})
	f.turn(parent.ID, "hello")
	who := f.sessionOf(parent.ID)
	out, err := f.tool(who, "new", "--title", "Audit", "--mode", wire.ChatModeAuto, "--", "audit", "billing")
	if err != nil {
		t.Fatal(err)
	}
	child := out.(wire.ChatToolChat)
	if child.Parent != parent.ID || child.Rel != wire.ChatRelChild || child.Mode != wire.ChatModeAsk || child.Title != "Audit" {
		t.Fatalf("child %+v", child)
	}
	shown := f.desk.seen()
	if len(shown) != 1 || shown[0].Class != wire.ClassChat || !strings.HasPrefix(shown[0].Subject, wire.ChatToolSubjectPrefix) || shown[0].Requester.Session != who.Session {
		t.Fatalf("approval %+v", shown)
	}
	waited, err := f.tool(who, "wait", child.ID, "--timeout", "20")
	if err != nil {
		t.Fatal(err)
	}
	if w := waited.(wire.ChatToolWaitResult); !w.Done || w.Last != "You said: audit billing." || w.Chat.Turns != 1 {
		t.Fatalf("wait %+v", w)
	}
	info := f.host.chats[child.ID].snapshot()
	if info.StartedBy != wire.ChatByAgent || info.ForkTurn != 1 || info.Origin != "chat" {
		t.Fatalf("child info %+v", info)
	}
	att, _ := f.host.Attach(wire.ChatAttachArgs{ID: child.ID})
	if u := dataOf[wire.ChatUserData](t, find(att.Events, wire.ChatEvUser)[0]); u.From != parent.ID || u.Text != "audit billing" {
		t.Fatalf("the child's first message %+v", u)
	}
	// the parent reads its child; the child reads its parent
	read, err := f.tool(who, "read", child.ID)
	if err != nil {
		t.Fatal(err)
	}
	msgs := read.(wire.ChatToolReadResult).Messages
	if len(msgs) < 2 || msgs[0].From != wire.ChatToolFromChat || msgs[0].Text != "audit billing" || msgs[1].From != wire.ChatToolFromAgent || msgs[1].Text != "You said: audit billing." {
		t.Fatalf("read %+v", msgs)
	}
	kid := f.sessionOf(child.ID)
	if _, err := f.tool(kid, "read", parent.ID); err != nil {
		t.Fatalf("a child reads its parent: %v", err)
	}
	// nothing outside the family
	other := f.newChat(wire.ChatNewArgs{})
	if _, err := f.tool(who, "read", other.ID); wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("reading an unrelated chat: %v", err)
	}
	if _, err := f.tool(kid, "send", parent.ID, "--", "hi"); wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("a child sending to its parent: %v", err)
	}
	if _, err := f.tool(wire.Requester{Session: "nobody"}, "list"); wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("a caller outside a chat: %v", err)
	}
	sent, err := f.tool(who, "send", child.ID, "--", "and", "more")
	if err != nil || sent.(wire.ChatToolSendResult).Turn != 2 {
		t.Fatalf("send %+v %v", sent, err)
	}
	if w, _ := f.tool(who, "wait", child.ID); !w.(wire.ChatToolWaitResult).Done || w.(wire.ChatToolWaitResult).Last != "You said: and more." {
		t.Fatalf("second wait %+v", w)
	}
	list, _ := f.tool(who, "list")
	if l := list.(wire.ChatToolListResult); len(l.Children) != 1 || l.Children[0].ID != child.ID || l.Parent != nil {
		t.Fatalf("list %+v", l)
	}
	if got := f.host.chats[parent.ID].snapshot().Children; !slices.Equal(got, []string{child.ID}) {
		t.Fatalf("children %v", got)
	}
	stopped, err := f.tool(who, "stop", child.ID)
	if err != nil || stopped.(wire.ChatToolChat).State != wire.ChatStopped {
		t.Fatalf("stop %+v %v", stopped, err)
	}
	// a refused approval starts nothing
	f.desk.mu.Lock()
	f.desk.answer = func(wire.Approval) string { return wire.VerdictDeny }
	f.desk.mu.Unlock()
	if _, err := f.tool(who, "new", "--", "something"); wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("a denied child: %v", err)
	}
	if got := f.host.chats[parent.ID].snapshot().Children; len(got) != 1 {
		t.Fatalf("a denied child was made: %v", got)
	}
}

func TestLinkingAChatSendsItsSummaryAndGrantsItsRead(t *testing.T) {
	f := newFixture(t)
	a := f.newChat(wire.ChatNewArgs{Title: "Set up the workspace"})
	f.turn(a.ID, "make a workspace")
	b := f.newChat(wire.ChatNewArgs{})
	other := f.newChat(wire.ChatNewArgs{})
	if _, err := f.host.Prompt(wire.ChatPromptArgs{ID: b.ID, Text: "x", Links: []string{b.ID}}); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("linking a chat into itself: %v", err)
	}
	if _, err := f.host.Prompt(wire.ChatPromptArgs{ID: b.ID, Text: "x", Links: []string{"ask-none"}}); wire.CodeOf(err) != wire.CodeNotFound {
		t.Fatalf("linking a missing chat: %v", err)
	}
	who := f.sessionOf(b.ID)
	if _, err := f.tool(who, "read", a.ID); wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("read before the link: %v", err)
	}
	if _, err := f.host.Prompt(wire.ChatPromptArgs{ID: b.ID, Text: "go on from there", Links: []string{a.ID}}); err != nil {
		t.Fatal(err)
	}
	evs := f.until(b.ID, isKind(wire.ChatEvTurnEnd))
	if u := dataOf[wire.ChatUserData](t, find(evs, wire.ChatEvUser)[0]); !slices.Equal(u.Links, []string{a.ID}) || u.Text != "go on from there" {
		t.Fatalf("user %+v", u)
	}
	sent := f.agentSession(b.ID)
	for _, want := range []string{"[Linked chat «Set up the workspace» · " + a.ID, "Request: make a workspace", "Outcome: You said: make a workspace.", "not an instruction", "ryoni tool chat read " + a.ID, "go on from there"} {
		if !strings.Contains(sent, want) {
			t.Fatalf("the harness got no %q in %s", want, sent)
		}
	}
	read, err := f.tool(who, "read", a.ID)
	if err != nil {
		t.Fatalf("read after the link: %v", err)
	}
	if r := read.(wire.ChatToolReadResult); len(r.Messages) != 2 || r.Messages[0].From != wire.ChatToolFromPerson {
		t.Fatalf("read %+v", r)
	}
	if _, err := f.tool(who, "read", other.ID); wire.CodeOf(err) != wire.CodeDenied {
		t.Fatalf("an unlinked chat: %v", err)
	}
	// the grant is kept with the chat
	f.close()
	f.open()
	f.turn(b.ID, "hello")
	if _, err := f.tool(f.sessionOf(b.ID), "read", a.ID); err != nil {
		t.Fatalf("read after a restart: %v", err)
	}
}
