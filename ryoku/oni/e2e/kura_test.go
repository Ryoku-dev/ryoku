package e2e

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"ryoku/oni/wire"
)

const kuraPassphrase = "correct horse battery 7"

// envScript is the program Kura binds: it proves it got its values by
// their digests, prints one raw so the scrubber has something to hide, and
// reports what it can reach. It is given the canary and a path in the
// scenario's home to try writing, and never writes to $HOME, which a Kura
// run takes from the account rather than from the scenario.
const envScript = `#!/bin/sh
printf 'proj_sha=%s\n' "$(printf %s "$PROJ_VAR" | sha256sum | cut -d' ' -f1)"
printf 'ask_sha=%s\n' "$(printf %s "$ASK_VAR" | sha256sum | cut -d' ' -f1)"
printf 'raw=%s\n' "$PROJ_VAR"
printf 'proxy=%s\n' "${HTTPS_PROXY:-unset}"
printf 'caller=%s\n' "${ONI_E2E_CALLER_TOKEN:-unset}"
printf 'home_env=%s\n' "$HOME"
if cat "$1" >/dev/null 2>&1; then echo canary=readable; else echo canary=unreadable; fi
if echo x >"$2" 2>/dev/null; then echo home=writable; rm -f "$2"; else echo home=readonly; fi
echo pid1=$(cat /proc/1/comm)
echo done
`

// runnerScript is a harness that runs the bound program through ryoni run
// from inside its session: $1 is the --env reference, $2 the program, $3
// and $4 its arguments, and a fifth argument runs it a second time. Asked
// for its version, as the registry does, it does nothing.
const runnerScript = `#!/bin/sh
case "$1" in -*) exit 0 ;; esac
ryoni run --env "$1" -- "$2" "$3" "$4"
echo "run_exit=$?"
if [ -n "$5" ]; then
	ryoni run --env "$1" -- "$2" "$3" "$4"
	echo "run2_exit=$?"
fi
`

type echoServer struct {
	*httptest.Server
	mu   sync.Mutex
	auth []string
}

// newEchoServer answers every request with the Authorization header it got,
// as a careless API echoes a credential back.
func newEchoServer(t *testing.T) *echoServer {
	s := &echoServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		s.mu.Lock()
		s.auth = append(s.auth, r.Header.Get("Authorization"))
		s.mu.Unlock()
		fmt.Fprintf(w, "auth=%s\nhost=%s\n", r.Header.Get("Authorization"), r.Host)
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *echoServer) seen() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.auth...)
}

func facts(out string) map[string]string {
	m := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			m[k] = v
		}
	}
	return m
}

func digest(v string) string {
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:])
}

// TestKura creates Kura through its admin socket as the app does, then uses
// it only through ryoni: names, a bound HTTP request, an unbound one that
// needs the passphrase, a bound program, an ask binding answered on the
// link, a run from inside a shielded session, and locking; finally no file
// or output holds a stored value.
func TestKura(t *testing.T) {
	h := newHome(t, map[string]any{"on": true})
	sh := newShell(t, h)
	sh.startBroker()
	canary := filepath.Join(h.dir, ".ssh", "canary")
	must(t, os.MkdirAll(filepath.Dir(canary), 0o700))
	must(t, os.WriteFile(canary, []byte(canaryText), 0o600))
	probe := filepath.Join(h.dir, "kura-write")
	tools := filepath.Join(h.dir, "tools")
	must(t, os.MkdirAll(tools, 0o700))
	program := filepath.Join(tools, "envcheck.sh")
	must(t, os.WriteFile(program, []byte(envScript), 0o700))
	runner := filepath.Join(tools, "runner.sh")
	must(t, os.WriteFile(runner, []byte(runnerScript), 0o700))
	server := newEchoServer(t)
	port := server.Listener.Addr().(*net.TCPAddr).Port
	bound := fmt.Sprintf("http://127.0.0.1:%d/echo", port)

	keyValue := secretValue("key-")
	projValue := secretValue("proj-")
	askValue := secretValue("ask-")
	values := []string{keyValue, projValue, askValue}

	// The app's part: create, unlock, store.
	kura := h.dial(t, wire.SideKuraAdmin)
	var recovery wire.RecoveryResult
	mustCall(t, kura, wire.OpKuraInit, wire.PassphraseArgs{Passphrase: kuraPassphrase}, &recovery)
	if recovery.Recovery == "" {
		t.Fatal("kura.init returned no recovery code")
	}
	values = append(values, recovery.Recovery)
	var state wire.KuraState
	if err := call(t, kura, wire.OpKuraUnlock, wire.KuraUnlockArgs{Passphrase: kuraPassphrase}, &state); err != nil {
		t.Logf("kura.unlock after init: %v", err)
	}
	mustCall(t, kura, wire.OpKuraState, wire.Empty{}, &state)
	if !state.Exists || state.Locked {
		t.Fatalf("Kura after init and unlock: %+v", state)
	}
	h.track(state.Pid)
	mustCall(t, kura, wire.OpKuraSetPut, wire.KuraSetPutArgs{Set: wire.Set{Name: "proj", Path: h.work}}, nil)
	put := func(item wire.ItemInput) {
		t.Helper()
		mustCall(t, kura, wire.OpKuraItemPut, wire.KuraItemPutArgs{Item: item}, nil)
	}
	// A host rule names the port when it is not the scheme's own.
	put(wire.ItemInput{Kind: "key", Name: "API_KEY", Value: &keyValue, Bindings: []wire.Binding{{
		Kind: "host", Host: fmt.Sprintf("127.0.0.1:%d", port), Mode: "allow", Attach: wire.Attach{Type: "bearer"},
		AllowHTTP: true, AllowPrivate: true,
	}}})
	put(wire.ItemInput{Kind: "variable", Name: "PROJ_VAR", Set: "proj", Value: &projValue, Bindings: []wire.Binding{{
		Kind: "program", Program: program, Mode: "allow",
	}}})
	put(wire.ItemInput{Kind: "variable", Name: "ASK_VAR", Value: &askValue, Bindings: []wire.Binding{{
		Kind: "program", Program: program, Mode: "ask",
	}}})
	kura.Close()

	var verdict string
	var verdictMu sync.Mutex
	sh.setAnswer(func(a linkApproval) string {
		verdictMu.Lock()
		defer verdictMu.Unlock()
		return verdict
	})
	answer := func(v string) {
		verdictMu.Lock()
		verdict = v
		verdictMu.Unlock()
	}
	answer("deny")

	t.Run("ryoni kura lists names and never a value", func(t *testing.T) {
		r := h.ryoni(runOpts{}, "kura")
		var names wire.KuraNamesResult
		if r.code != 0 || json.Unmarshal([]byte(r.stdout), &names) != nil {
			t.Fatalf("ryoni kura: %s", r)
		}
		got := map[string]wire.NameEntry{}
		for _, e := range names.Items {
			got[e.Name] = e
		}
		if names.Locked || len(got) != 3 || got["API_KEY"].Kind != "key" || len(got["API_KEY"].Hosts) != 1 ||
			got["PROJ_VAR"].Set != "proj" || len(got["PROJ_VAR"].Programs) != 1 {
			t.Fatalf("names: %+v", names)
		}
	})

	t.Run("a bound host gets the credential and the echo is hidden", func(t *testing.T) {
		r := h.ryoni(runOpts{env: []string{"HTTPS_PROXY=http://127.0.0.1:9"}}, "http", "--auth", "API_KEY", "-H", "Authorization: Bearer caller-supplied", bound)
		if r.code != 0 || !strings.Contains(r.stdout, "auth=Bearer [API_KEY]") {
			t.Fatalf("ryoni http to the bound host: %s", r)
		}
		seen := server.seen()
		if len(seen) != 1 || seen[0] != "Bearer "+keyValue {
			t.Fatalf("the server got Authorization %q", seen)
		}
	})

	t.Run("a bound program gets its value, hidden in its output, and no caller variable", func(t *testing.T) {
		r := h.ryoni(runOpts{env: []string{"HTTPS_PROXY=http://127.0.0.1:9", callerSecretName + "=" + callerSecretValue}},
			"run", "--env", "PROJ_VAR=proj/PROJ_VAR", "--", program, canary, probe)
		f := facts(r.stdout)
		if r.code != 0 {
			t.Fatalf("ryoni run: %s", r)
		}
		if f["proj_sha"] != digest(projValue) {
			t.Errorf("the program did not get PROJ_VAR: %s", r.stdout)
		}
		if f["raw"] != "[PROJ_VAR]" {
			t.Errorf("the printed value was not hidden: raw=%q", f["raw"])
		}
		if f["proxy"] != "unset" || f["caller"] != "unset" {
			t.Errorf("caller variables reached the program: proxy=%q caller=%q", f["proxy"], f["caller"])
		}
		if f["ask_sha"] != digest("") {
			t.Errorf("ASK_VAR reached a run that did not name it")
		}
		if f["canary"] != "readable" || f["home"] != "writable" {
			t.Errorf("a run from the terminal is not open: %s", r.stdout)
		}
		if f["home_env"] != h.dir {
			t.Logf("finding: the program's HOME is %q, not the HOME onid runs with (%s)", f["home_env"], h.dir)
		}
		r = h.ryoni(runOpts{}, "run", "--env-set", "proj", "--", program, canary, probe)
		if f := facts(r.stdout); r.code != 0 || f["proj_sha"] != digest(projValue) {
			t.Errorf("ryoni run --env-set proj: %s", r)
		}
		r = h.ryoni(runOpts{}, "run", "--env", "PROJ_VAR", "--", program, canary, probe)
		// A variable of a set is named set/NAME (or oni://set/<set>/NAME); a
		// bare name means a variable in no set, so two projects' variables
		// of one name never stand in for each other.
		if r.code != 1 || strings.TrimSpace(r.stderr) != "ryoni: Kura holds no such item." || strings.Contains(r.stdout, "proj_sha") {
			t.Errorf("a set variable named without its set: %s", r)
		}
	})

	t.Run("an ask binding is answered on the link", func(t *testing.T) {
		run := func() (result, int) {
			before := len(sh.shown())
			r := h.ryoni(runOpts{}, "run", "--env", "ASK_VAR=ASK_VAR", "--", program, canary, probe)
			return r, len(sh.shown()) - before
		}
		answer("deny")
		r, asked := run()
		if r.code == 0 || asked != 1 || strings.Contains(r.stdout, "ask_sha") {
			t.Fatalf("a denied run: asked %d, %s", asked, r)
		}
		a := sh.shown()[len(sh.shown())-1]
		if a.Kind != "use" || !strings.Contains(a.Title, "ASK_VAR") || !strings.HasPrefix(a.Subject, program+" ") || !strings.HasPrefix(a.Requester, "ryoni (") {
			t.Errorf("the approval does not name the use: %+v", a)
		}
		answer("once")
		r, asked = run()
		if f := facts(r.stdout); r.code != 0 || asked != 1 || f["ask_sha"] != digest(askValue) {
			t.Fatalf("a run allowed once: asked %d, %s", asked, r)
		}
		r, asked = run()
		if asked != 1 || r.code != 0 {
			t.Fatalf("once covered a second run: asked %d, %s", asked, r)
		}
		answer("deny")
	})

	if r := h.ryoni(runOpts{}, "harness", "register", "runner", runner, "Runner", "--driver=generic"); r.code != 0 {
		t.Fatalf("register: %s", r)
	}

	t.Run("ryoni run inside a shielded session runs the program shielded", func(t *testing.T) {
		r := h.ryoni(runOpts{}, "harness", "run", "runner", "--", "PROJ_VAR=proj/PROJ_VAR", program, canary, probe)
		f := facts(r.stdout)
		if r.code != 0 || f["run_exit"] != "0" || f["proj_sha"] != digest(projValue) || f["raw"] != "[PROJ_VAR]" {
			t.Fatalf("ryoni run from a shielded harness: %s", r)
		}
		if f["canary"] != "unreadable" || f["home"] != "readonly" || f["pid1"] == "systemd" {
			t.Errorf("the run from the shielded session was not shielded: %s", r.stdout)
		}
	})

	t.Run("a session answer covers the session's next use", func(t *testing.T) {
		answer("session")
		before := len(sh.shown())
		r := h.ryoni(runOpts{}, "harness", "run", "runner", "--", "ASK_VAR=ASK_VAR", program, canary, probe, "twice")
		answer("deny")
		f := facts(r.stdout)
		asked := sh.shown()[before:]
		if r.code != 0 || f["run_exit"] != "0" || f["run2_exit"] != "0" || len(asked) != 1 {
			t.Fatalf("two runs in one session after a session answer: asked %d, %s", len(asked), r)
		}
		if !strings.HasPrefix(asked[0].Requester, "Runner (") || !strings.HasSuffix(asked[0].Requester, ", shielded") {
			t.Errorf("the requester label is %q", asked[0].Requester)
		}
		before = len(sh.shown())
		r = h.ryoni(runOpts{}, "harness", "run", "runner", "--", "ASK_VAR=ASK_VAR", program, canary, probe)
		if f := facts(r.stdout); f["run_exit"] == "0" || len(sh.shown())-before != 1 {
			t.Errorf("a new session inherited the last one's grant: %s", r)
		}
	})

	t.Run("a locked Kura gives nothing out until the passphrase unlocks it", func(t *testing.T) {
		if r := h.ryoni(runOpts{}, "kura", "lock"); r.code != 0 || !strings.Contains(r.stdout, `"locked":true`) {
			t.Fatalf("ryoni kura lock: %s", r)
		}
		r := h.ryoni(runOpts{}, "kura")
		if r.code != 0 || strings.TrimSpace(r.stdout) != `{"locked":true,"items":[]}` {
			t.Errorf("ryoni kura while locked: %s", r)
		}
		h.scriptPrompt(map[string]any{"passphrase": "wrong passphrase 1"}, map[string]any{"passphrase": kuraPassphrase})
		before := len(server.seen())
		r = h.ryoni(runOpts{}, "http", "--auth", "API_KEY", bound)
		log := h.promptLog()
		if r.code != 0 || len(server.seen()) != before+1 || len(log) != 2 || log[0].Question.Kind != "unlock" ||
			!strings.Contains(string(log[0].Verdict), `"left":2`) || !strings.Contains(string(log[1].Verdict), `"ok":true`) {
			t.Fatalf("a use while locked: prompt %+v, %s", log, r)
		}
		if r := h.ryoni(runOpts{}, "kura", "lock"); r.code != 0 {
			t.Fatalf("ryoni kura lock: %s", r)
		}
		h.scriptPrompt(map[string]any{"cancel": true})
		before = len(server.seen())
		r = h.ryoni(runOpts{}, "http", "--auth", "API_KEY", bound)
		if r.code == 0 || len(server.seen()) != before {
			t.Errorf("a use went through while Kura was locked: %s", r)
		}
		r = h.ryoni(runOpts{}, "run", "--env", "PROJ_VAR=proj/PROJ_VAR", "--", program, canary, probe)
		if r.code == 0 || strings.Contains(r.stdout, "proj_sha") {
			t.Errorf("a run went through while Kura was locked: %s", r)
		}
	})

	t.Run("a host the key is not bound to needs the passphrase", func(t *testing.T) {
		var st wire.KuraState
		admin := h.dial(t, wire.SideKuraAdmin)
		mustCall(t, admin, wire.OpKuraUnlock, wire.KuraUnlockArgs{Passphrase: kuraPassphrase}, &st)
		// the cancelled prompt above keeps new prompts away for 30 s
		time.Sleep(31 * time.Second)
		h.scriptPrompt(map[string]any{"cancel": true})
		url := fmt.Sprintf("http://localhost:%d/echo", port)
		before, asked := len(server.seen()), len(h.promptLog())
		r := h.ryoni(runOpts{}, "http", "--auth", "API_KEY", url)
		if r.code == 0 || len(server.seen()) != before {
			t.Fatalf("a request to an unbound host went through: %s", r)
		}
		log := h.promptLog()
		if len(log) != asked+1 {
			t.Fatalf("no prompt opened for the unbound host: %s", r)
		}
		q := log[len(log)-1]
		if q.Answered != "cancel" || q.Question.Kind != "approve" || q.Question.Item != "API_KEY" ||
			q.Question.Target != "GET "+url || !strings.HasPrefix(q.Question.Requester, "ryoni") {
			t.Errorf("the prompt: %+v", q)
		}
	})

	h.sweep(t, values...)
}
