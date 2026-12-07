package conn

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/client"
	onidemo "ryoku/oni/app/internal/oni/demo"
	"ryoku/oni/app/internal/protocol"
	"ryoku/oni/wire"
)

// liveChats runs Oni's demo daemon, which serves chat.* over the real
// wire on real sockets, and a store with a chat link following it.
func liveChats(t *testing.T) (*state.Store, *Chats, *Client) {
	t.Helper()
	dir, err := os.MkdirTemp("", "oni")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Setenv("XDG_RUNTIME_DIR", dir)
	daemon, err := onidemo.Start(onidemo.Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(daemon.Close)
	store := state.New(nil)
	chats := NewChats(store, ChatsOptions{})
	chats.Start()
	t.Cleanup(chats.Close)
	// the preview daemon is not running: every session call must find onid
	c := NewOptions(store, client.Options{Socket: filepath.Join(dir, "none.sock")})
	t.Cleanup(c.Close)
	c.SetChats(chats)
	chats.Follow(true, 1, nil, "omp")
	eventually(t, "onid's chats were read", chats.Live)
	return store, chats, c
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timed out waiting until %s", what)
}

func call(t *testing.T, c *Client, method string, params, result any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.Call(ctx, method, params, result); err != nil {
		t.Fatalf("%s: %v", method, err)
	}
}

func transcriptText(t *testing.T, store *state.Store, id string) string {
	t.Helper()
	model := store.Snapshot().Attached[id].Model
	if model == nil {
		return ""
	}
	var text strings.Builder
	for _, prompt := range model.Prompts() {
		text.WriteString(prompt)
	}
	return text.String()
}

// A turn runs on onid: the session methods reach it, its question is
// answered with session.permission, and the answer comes back on the feed.
func TestChatTurnAnswersItsQuestionOnOnid(t *testing.T) {
	store, chats, c := liveChats(t)
	var info protocol.SessionInfo
	call(t, c, protocol.MSessionNew, protocol.SessionNewParams{Kind: protocol.KindAsk, Harness: "omp", Mode: "ask"}, &info)
	if info.Harness != "omp" || !store.IsChat(info.ID) {
		t.Fatalf("session.new did not make a chat on onid: %+v", info)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.Attach(ctx, info.ID); err != nil {
		t.Fatal(err)
	}
	call(t, c, protocol.MSessionPrompt, protocol.PromptParams{ID: info.ID, Text: "What is using my disk?"}, new(protocol.PromptResult))
	var pending []protocol.PermissionData
	eventually(t, "the chat asked", func() bool {
		pending = store.Snapshot().Attached[info.ID].Model.Pending()
		return len(pending) == 1
	})
	if got := store.Snapshot().Sessions[info.ID].State; got != protocol.StateWaiting {
		t.Fatalf("a chat waiting on its question is %q", got)
	}
	if pending[0].Options[0].ID != "allow" || pending[0].Options[0].Kind != "allow_once" {
		t.Fatalf("the question's options: %+v", pending[0].Options)
	}
	call(t, c, protocol.MSessionPermission, protocol.PermissionParams{ID: info.ID, Request: pending[0].Request, Option: "allow"}, new(protocol.Empty))
	eventually(t, "the turn ended", func() bool {
		snap := store.Snapshot()
		return snap.Sessions[info.ID].State == protocol.StateIdle && !snap.Attached[info.ID].Model.Busy()
	})
	if len(store.Snapshot().Attached[info.ID].Model.Pending()) != 0 {
		t.Fatal("the answered question is still open")
	}
	if !strings.Contains(store.Snapshot().Sessions[info.ID].Preview, "delete your own files") {
		t.Fatalf("the answer did not arrive: %q", store.Snapshot().Sessions[info.ID].Preview)
	}
	if got := transcriptText(t, store, info.ID); got != "What is using my disk?" {
		t.Fatalf("the transcript's prompts: %q", got)
	}
	// a stopped link takes the chats off the pages
	chats.Follow(false, 1, nil, "")
	eventually(t, "the chats left", func() bool { return !store.ChatsLive() && !store.IsChat(info.ID) })
}

// An event that skips ahead of the transcript, or a gap the feed reports,
// makes the link read the chat again from its last event.
func TestChatGapAttachesFromLastSeq(t *testing.T) {
	store, chats, _ := liveChats(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var full wire.ChatAttachResult
	if err := chats.command(ctx, wire.OpChatAttach, wire.ChatAttachArgs{ID: onidemo.SeededChat}, &full); err != nil {
		t.Fatal(err)
	}
	last := full.Events[len(full.Events)-1].Seq
	if last < 5 {
		t.Fatalf("the seeded chat holds %d events", last)
	}
	partial := make([]protocol.SessionEvent, 3)
	for i := range partial {
		partial[i] = sessionEvent(full.Events[i])
	}
	for _, gap := range []struct {
		name  string
		event string
		data  any
	}{
		{"an event ahead of the transcript", wire.EventChatEvent, wire.ChatEvent{Session: onidemo.SeededChat, Seq: last + 9, Kind: wire.ChatEvNotice, Data: json.RawMessage(`{"text":"later"}`)}},
		{"a gap the feed reports", wire.EventChatGap, wire.ChatGap{Session: onidemo.SeededChat}},
	} {
		store.Open(onidemo.SeededChat)
		store.ApplyAttach(0, protocol.SessionAttachResult{Info: chats.sessionInfo(full.Info), Events: partial})
		if seq, _ := store.LastSeq(onidemo.SeededChat); seq != 3 {
			t.Fatalf("%s: the transcript starts at %d", gap.name, seq)
		}
		raw, _ := json.Marshal(gap.data)
		chats.feedEvent(gap.event, raw)
		eventually(t, gap.name+" was filled", func() bool {
			seq, _ := store.LastSeq(onidemo.SeededChat)
			return seq == last
		})
		store.Close(onidemo.SeededChat)
	}
}
