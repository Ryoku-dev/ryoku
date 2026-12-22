package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var badgeWriteVectors = flag.Bool("write-vectors", false, "write deterministic team gate vectors")

func badgeTestKeys(t *testing.T) ([]byte, []byte, []byte) {
	t.Helper()
	owner := bytes.Repeat([]byte{1}, 32)
	mika := bytes.Repeat([]byte{2}, 32)
	device := bytes.Repeat([]byte{3}, 32)
	old := badgeIssuerKeys
	badgeIssuerKeys = map[byte][]byte{1: badgeDevicePublic(owner), 2: badgeDevicePublic(mika)}
	t.Cleanup(func() { badgeIssuerKeys = old })
	return owner, mika, device
}
func badgeTestCode(t *testing.T, issuer, role byte, seed, device []byte, login string) string {
	t.Helper()
	req, e := requestParse(requestCode(badgeDevicePublic(device)))
	if e != nil {
		t.Fatal(e)
	}
	code, e := badgeSign(issuer, role, seed, req, login, "", 318)
	if e != nil {
		t.Fatal(e)
	}
	return code
}
func TestBadgeCodesRoundTripAndForgeries(t *testing.T) {
	owner, mika, device := badgeTestKeys(t)
	id := cardID(badgeDevicePublic(device))
	request := requestCode(badgeDevicePublic(device))
	req, e := requestParse(strings.ToLower(strings.ReplaceAll(request, "-", " \n")))
	if e != nil || req.CardID != cardIDText(badgeDevicePublic(device)) {
		t.Fatal(req, e)
	}
	badReq, _ := parseCodeText("RYQ", request)
	badReq[1] ^= 1
	if _, e = requestParse(codeText("RYQ", badReq)); e == nil {
		t.Fatal("bad CRC accepted")
	}
	for issuer, seed := range map[byte][]byte{1: owner, 2: mika} {
		for role := byte(1); role <= 5; role++ {
			code, e := badgeSign(issuer, role, seed, req, "Ryoku-dev", "", 318)
			if !badgeRoleAllowed(issuer, role) {
				if e == nil {
					t.Fatal("Mika signed team role")
				}
				continue
			}
			b, e := badgeParse(code)
			if e != nil || b.RoleID != role || b.CardID != req.CardID || b.Login != "Ryoku-dev" {
				t.Fatal(b, e)
			}
			raw, _ := parseCodeText("RYB", code)
			for name, text := range map[string]string{"tampered": codeText("RYB", append(append([]byte{}, raw[:10]...), append([]byte{raw[10] ^ 1}, raw[11:]...)...)), "wrong prefix": strings.Replace(code, "RYB", "RYD", 1), "truncated": code[:len(code)-8]} {
				t.Run(name, func(t *testing.T) {
					if _, e := badgeParse(text); e == nil {
						t.Fatal("forgery accepted")
					}
				})
			}
			raw[2] = 4
			payload := raw[:len(raw)-64]
			if issuer == 2 {
				forged := codeText("RYB", append(payload, signDomain(mika, "ryoku-badge-v2", payload)...))
				if _, e := badgeParse(forged); e == nil {
					t.Fatal("Mika core forgery")
				}
			}
			wrong, _ := badgeSign(issuer, role, bytes.Repeat([]byte{9}, 32), req, "Ryoku-dev", "", 318)
			if _, e := badgeParse(wrong); e == nil {
				t.Fatal("wrong key accepted")
			}
		}
	}
	for _, login := range []string{"", "-bad", "bad-", "a_b", strings.Repeat("a", 40)} {
		if _, e := badgeSign(1, 1, owner, req, login, "", 0); e == nil {
			t.Fatal("bad login", login)
		}
	}
	code := badgeTestCode(t, 1, 4, owner, device, "neur0map")
	b, _ := badgeParse(code)
	if b.CardID != fmt.Sprintf("%x", id) {
		t.Fatal("badge id not derived from device")
	}
	rev, e := revokeSign(1, owner, b.ID, 319)
	if e != nil {
		t.Fatal(e)
	}
	r, e := revokeParse(rev)
	if e != nil || r.Target != b.ID {
		t.Fatal(r, e)
	}
	for _, text := range []string{code, rev, request} {
		if badgeInspect(text)["valid"] != true {
			t.Fatal("inspect rejected valid code")
		}
	}
	if _, e := parseCodeText("RYB", strings.Repeat("A", 601)); e == nil {
		t.Fatal("unbounded code accepted")
	}
}
func TestBadgeActivationDevice(t *testing.T) {
	owner, _, other := badgeTestKeys(t)
	setCardMachine(t)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	seed, e := badgeDeviceSeed()
	if e != nil {
		t.Fatal(e)
	}
	again, e := badgeDeviceSeed()
	if e != nil || !bytes.Equal(seed, again) {
		t.Fatal("device key changed", e)
	}
	dir, _ := badgeDataDir()
	for path, want := range map[string]os.FileMode{dir: 0700, filepath.Join(dir, "device.key"): 0600} {
		st, e := os.Stat(path)
		if e != nil || st.Mode().Perm() != want {
			t.Fatal("key permissions", e)
		}
	}
	code := badgeTestCode(t, 1, 4, owner, seed, "neur0map")
	if e = badgeActivate(code); e != nil {
		t.Fatal(e)
	}
	if _, e = badgeActive(); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []string{badgeTestCode(t, 1, 4, owner, other, "neur0map")} {
		if e = badgeActivate(bad); e == nil {
			t.Fatal("activated foreign badge")
		}
	}
	key := filepath.Join(t.TempDir(), "mika.key")
	os.WriteFile(key, []byte(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{2}, 32))), 0644)
	// a restrictive umask would have masked the mode WriteFile asked for
	os.Chmod(key, 0644)
	if _, e = loadIssuerSeed("mika", key); e == nil {
		t.Fatal("public key file accepted")
	}
	os.Chmod(key, 0600)
	if _, e = loadIssuerSeed("mika", key); e != nil {
		t.Fatal(e)
	}
}
func TestTeamListIgnoresInvalidAndRevoked(t *testing.T) {
	owner, mika, device := badgeTestKeys(t)
	core := badgeTestCode(t, 1, 4, owner, device, "neur0map")
	tester := badgeTestCode(t, 2, 1, mika, device, "tester")
	b, _ := badgeParse(core)
	rev, _ := revokeSign(2, mika, b.ID, 320)
	wire := teamWireList{V: 1, Badges: []string{core, tester, "bad"}, Revoked: []string{rev, "bad"}}
	raw, _ := json.Marshal(wire)
	list, e := teamVerifyList(raw)
	if e != nil || len(list.Badges) != 2 {
		t.Fatal(list, e)
	}
	rev, _ = revokeSign(1, owner, b.ID, 320)
	wire.Revoked = append(wire.Revoked, rev)
	raw, _ = json.Marshal(wire)
	list, e = teamVerifyList(raw)
	if e != nil || len(list.Badges) != 1 {
		t.Fatal(list, e)
	}
}

func TestTeamHTTPBoundariesAndCache(t *testing.T) {
	setCardMachine(t)
	for _, url := range []string{"http://example.com", "https://u:p@example.com", "https://example.com/path", "file:///tmp/a"} {
		t.Setenv("RYOKU_TEAM_URL", url)
		if _, e := teamURL(); e == nil {
			t.Fatal("unsafe team URL", url)
		}
	}
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path == "/large" {
			w.Write(bytes.Repeat([]byte{'a'}, 65))
			return
		}
		w.Write([]byte(`{"v":1,"badges":[],"revoked":[]}`))
	}))
	defer srv.Close()
	t.Setenv("RYOKU_TEAM_URL", srv.URL)
	if _, _, e := teamGet("/large", 64); e == nil {
		t.Fatal("unbounded response")
	}
	for range 2 {
		if _, e := teamList(false); e != nil {
			t.Fatal(e)
		}
	}
	if requests != 2 {
		t.Fatal("cache not used", requests)
	}
}
func TestWriteVectors(t *testing.T) {
	if !*badgeWriteVectors {
		t.Skip("pass -write-vectors to generate cross-language vectors")
	}
	owner, mika, device := badgeTestKeys(t)
	request := requestCode(badgeDevicePublic(device))
	code := badgeTestCode(t, 1, 4, owner, device, "neur0map")
	badge, _ := badgeParse(code)
	revoke, _ := revokeSign(1, owner, badge.ID, 319)
	vectors := []map[string]any{}
	add := func(kind string, valid bool, fields map[string]any) {
		v := map[string]any{"kind": kind, "valid": valid, "ownerKey": base64.StdEncoding.EncodeToString(badgeDevicePublic(owner)), "mikaKey": base64.StdEncoding.EncodeToString(badgeDevicePublic(mika))}
		for k, x := range fields {
			v[k] = x
		}
		vectors = append(vectors, v)
	}
	prefixes := map[string]string{"request": "RYQ", "badge": "RYB", "revoke": "RYX"}
	for _, kind := range []string{"request", "badge", "revoke"} {
		text := map[string]string{"request": request, "badge": code, "revoke": revoke}[kind]
		add(kind, true, map[string]any{"text": text})
		add(kind, false, map[string]any{"text": text[:len(text)-8]})
		legacy, _ := parseCodeText(prefixes[kind], text)
		legacy[0] = 1
		add(kind, false, map[string]any{"text": codeText(prefixes[kind], legacy)})
		raw, _ := parseCodeText(prefixes[kind], text)
		raw[2] ^= 1
		add(kind, false, map[string]any{"text": codeText(prefixes[kind], raw)})
	}
	add("badge", true, map[string]any{"text": code, "id": badge.ID, "cardId": badge.CardID, "role": 4, "issuer": 1, "login": "neur0map", "day": 318})
	add("request", true, map[string]any{"text": request, "cardId": badge.CardID})
	raw, _ := parseCodeText("RYB", code)
	raw[1] = 2
	payload := raw[:len(raw)-64]
	add("badge", false, map[string]any{"text": codeText("RYB", append(payload, signDomain(mika, "ryoku-badge-v2", payload)...))})
	add("badge", false, map[string]any{"text": strings.Replace(code, "RYB", "RYD", 1)})
	// a v3 badge names the program its holder tested; the program is signed with the rest
	program := badgeTestProgramCode(t, 2, 1, mika, device, "tester", "Ryoku v2 Hyperion")
	programBadge, _ := badgeParse(program)
	add("badge", true, map[string]any{"text": program, "id": programBadge.ID, "cardId": programBadge.CardID, "role": 1, "issuer": 2, "login": "tester", "day": 318, "program": "Ryoku v2 Hyperion"})
	longest := strings.Repeat("Ryoku v3.0+ ", 3) + "Edge"
	add("badge", true, map[string]any{"text": badgeTestProgramCode(t, 1, 2, owner, device, "Ryoku-dev", longest), "program": longest})
	raw, _ = parseCodeText("RYB", program)
	raw[len(raw)-65] ^= 1
	add("badge", false, map[string]any{"text": codeText("RYB", raw)})
	raw, _ = parseCodeText("RYB", program)
	payload = raw[:len(raw)-64]
	add("badge", false, map[string]any{"text": codeText("RYB", append(payload, signDomain(mika, "ryoku-badge-v2", payload)...))})
	v4 := append([]byte{4}, payload[1:]...)
	add("badge", false, map[string]any{"text": codeText("RYB", append(v4, signDomain(mika, "ryoku-badge-v3", v4)...))})
	for _, text := range []string{"Ryoku  v2", "Ryoku_v2", " Ryoku", "Ryoku.", strings.Repeat("a", 41)} {
		add("badge", false, map[string]any{"text": badgeTestRawProgram(mika, 2, 1, device, "tester", text)})
	}
	raw, _ = parseCodeText("RYB", badgeTestCode(t, 2, 1, mika, device, "tester"))
	raw[0] = 3
	payload = raw[:len(raw)-64]
	add("badge", false, map[string]any{"text": codeText("RYB", append(payload, signDomain(mika, "ryoku-badge-v3", payload)...))})
	rawJSON, e := json.MarshalIndent(vectors, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join("..", "..", "..", "release", "team-badges", "test", "vectors.json")
	if e = os.WriteFile(path, append(rawJSON, '\n'), 0644); e != nil {
		t.Fatal(e)
	}
	t.Logf("wrote %d vectors", len(vectors))
}
