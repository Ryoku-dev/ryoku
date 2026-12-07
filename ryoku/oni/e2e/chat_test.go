package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"ryoku/oni/internal/acp/acptest"
	"ryoku/oni/wire"
)

var (
	stubOnce sync.Once
	stubPath string
	stubErr  error
)

// acpstub builds the scripted ACP agent once per run.
func acpstub(t *testing.T) string {
	t.Helper()
	stubOnce.Do(func() {
		module, err := filepath.Abs("..")
		if err != nil {
			stubErr = err
			return
		}
		stubPath = filepath.Join(scratch, "acpstub-bin", "acpstub")
		cmd := exec.Command("go", "build", "-o", stubPath, "./e2e/acpstub")
		cmd.Dir = module
		if out, err := cmd.CombinedOutput(); err != nil {
			stubErr = fmt.Errorf("%v\n%s", err, out)
		}
	})
	if stubErr != nil {
		t.Fatal(stubErr)
	}
	return stubPath
}

// chatEvents reads the JSON lines chat send and chat log print.
func chatEvents(t *testing.T, out string) []wire.ChatEvent {
	t.Helper()
	var evs []wire.ChatEvent
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if !strings.Contains(line, `"seq"`) {
			continue
		}
		var ev wire.ChatEvent
		must(t, json.Unmarshal([]byte(line), &ev))
		evs = append(evs, ev)
	}
	return evs
}

func chatSaid(t *testing.T, evs []wire.ChatEvent) string {
	t.Helper()
	var b strings.Builder
	for _, ev := range evs {
		if ev.Kind == wire.ChatEvText {
			var d wire.ChatTextData
			must(t, json.Unmarshal(ev.Data, &d))
			b.WriteString(d.Delta)
		}
	}
	return b.String()
}

func chatOf(t *testing.T, evs []wire.ChatEvent, kind string) []wire.ChatEvent {
	t.Helper()
	var out []wire.ChatEvent
	for _, ev := range evs {
		if ev.Kind == kind {
			out = append(out, ev)
		}
	}
	return out
}

// TestChat runs a harness chat through the real onid and ryoni with a
// scripted ACP agent in its shield: a streamed turn, a permission the
// person answers on the desktop, the policy of the chat's mode, a cancel, a
// restart of onid that the chat resumes from, a temporary chat that leaves
// nothing behind and a transcript that keeps no secret.
func TestChat(t *testing.T) {
	h := newHome(t, map[string]any{"on": true})
	sh := newShell(t, h)
	sh.startBroker()
	must(t, os.Link(acpstub(t), filepath.Join(h.bin, "acpstub")))
	must(t, os.MkdirAll(filepath.Join(h.dir, ".acpstub"), 0o700))
	admin := h.dial(t, wire.SideAdmin)
	mustCall(t, admin, wire.OpHarnessRegister, wire.HarnessRegisterArgs{Record: wire.HarnessRecord{
		ID: "stub", Name: "Stub", Command: filepath.Join(h.bin, "acpstub"), Driver: "generic",
		AcpCommand: "acpstub", StateDirs: []string{"~/.acpstub"},
	}}, nil)
	chatsDir := filepath.Join(h.dir, ".local", "state", "ryoku", "oni", "chats")

	newChat := func(t *testing.T, args ...string) wire.ChatInfo {
		t.Helper()
		r := h.ryoni(runOpts{}, append([]string{"chat", "new", "--harness=stub"}, args...)...)
		if r.code != 0 {
			t.Fatalf("chat new: %s", r)
		}
		var info wire.ChatInfo
		must(t, json.Unmarshal([]byte(r.stdout), &info))
		return info
	}
	send := func(t *testing.T, id, text string, want int) []wire.ChatEvent {
		t.Helper()
		r := h.ryoni(runOpts{}, "chat", "send", id, text)
		if r.code != want {
			t.Fatalf("chat send %q: %s", text, r)
		}
		return chatEvents(t, r.stdout)
	}

	info := newChat(t, "--title=First chat")
	if info.State != wire.ChatStarting || info.Harness != "stub" || !strings.HasPrefix(info.ID, "ask-") {
		t.Fatalf("new chat %+v", info)
	}

	t.Run("a turn streams to the end", func(t *testing.T) {
		evs := send(t, info.ID, "hello world", 0)
		if got := chatSaid(t, evs); got != "You said: hello world." {
			t.Fatalf("said %q", got)
		}
		if len(chatOf(t, evs, wire.ChatEvUser)) != 1 || len(chatOf(t, evs, wire.ChatEvTurnStart)) != 1 || evs[len(evs)-1].Kind != wire.ChatEvTurnEnd {
			t.Fatalf("events %+v", evs)
		}
	})

	t.Run("the person answers a permission on the desktop", func(t *testing.T) {
		sh.setAnswer(func(a linkApproval) string {
			if a.Title == "Stub wants to run a command." && a.Subject == "make test" {
				return "once"
			}
			return ""
		})
		before := len(sh.shown())
		evs := send(t, info.ID, "run it with permission", 0)
		shown := sh.shown()[before:]
		if len(shown) != 1 || !strings.HasPrefix(shown[0].Requester, "Stub (") || shown[0].Expires < time.Now().Add(5*time.Minute).Unix() {
			t.Fatalf("the desktop showed %+v", shown)
		}
		if !strings.Contains(chatSaid(t, evs), "allowed with allow-once") {
			t.Fatalf("the harness heard %q", chatSaid(t, evs))
		}
		var res wire.ChatPermissionResolvedData
		must(t, json.Unmarshal(chatOf(t, evs, wire.ChatEvPermissionResolved)[0].Data, &res))
		if res.By != wire.ChatByUser || res.Option != "allow-once" || res.Outcome != wire.ChatOutcomeSelected {
			t.Fatalf("resolved %+v", res)
		}
		// only the app or the desktop answers a chat's question
		err := call(t, admin, wire.OpChatPermission, wire.ChatPermissionArgs{ID: info.ID, Request: "p1", Option: "allow-once"}, nil)
		if wire.CodeOf(err) != wire.CodeDenied {
			t.Fatalf("an answer from a program that is not the app: %v", err)
		}
	})

	t.Run("a read-only chat refuses without asking", func(t *testing.T) {
		if r := h.ryoni(runOpts{}, "chat", "mode", info.ID, "read-only"); r.code != 0 {
			t.Fatalf("mode: %s", r)
		}
		before := len(sh.shown())
		evs := send(t, info.ID, "permission please", 0)
		if len(sh.shown()) != before || !strings.Contains(chatSaid(t, evs), "not allowed: reject-once") || len(chatOf(t, evs, wire.ChatEvNotice)) != 1 {
			t.Fatalf("read-only: %d shown, %q", len(sh.shown())-before, chatSaid(t, evs))
		}
		if r := h.ryoni(runOpts{}, "chat", "mode", info.ID, "ask"); r.code != 0 {
			t.Fatalf("mode: %s", r)
		}
	})

	t.Run("cancel ends the turn", func(t *testing.T) {
		var turn wire.ChatPromptResult
		mustCall(t, admin, wire.OpChatPrompt, wire.ChatPromptArgs{ID: info.ID, Text: "be slow"}, &turn)
		lastText := func() []wire.ChatEvent {
			r := h.ryoni(runOpts{}, "chat", "log", info.ID)
			return chatEvents(t, r.stdout)
		}
		waitFor(t, 20*time.Second, "the slow turn to stream", func() bool {
			evs := lastText()
			return len(evs) > 0 && evs[len(evs)-1].Kind == wire.ChatEvText
		})
		if r := h.ryoni(runOpts{}, "chat", "cancel", info.ID); r.code != 0 {
			t.Fatalf("cancel: %s", r)
		}
		waitFor(t, 20*time.Second, "the cancelled turn to end", func() bool {
			evs := lastText()
			if len(evs) == 0 || evs[len(evs)-1].Kind != wire.ChatEvTurnEnd {
				return false
			}
			var end wire.ChatTurnEndData
			must(t, json.Unmarshal(evs[len(evs)-1].Data, &end))
			if end.Turn != turn.Turn || end.Stop != wire.ChatStopCancelled {
				t.Fatalf("end %+v", end)
			}
			return true
		})
	})

	t.Run("a secret stays out of the transcript", func(t *testing.T) {
		evs := send(t, info.ID, "tell the secret", 0)
		if !strings.Contains(chatSaid(t, evs), acptest.SecretText) {
			t.Fatalf("the person does not see the answer: %q", chatSaid(t, evs))
		}
	})

	tmp := newChat(t, "--temporary")
	t.Run("a temporary chat writes nothing", func(t *testing.T) {
		send(t, tmp.ID, "hello", 0)
		if _, err := os.Stat(filepath.Join(chatsDir, tmp.ID)); !os.IsNotExist(err) {
			t.Fatalf("a temporary chat has a folder: %v", err)
		}
	})

	t.Run("onid restarts and the chat resumes", func(t *testing.T) {
		sh.closeLifeline()
		if _, ok := sh.waitExit(20 * time.Second); !ok {
			t.Fatal("onid did not end")
		}
		data, err := os.ReadFile(filepath.Join(chatsDir, info.ID, "events.jsonl"))
		must(t, err)
		if strings.Contains(string(data), acptest.SecretText) || strings.Contains(string(data), acptest.SecretText[10:]) {
			t.Fatal("the transcript keeps the secret")
		}
		if !strings.Contains(string(data), "hello world") {
			t.Fatal("the transcript lost the first turn")
		}
		if _, err := os.Stat(filepath.Dir(tmp.Cwd)); !os.IsNotExist(err) {
			t.Fatalf("the temporary chat's folder outlived onid: %v", err)
		}
		r := h.ryoni(runOpts{}, "chat", "list")
		var list wire.ChatListResult
		must(t, json.Unmarshal([]byte(r.stdout), &list))
		if len(list.Sessions) != 1 || list.Sessions[0].ID != info.ID || list.Sessions[0].State != wire.ChatStopped {
			t.Fatalf("after the restart: %s", r)
		}
		evs := send(t, info.ID, "remember", 0)
		if got := chatSaid(t, evs); !strings.Contains(got, "hello world") || !strings.Contains(got, "tell the secret") {
			t.Fatalf("the harness lost its session: %q", got)
		}
		if len(chatOf(t, evs, wire.ChatEvNotice)) != 0 {
			t.Fatalf("a resumed chat started fresh: %+v", evs)
		}
	})

	t.Run("delete removes the chat", func(t *testing.T) {
		if r := h.ryoni(runOpts{}, "chat", "delete", info.ID); r.code != 0 {
			t.Fatalf("delete: %s", r)
		}
		waitFor(t, 10*time.Second, "the chat's folder to go", func() bool {
			_, err := os.Stat(filepath.Join(chatsDir, info.ID))
			return os.IsNotExist(err)
		})
	})
	h.sweep(t, daemonSecretValue)
}

// TestChatOmpSmoke runs one real chat on omp in its shield, when
// ONI_CHAT_OMP_MODELS names an omp models.yml for the throwaway home (a
// free provider is enough) and ONI_CHAT_OMP_MODEL the model to choose. It
// asks for a command, so the permission travels to the desktop and back.
// The transcript goes to the test log and to chat-smoke.jsonl in the run
// directory.
func TestChatOmpSmoke(t *testing.T) {
	models, model := os.Getenv("ONI_CHAT_OMP_MODELS"), os.Getenv("ONI_CHAT_OMP_MODEL")
	if models == "" || model == "" {
		t.Skip("set ONI_CHAT_OMP_MODELS and ONI_CHAT_OMP_MODEL to chat with a real omp")
	}
	omp, err := exec.LookPath("omp")
	if err != nil {
		t.Skip("omp is not installed")
	}
	h := newHome(t, map[string]any{"on": true})
	sh := newShell(t, h)
	sh.startBroker()
	data, err := os.ReadFile(models)
	must(t, err)
	must(t, os.MkdirAll(filepath.Join(h.dir, ".omp", "agent"), 0o700))
	must(t, os.WriteFile(filepath.Join(h.dir, ".omp", "agent", "models.yml"), data, 0o600))
	admin := h.dial(t, wire.SideAdmin)
	mustCall(t, admin, wire.OpHarnessRegister, wire.HarnessRegisterArgs{Record: wire.HarnessRecord{
		ID: "omp-smoke", Name: "omp", Command: omp, Driver: "omp", SkillDir: ".omp/agent/skills",
		AcpArgs: []string{"acp", "--no-title", "--no-skills", "--no-rules", "--no-extensions", "--no-lsp", "--tools=read,bash"},
	}}, nil)
	sh.setAnswer(func(a linkApproval) string {
		if strings.HasPrefix(a.Title, "omp wants to") {
			return "once"
		}
		return ""
	})
	r := h.ryoni(runOpts{}, "chat", "new", "--harness=omp-smoke", "--model="+model, "--title=Smoke")
	if r.code != 0 {
		t.Fatalf("chat new: %s", r)
	}
	var info wire.ChatInfo
	must(t, json.Unmarshal([]byte(r.stdout), &info))
	r = h.ryoni(runOpts{}, "chat", "send", info.ID, "Run the shell command `echo smoke-ok` with your bash tool and tell me exactly what it printed.")
	must(t, os.WriteFile(filepath.Join(scratch, "chat-smoke.jsonl"), []byte(r.stdout), 0o600))
	if r.code != 0 {
		t.Fatalf("chat send: %s\nonid: %s", r, h.daemonLog.String())
	}
	evs := chatEvents(t, r.stdout)
	if len(chatOf(t, evs, wire.ChatEvPermission)) == 0 || !strings.Contains(chatSaid(t, evs), "smoke-ok") {
		t.Fatalf("the turn: %s", r.stdout)
	}
	l := h.ryoni(runOpts{}, "chat", "list")
	t.Logf("chat list: %s", l.stdout)
}
