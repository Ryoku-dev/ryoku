package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

type designProof struct {
	sha, sig, badge string
	at              int64
	undo            bool
}

// A holder's retirement is signed by their badge's own device over the design's hash, the moment
// and which way, and it goes to the team service. A clock more than ten minutes off is corrected
// from the gate's own Date before the second try.
func TestDesignRetireSignsItsOwnBadge(t *testing.T) {
	setCardMachine(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	owner, _, _ := badgeTestKeys(t)
	seed, e := badgeDeviceSeed()
	if e != nil {
		t.Fatal(e)
	}
	code := badgeTestCode(t, 1, 4, owner, seed, "aethctl")
	if e := badgeActivate(code); e != nil {
		t.Fatal(e)
	}
	badge, _ := badgeParse(code)
	sum := sha256.Sum256([]byte("eidolon"))
	design, e := rydSign(1, owner, sum, "aethctl", 1794697200)
	if e != nil {
		t.Fatal(e)
	}
	var mu sync.Mutex
	proofs := []designProof{}
	// the gate's clock runs an hour ahead until it has told this machine so once
	ahead := true
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/list":
			raw, _ := json.Marshal(teamWireList{V: 1, Badges: []string{code}, Designs: []string{design}})
			w.Write(raw)
		case "/v1/designs/retire":
			var body struct {
				SHA, Sig, Badge string
				At              int64
				Undo            bool
			}
			if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
				t.Error(e)
			}
			mu.Lock()
			proofs = append(proofs, designProof{body.SHA, body.Sig, body.Badge, body.At, body.Undo})
			gate := time.Now().Unix() + 3600
			stale := ahead
			ahead = false
			mu.Unlock()
			w.Header().Set("Date", time.Unix(gate, 0).UTC().Format(http.TimeFormat))
			if stale {
				w.WriteHeader(http.StatusBadRequest)
				w.Write([]byte(`{"error":"Invalid design hash or timestamp"}`))
				return
			}
			w.Write([]byte(`{"sha":"` + body.SHA + `","retired":true}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()
	t.Setenv("RYOKU_TEAM_URL", server.URL)

	if _, e := teamList(true); e != nil {
		t.Fatal(e)
	}
	out, e := designRetire(false)
	if e != nil {
		t.Fatal(e)
	}
	if out["sha"] != hex.EncodeToString(sum[:]) || out["retired"] != true {
		t.Fatal("wrong answer", out)
	}
	out, e = designRetire(true)
	if e != nil || out["retired"] != false {
		t.Fatal("the design was not put back", out, e)
	}
	mu.Lock()
	got := append([]designProof{}, proofs...)
	mu.Unlock()
	if len(got) != 3 || got[0].at == got[1].at {
		t.Fatal("the refused first try was not retried in the gate's time", got)
	}
	// the accepted retirement and the restore both carry this machine's badge device signature
	for _, p := range []designProof{got[1], got[2]} {
		if p.sha != hex.EncodeToString(sum[:]) || p.badge != code {
			t.Fatal("retired the wrong design or badge", p)
		}
		payload, e := designRetirePayload(p.sha, p.at, p.undo)
		if e != nil {
			t.Fatal(e)
		}
		sig, e := base64.StdEncoding.DecodeString(p.sig)
		if e != nil {
			t.Fatal(e)
		}
		if !verifyDomain(badge.device, "ryoku-design-retire-v1", payload, sig) {
			t.Fatal("the request is not signed by this machine's badge device", p)
		}
	}
	if got[1].undo || !got[2].undo {
		t.Fatal("retire and restore are not told apart", got)
	}
	if _, e := designRetirePayload("nope", time.Now().Unix(), false); e == nil {
		t.Fatal("a design hash that is not 32 bytes was accepted")
	}
}

// A machine that holds no badge never asks the gate.
func TestDesignRetireNeedsABadge(t *testing.T) {
	setCardMachine(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if _, e := designRetire(false); e == nil {
		t.Fatal("a badge-less machine retired a design")
	}
}
