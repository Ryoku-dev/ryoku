package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// emberTestServer keeps device keys the way the account server does: a new key takes the
// place of the active one with the same name.
type emberTestServer struct {
	// what GET /v1/ember says, and the mark each one carried
	status map[string]any
	marks  []string
	*httptest.Server
	sync.Mutex
	active  map[string]string // key to the name it was made with
	minted  int
	full    bool // the account has its 10 active keys
	revokes bool // knows DELETE /v1/ember/device
	down    bool // every Ember request fails
	hangs   bool // no Ember request is answered
}

func startEmberTestServer(t *testing.T) *emberTestServer {
	t.Helper()
	s := &emberTestServer{active: map[string]string{}, revokes: true}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.Lock()
		defer s.Unlock()
		if s.hangs && strings.HasPrefix(r.URL.Path, "/v1/ember") {
			<-r.Context().Done()
			return
		}
		key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		_, valid := s.active[key]
		w.Header().Set("Content-Type", "application/json")
		if s.down && strings.HasPrefix(r.URL.Path, "/v1/ember") {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		switch route := r.Method + " " + r.URL.Path; {
		case route == "GET /v1/account" && key == "test-account-access":
			json.NewEncoder(w).Encode(map[string]any{"account": map[string]string{"id": "ra_abcdefghijklmnop"}})
		case route == "POST /v1/ember/device" && key == "test-account-access":
			if s.full {
				w.WriteHeader(http.StatusConflict)
				return
			}
			var body struct{ Name string }
			json.NewDecoder(r.Body).Decode(&body)
			for k, name := range s.active {
				if name == body.Name {
					delete(s.active, k)
				}
			}
			s.minted++
			made := fmt.Sprintf("emb_test-key-%d", s.minted)
			s.active[made] = body.Name
			json.NewEncoder(w).Encode(map[string]string{"key": made})
		case route == "GET /v1/ember" && valid:
			say := map[string]any{"active": true, "model": "ember"}
			if s.status != nil {
				say = maps.Clone(s.status)
			}
			mark := r.Header.Get("X-Ember-Computer-Key")
			s.marks = append(s.marks, mark)
			if mark != "" {
				say["marked"] = true
			}
			json.NewEncoder(w).Encode(say)
		case route == "DELETE /v1/ember/device" && s.revokes && valid:
			delete(s.active, key)
			json.NewEncoder(w).Encode(map[string]bool{"revoked": true})
		case route == "DELETE /v1/ember/device" && !s.revokes:
			http.NotFound(w, r)
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *emberTestServer) revoke(key string) {
	s.Lock()
	defer s.Unlock()
	delete(s.active, key)
}

func (s *emberTestServer) has(key string) bool {
	s.Lock()
	defer s.Unlock()
	_, ok := s.active[key]
	return ok
}

// useEmberComputer makes the next calls come from one signed-in computer: its own
// keyring, state and machine id. The returned func switches back to it later.
func useEmberComputer(t *testing.T, s *emberTestServer, machine string) (context.Context, func()) {
	t.Helper()
	if os.Getenv("RYOKU_TEST_SECRET_SERVICE") != "1" {
		t.Skip("requires isolated real Secret Service; set RYOKU_TEST_SECRET_SERVICE=1")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	t.Cleanup(cancel)
	data, id := t.TempDir(), filepath.Join(t.TempDir(), "machine-id")
	if err := os.WriteFile(id, []byte(machine+"\n"), 0o444); err != nil {
		t.Fatal(err)
	}
	old := accountEmberMachineID
	t.Cleanup(func() { accountEmberMachineID = old })
	t.Setenv("RYOKU_ACCOUNTS_URL", s.URL)
	startCardAccountTestKeyring(t)
	bus, path, run := os.Getenv("DBUS_SESSION_BUS_ADDRESS"), os.Getenv("PATH"), os.Getenv("XDG_RUNTIME_DIR")
	use := func() {
		t.Setenv("DBUS_SESSION_BUS_ADDRESS", bus)
		t.Setenv("PATH", path)
		t.Setenv("XDG_RUNTIME_DIR", run)
		t.Setenv("XDG_DATA_HOME", data)
		accountEmberMachineID = id
	}
	use()
	record := cardAccountRecord{Server: s.URL, Issuer: "https://issuer.example", Endpoint: "https://issuer.example/oauth/token", ClientID: "test-client", AccountID: "ra_abcdefghijklmnop", Access: "test-account-access", Expires: time.Now().Add(time.Hour).Unix()}
	if err := cardAccountSecret(ctx, s.URL, "store", "tokens", record, nil); err != nil {
		t.Fatal(err)
	}
	return ctx, use
}

func emberTestKey(t *testing.T, ctx context.Context) string {
	t.Helper()
	out, err := accountEmber(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	return out.(map[string]string)["key"]
}

const (
	machineOne = "0123456789abcdef0123456789abcdef"
	machineTwo = "fedcba9876543210fedcba9876543210"
)

// Nothing of free asks happens until the server says it counts them, and only for a person without the plan.
func TestAccountEmberCounts(t *testing.T) {
	s := startEmberTestServer(t)
	ctx, _ := useEmberComputer(t, s, machineOne)
	const mark = "d57ef2747c4d15ae58b31c33b68f578552f563cc949825ba63b0fadc7964c736"
	status := func(say map[string]any) (map[string]any, []string) {
		t.Helper()
		s.Lock()
		s.status, s.marks = say, nil
		s.Unlock()
		out, err := accountEmber(ctx, []string{"status"})
		if err != nil {
			t.Fatal(err)
		}
		s.Lock()
		defer s.Unlock()
		return out.(map[string]any), s.marks
	}
	handed := func() string {
		t.Helper()
		out, err := accountEmber(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		return out.(map[string]string)["computer"]
	}
	free := map[string]any{"active": false, "plan": nil, "reason": "not_entitled", "counts": true}
	for _, quiet := range []map[string]any{
		{"active": false, "plan": nil, "reason": "not_entitled"},
		{"active": false, "plan": nil, "reason": "not_entitled", "counts": false},
		{"active": true, "plan": "ember", "reason": nil, "counts": true},
		{"active": true, "plan": "ember", "reason": "limit_reached", "counts": true},
		// a payer, though the plan is null
		{"active": false, "plan": nil, "reason": "consent_required", "counts": true},
		{"active": false, "plan": nil, "reason": "account_on_hold", "counts": true},
		{"active": false, "plan": nil, "reason": "unsupported_country", "counts": true},
	} {
		if _, marks := status(quiet); !slices.Equal(marks, []string{""}) || handed() != "" {
			t.Errorf("%v: sent %q, hands out %q", quiet, marks, handed())
		}
	}
	got, marks := status(free)
	if !slices.Equal(marks, []string{"", mark}) || got["marked"] != true || got["connected"] != true || handed() != mark {
		t.Errorf("free: sent %q, got %v, hands out %q", marks, got, handed())
	}
	// an answer that did not arrive says nothing
	s.Lock()
	s.down = true
	s.Unlock()
	if _, err := accountEmber(ctx, []string{"status"}); err == nil || handed() != mark {
		t.Errorf("down: %v, hands out %q", err, handed())
	}
	s.Lock()
	s.down = false
	s.Unlock()
	// another server does not inherit it
	if accountEmberCounts("https://other.example") {
		t.Error("another server counts too")
	}
	status(map[string]any{"active": false, "plan": nil, "reason": "not_entitled"})
	if handed() != "" {
		t.Errorf("counts gone, still hands out %q", handed())
	}
	status(free)
	if _, err := accountEmber(ctx, []string{"forget"}); err != nil || accountEmberCounts(s.URL) {
		t.Errorf("signed out: %v, stamp stands", err)
	}
}

// The mark's test value is the account server's own (contract of the free asks).
func TestAccountEmberMark(t *testing.T) {
	id := filepath.Join(t.TempDir(), "machine-id")
	old := accountEmberMachineID
	defer func() { accountEmberMachineID = old }()
	accountEmberMachineID = id
	var sent []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent = append(sent, r.Header.Get("X-Ember-Computer-Key"))
		fmt.Fprint(w, `{"active":true,"plan":"free","asks":{"limit":20,"left":13}}`)
	}))
	defer server.Close()
	for _, c := range []struct{ machine, want string }{
		{machineOne, "d57ef2747c4d15ae58b31c33b68f578552f563cc949825ba63b0fadc7964c736"},
		{"", ""}, {machineOne[:30], ""},
	} {
		if err := os.WriteFile(id, []byte(c.machine+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		var status map[string]any
		if _, err := accountEmberAsk(t.Context(), server.URL, accountEmberKey{Key: "emb_x"}, accountEmberMark(), &status); err != nil {
			t.Fatal(err)
		}
		if got := sent[len(sent)-1]; got != c.want {
			t.Errorf("id %q: sent %q", c.machine, got)
		}
		if asks, _ := status["asks"].(map[string]any); asks["left"] != 13.0 {
			t.Errorf("status lost the asks: %v", status)
		}
	}
	// no other call to the account server carries it
	if _, err := cardAccountRequest(t.Context(), "GET", server.URL+"/v1/account", "x", "", nil, nil); err != nil || sent[len(sent)-1] != "" {
		t.Errorf("another call: %v, sent %q", err, sent[len(sent)-1])
	}
}

func TestAccountEmberName(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	id := filepath.Join(t.TempDir(), "machine-id")
	old := accountEmberMachineID
	defer func() { accountEmberMachineID = old }()
	accountEmberMachineID = id
	name := func(machine, host string) string {
		t.Helper()
		if err := os.WriteFile(id, []byte(machine+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := accountEmberName(host)
		if err != nil || len(got) > 48 {
			t.Fatalf("name %q (%d bytes): %v", got, len(got), err)
		}
		return got
	}
	one := name(machineOne, "ryoku")
	if !regexp.MustCompile(`^ryoku · [0-9a-f]{4}$`).MatchString(one) {
		t.Fatalf("name %q", one)
	}
	if name(machineOne, "ryoku") != one || name(machineTwo, "ryoku") == one {
		t.Fatal("the mark must stay the same on one computer and differ on another")
	}
	if mark := one[len(one)-4:]; strings.Contains(machineOne, mark) {
		t.Fatalf("the mark %q is part of the machine id", mark)
	}
	if got := name(machineOne, ""); !strings.HasPrefix(got, "Ryoku computer · ") {
		t.Fatalf("no hostname gave %q", got)
	}
	for _, long := range []string{strings.Repeat("a", 64), strings.Repeat("é", 32)} {
		if got := name(machineOne, long); !strings.HasSuffix(got, one[len("ryoku"):]) || strings.ContainsRune(got, '\uFFFD') {
			t.Fatalf("a long hostname lost the mark: %q", got)
		}
	}
	// no usable machine id: one random mark, kept in the state folder
	kept := name("uninitialized", "ryoku")
	if kept == one {
		t.Fatal("an uninitialized machine id was used")
	}
	if err := os.Remove(id); err != nil {
		t.Fatal(err)
	}
	if again, err := accountEmberName("ryoku"); err != nil || again != kept {
		t.Fatalf("the kept mark changed: %q then %q (%v)", kept, again, err)
	}
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	if other, err := accountEmberName("ryoku"); err != nil || other == kept {
		t.Fatalf("two computers without a machine id share %q (%v)", other, err)
	}
}

// The installer calls every computer "ryoku", and a new key replaces the one with the same name.
func TestAccountEmberTwoComputersWithOneHostnameKeepTheirKeys(t *testing.T) {
	s := startEmberTestServer(t)
	ctx, first := useEmberComputer(t, s, machineOne)
	one := emberTestKey(t, ctx)
	ctx, _ = useEmberComputer(t, s, machineTwo)
	two := emberTestKey(t, ctx)
	if !s.has(one) || !s.has(two) {
		t.Fatalf("one computer revoked the other's key: %v", s.active)
	}
	first()
	if again := emberTestKey(t, ctx); again != one || s.minted != 2 {
		t.Fatalf("the first computer changed its key: %d made", s.minted)
	}
}

// A key saved by an older desktop has no name with it. It keeps working, and when another
// computer took its place this one gets a key of its own.
func TestAccountEmberOldKeyIsKeptThenReplacedOnce(t *testing.T) {
	for _, verb := range [][]string{nil, {"status"}} {
		t.Run(strings.Join(append([]string{"ember"}, verb...), " "), func(t *testing.T) {
			s := startEmberTestServer(t)
			ctx, _ := useEmberComputer(t, s, machineOne)
			s.active["emb_old"] = "ryoku"
			if err := cardAccountSecret(ctx, s.URL, "store", "ember", map[string]string{"key": "emb_old"}, nil); err != nil {
				t.Fatal(err)
			}
			if got := emberTestKey(t, ctx); got != "emb_old" || s.minted != 0 {
				t.Fatalf("a working key was replaced (%d made)", s.minted)
			}
			s.revoke("emb_old")
			if got := emberTestKey(t, ctx); got != "emb_old" {
				t.Fatal("the server was asked twice within a minute")
			}
			dir, err := cardAccountDir()
			if err != nil {
				t.Fatal(err)
			}
			past := time.Now().Add(-2 * time.Minute)
			if err := os.Chtimes(filepath.Join(dir, "ember-checked"), past, past); err != nil {
				t.Fatal(err)
			}
			if _, err := accountEmber(ctx, verb); err != nil {
				t.Fatal(err)
			}
			if got := emberTestKey(t, ctx); !s.has(got) || s.minted != 1 {
				t.Fatalf("key works %v, %d made, want one new key", s.has(got), s.minted)
			}
		})
	}
}

// Nothing but its owner ends a key with this computer's mark, so a new one would undo what they did.
func TestAccountEmberStaysRevokedUntilSignedInAgain(t *testing.T) {
	s := startEmberTestServer(t)
	ctx, _ := useEmberComputer(t, s, machineOne)
	revoked := emberTestKey(t, ctx)
	s.revoke(revoked)
	for range 3 {
		if got := emberTestKey(t, ctx); got != revoked {
			t.Fatal("a revoked computer got a new key")
		}
		out, err := accountEmber(ctx, []string{"status"})
		if err != nil || out.(map[string]any)["connected"] != false || out.(map[string]any)["reason"] != "key_revoked" {
			t.Fatal("status of a revoked computer", out, err)
		}
	}
	if s.minted != 1 {
		t.Fatalf("%d keys made after a revoke, want none", s.minted-1)
	}
	if _, err := accountEmber(ctx, []string{"forget"}); err != nil {
		t.Fatal(err)
	}
	if got := emberTestKey(t, ctx); !s.has(got) {
		t.Fatal("starting over gave no working key")
	}
}

func TestAccountEmberKeepsItsKeyWhenTheServerCannotAnswer(t *testing.T) {
	s := startEmberTestServer(t)
	ctx, _ := useEmberComputer(t, s, machineOne)
	key := emberTestKey(t, ctx)
	s.down = true
	if got := emberTestKey(t, ctx); got != key {
		t.Fatalf("got %q", got)
	}
	s.Server.Close()
	if got := emberTestKey(t, ctx); got != key || s.minted != 1 {
		t.Fatalf("offline: got %q, %d made", got, s.minted)
	}
}

func TestAccountEmberSaysWhenEveryKeyIsUsed(t *testing.T) {
	s := startEmberTestServer(t)
	ctx, _ := useEmberComputer(t, s, machineOne)
	s.full = true
	if _, err := accountEmber(ctx, nil); err == nil || !strings.Contains(err.Error(), "10 active Ember keys") {
		t.Fatal("the key limit was not explained", err)
	}
}

// Ryoni, voice and Settings can all ask first; each new key would revoke the one before.
func TestAccountEmberMakesOneKeyForCallersAtOnce(t *testing.T) {
	s := startEmberTestServer(t)
	ctx, _ := useEmberComputer(t, s, machineOne)
	keys := make([]string, 4)
	var wg sync.WaitGroup
	for i := range keys {
		wg.Go(func() {
			if out, err := accountEmber(ctx, nil); err == nil {
				keys[i] = out.(map[string]string)["key"]
			}
		})
	}
	wg.Wait()
	for _, key := range keys {
		if !s.has(key) || s.minted != 1 {
			t.Fatalf("keys %v, %d made", keys, s.minted)
		}
	}
}

func TestAccountEmberSignOutRevokesTheKeyOnTheServer(t *testing.T) {
	for name, set := range map[string]func(*emberTestServer){
		"revoked":           func(*emberTestServer) {},
		"older server":      func(s *emberTestServer) { s.revokes = false },
		"server has faults": func(s *emberTestServer) { s.down = true },
		"server hangs":      func(s *emberTestServer) { s.hangs = true },
		"offline":           func(s *emberTestServer) { s.Server.Close() },
	} {
		for _, verb := range [][]string{{"signout"}, {"ember", "forget"}} {
			t.Run(name+" "+strings.Join(verb, " "), func(t *testing.T) {
				s := startEmberTestServer(t)
				ctx, _ := useEmberComputer(t, s, machineOne)
				key := emberTestKey(t, ctx)
				set(s)
				start := time.Now()
				if err := runCardAccount(verb); err != nil {
					t.Fatal(err)
				}
				if took := time.Since(start); took > 8*time.Second {
					t.Fatalf("took %v", took)
				}
				if s.has(key) != (name != "revoked") {
					t.Fatalf("key still valid on the server: %v", s.has(key))
				}
				var left map[string]any
				if err := cardAccountSecret(ctx, s.URL, "lookup", "ember", nil, &left); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("the key stayed on this computer", err)
				}
				if err := cardAccountSecret(ctx, s.URL, "lookup", "tokens", nil, &left); (verb[0] == "signout") != errors.Is(err, os.ErrNotExist) {
					t.Fatal("sign-in after", verb, err)
				}
			})
		}
	}
}
