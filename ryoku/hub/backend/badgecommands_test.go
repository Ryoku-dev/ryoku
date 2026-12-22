package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

func TestBadgeCommandsPublishInspectHolderRevoke(t *testing.T) {
	_, mika, _ := badgeTestKeys(t)
	setCardMachine(t)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	seed, e := badgeDeviceSeed()
	if e != nil {
		t.Fatal(e)
	}
	request := requestCode(badgeDevicePublic(seed))
	key := filepath.Join(t.TempDir(), "mika.key")
	if e = os.WriteFile(key, []byte(base64.StdEncoding.EncodeToString(mika)), 0600); e != nil {
		t.Fatal(e)
	}
	wire := teamWireList{V: 1, Badges: []string{}, Revoked: []string{}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/list":
			json.NewEncoder(w).Encode(wire)
		case "/v1/badges":
			raw, _ := io.ReadAll(r.Body)
			b, e := badgeParse(string(raw))
			if e != nil {
				t.Error(e)
				w.WriteHeader(400)
				return
			}
			wire.Badges = append(wire.Badges, b.Code)
			json.NewEncoder(w).Encode(map[string]string{"id": b.ID})
		case "/v1/revoke":
			raw, _ := io.ReadAll(r.Body)
			wire.Revoked = append(wire.Revoked, string(raw))
			w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("RYOKU_TEAM_URL", server.URL)
	out := captureStdout(t, func() {
		if e = badgeCommand([]string{"issue", "--issuer", "mika", "--key-file", key, "--role", "contributor", "--login", "neur0map", "--request", request}); e != nil {
			t.Fatal(e)
		}
	})
	var issued struct {
		Code      string `json:"code"`
		ID        string `json:"id"`
		Published bool   `json:"published"`
	}
	if e = json.Unmarshal([]byte(out), &issued); e != nil || !issued.Published {
		t.Fatal(out, e)
	}
	out = captureStdout(t, func() {
		if e = badgeCommand([]string{"activate", issued.Code}); e != nil {
			t.Fatal(e)
		}
	})
	var status badgeStatusResult
	if e = json.Unmarshal([]byte(out), &status); e != nil || status.Badge == nil || !status.Published || status.CardID != cardIDText(badgeDevicePublic(seed)) {
		t.Fatal(out, e)
	}
	for _, command := range [][]string{{"status"}, {"inspect", issued.Code}, {"list", "--refresh"}, {"holder", "neur0map"}} {
		out = captureStdout(t, func() {
			if e = badgeCommand(command); e != nil {
				t.Fatal(e)
			}
		})
		if !json.Valid([]byte(out)) {
			t.Fatal("non-JSON output", out)
		}
		if command[0] == "holder" && !bytes.Contains([]byte(out), []byte(`"roleIds":[2]`)) {
			t.Fatal("role IDs not numeric array", out)
		}
	}
	if result := badgeInspect("RYB-!!!"); result["kind"] != "badge" || result["valid"] != false {
		t.Fatal(result)
	}
	out = captureStdout(t, func() {
		if e = badgeCommand([]string{"revoke", "--issuer", "mika", "--key-file", key, issued.ID}); e != nil {
			t.Fatal(e)
		}
	})
	if !bytes.Contains([]byte(out), []byte(`"published":true`)) {
		t.Fatal(out)
	}
	status, e = badgeStatus(false)
	if e != nil || status.Badge != nil || status.Published {
		t.Fatal(status, e)
	}
}

func TestBadgeV2LayoutsAndInspectShapes(t *testing.T) {
	owner, _, device := badgeTestKeys(t)
	request := requestCode(badgeDevicePublic(device))
	badge := badgeTestCode(t, 1, 4, owner, device, "neur0map")
	b, _ := badgeParse(badge)
	revoke, _ := revokeSign(1, owner, b.ID, 319)
	tests := []struct {
		prefix, text, domain string
		length               int
		keys                 []string
	}{
		{"RYQ", request, "", 35, []string{"kind", "valid", "cardId", "device"}},
		{"RYB", badge, "ryoku-badge-v2", 110, []string{"kind", "valid", "id", "role", "roleId", "login", "issuer", "issued", "cardId", "device"}},
		{"RYX", revoke, "ryoku-revoke-v2", 76, []string{"kind", "valid", "issuer", "target", "issued"}},
	}
	for _, tc := range tests {
		t.Run(tc.prefix, func(t *testing.T) {
			raw, e := parseCodeText(tc.prefix, tc.text)
			if e != nil || len(raw) != tc.length || raw[0] != 2 {
				t.Fatal("wrong v2 layout", len(raw), e)
			}
			fields := badgeInspect(tc.text)
			keys := make([]string, 0, len(fields))
			for key := range fields {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			sort.Strings(tc.keys)
			if !reflect.DeepEqual(keys, tc.keys) || fields["valid"] != true {
				t.Fatal("inspect shape", fields)
			}
			raw[0] = 1
			if tc.prefix == "RYQ" {
				binary.BigEndian.PutUint16(raw[33:], crc16(raw[:33]))
			} else {
				payload := raw[:len(raw)-64]
				copy(raw[len(raw)-64:], signDomain(owner, tc.domain, payload))
			}
			if badgeInspect(codeText(tc.prefix, raw))["valid"] != false {
				t.Fatal("signed legacy version accepted")
			}
		})
	}
	raw, _ := parseCodeText("RYB", badge)
	if !bytes.Equal(raw[3:35], badgeDevicePublic(device)) || binary.BigEndian.Uint16(raw[35:37]) != 318 || raw[37] != 8 {
		t.Fatal("badge field offsets")
	}
	holder := teamHolder(teamVerifiedList{Badges: []badgeInfo{b, b}}, "neur0map")
	if !reflect.DeepEqual(holder["cardIds"], []string{b.CardID}) || len(holder) != 4 {
		t.Fatal("holder shape or dedupe", holder)
	}
}

// A badge given, changed or removed in Ryoku Centre reaches the machine without pasting a code.
func TestOwnBadgeFollowsTheTeamList(t *testing.T) {
	owner, _, _ := badgeTestKeys(t)
	setCardMachine(t)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	seed, e := badgeDeviceSeed()
	if e != nil {
		t.Fatal(e)
	}
	mine, e := requestParse(requestCode(badgeDevicePublic(seed)))
	if e != nil {
		t.Fatal(e)
	}
	sign := func(req requestInfo, role byte) badgeInfo {
		code, e := badgeSign(1, role, owner, req, "octo", "", 300)
		if e != nil {
			t.Fatal(e)
		}
		b, e := badgeParse(code)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	other := mine
	other.device = append([]byte{mine.device[0] ^ 1}, mine.device[1:]...)
	stranger, first, second := sign(other, 5), sign(mine, 2), sign(mine, 4)
	wire, reads := teamWireList{V: 1, Badges: []string{stranger.Code}}, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reads++
		json.NewEncoder(w).Encode(wire)
	}))
	defer server.Close()
	t.Setenv("RYOKU_TEAM_URL", server.URL)
	is := func(refresh, held bool, id string) {
		t.Helper()
		b, h, published, _ := ownBadge(refresh)
		if h != held || (held && (b.ID != id || !published)) {
			t.Fatalf("refresh %v: held %v badge %s %s", refresh, h, b.Role, b.ID)
		}
	}
	if is(false, false, ""); reads != 0 {
		t.Fatal("a machine without a badge read the list in the background")
	}
	is(true, false, "")
	wire.Badges = append(wire.Badges, first.Code)
	is(true, true, first.ID)
	is(false, true, first.ID)
	// changed in Centre: the new badge is out before the old one is taken back
	revoke, e := revokeSign(1, owner, first.ID, 300)
	if e != nil {
		t.Fatal(e)
	}
	wire.Badges = append(wire.Badges, second.Code)
	is(true, true, first.ID)
	wire.Revoked = []string{revoke}
	is(true, true, second.ID)
	if b, e := badgeActive(); e != nil || b.ID != second.ID {
		t.Fatal("the new badge was not kept", b.ID, e)
	}
	if revoke, e = revokeSign(1, owner, second.ID, 300); e != nil {
		t.Fatal(e)
	}
	wire.Revoked = append(wire.Revoked, revoke)
	is(true, false, "")
}
