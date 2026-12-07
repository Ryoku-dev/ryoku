package conn

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"ryoku/oni/app/internal/app/state"
	"ryoku/oni/app/internal/client"
	"ryoku/oni/app/internal/protocol"
	"ryoku/oni/wire"
)

// TestOnidChatLive drives one Ask turn on a real onid through the transport,
// answering the harness's questions as the person would. It runs only when
// RYONI_CHAT_HARNESS names a registered harness, from a test binary installed
// as ryoni-app beside the onid that serves XDG_RUNTIME_DIR, since onid takes
// a question's answer only from the app. RYONI_CHAT_MODEL picks the model and
// RYONI_CHAT_LOG, when set, receives the transcript as JSON lines.
func TestOnidChatLive(t *testing.T) {
	harness := os.Getenv("RYONI_CHAT_HARNESS")
	if harness == "" {
		t.Skip("set RYONI_CHAT_HARNESS to chat with a real onid")
	}
	store := state.New(nil)
	chats := NewChats(store, ChatsOptions{})
	chats.Start()
	defer chats.Close()
	c := NewOptions(store, client.Options{Socket: os.DevNull})
	defer c.Close()
	c.SetChats(chats)
	chats.Follow(true, 1, nil, harness)
	for deadline := time.Now().Add(30 * time.Second); !chats.Live(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("onid's chats were never read")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	var info protocol.SessionInfo
	if err := c.Call(ctx, protocol.MSessionNew, protocol.SessionNewParams{
		Kind: protocol.KindAsk, Harness: harness, Model: os.Getenv("RYONI_CHAT_MODEL"), Mode: protocol.ApprovalsAsk, Title: "Live",
	}, &info); err != nil {
		t.Fatal(err)
	}
	if err := c.Attach(ctx, info.ID); err != nil {
		t.Fatal(err)
	}
	prompt := "Run the shell command `echo ryoni-ok` with your bash tool and tell me exactly what it printed."
	if err := c.Call(ctx, protocol.MSessionPrompt, protocol.PromptParams{ID: info.ID, Text: prompt}, new(protocol.PromptResult)); err != nil {
		t.Fatal(err)
	}
	answered := map[string]bool{}
	for {
		if ctx.Err() != nil {
			t.Fatal("the turn did not end in five minutes")
		}
		snap := store.Snapshot()
		model := snap.Attached[info.ID].Model
		for _, p := range model.Pending() {
			if answered[p.Request] {
				continue
			}
			option := ""
			for _, o := range p.Options {
				if o.Kind == "allow_once" {
					option = o.ID
				}
			}
			t.Logf("question %s: %s (%s), answering %s", p.Request, p.Title, p.Input, option)
			if err := c.Call(ctx, protocol.MSessionPermission, protocol.PermissionParams{ID: info.ID, Request: p.Request, Option: option}, new(protocol.Empty)); err != nil {
				t.Fatalf("answering %s: %v", p.Request, err)
			}
			answered[p.Request] = true
		}
		if s := snap.Sessions[info.ID]; model.LastSeq() > 2 && !model.Busy() && s.State != protocol.StateWorking {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	// the transcript as onid keeps it
	var kept wire.ChatAttachResult
	if err := chats.command(ctx, wire.OpChatAttach, wire.ChatAttachArgs{ID: info.ID}, &kept); err != nil {
		t.Fatal(err)
	}
	final := store.Snapshot().Sessions[info.ID]
	t.Logf("chat %s on %s: state %s, turns %d, preview %q", info.ID, final.Harness, final.State, final.Turns, final.Preview)
	if path := os.Getenv("RYONI_CHAT_LOG"); path != "" {
		raw, _ := json.Marshal(kept)
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if len(answered) == 0 {
		t.Error("the harness asked nothing; in ask mode it asks before running a command")
	}
}
