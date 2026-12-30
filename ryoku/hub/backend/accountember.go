package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Ember's assistant on this computer. The account server makes one device key per computer after
// sign-in; it lives in the keyring and is printed only for Ryoku's own apps (Ryoni, voice), which
// run as this user. Signing out revokes and clears it.
type accountEmberKey struct {
	Key string `json:"key"`
	// Name is what this computer called itself, mark included. Keys from older desktops have none:
	// theirs was the bare hostname, so another computer's new key may have replaced them.
	Name string `json:"name,omitempty"`
}

func accountEmber(ctx context.Context, args []string) (any, error) {
	server, e := cardAccountServer()
	if e != nil {
		return nil, e
	}
	if len(args) > 0 && args[0] == "forget" {
		unlock, e := cardAccountNamedLock(ctx, "ember.lock")
		if e != nil {
			return nil, e
		}
		defer unlock()
		return map[string]bool{"forgotten": true}, accountEmberDrop(ctx, server)
	}
	if len(args) > 0 && args[0] != "status" {
		return nil, errors.New("account ember needs no argument, status or forget")
	}
	saved, found := accountEmberSaved(ctx, server)
	if len(args) > 0 {
		// the Hub's usage bar asks before Ryoni ever has: make this computer's key now, the
		// same one Ryoni would make. Not signed in or no Ember: nothing to show, not an error.
		if !found {
			if saved, e = accountEmberMint(ctx, server, ""); e != nil {
				return map[string]any{"connected": false}, nil
			}
		}
		var status map[string]any
		code, e := accountEmberAsk(ctx, server, saved, "", &status)
		if code == http.StatusUnauthorized && saved.Name == "" {
			if saved, e = accountEmberMint(ctx, server, saved.Key); e != nil {
				return map[string]any{"connected": false}, nil
			}
			code, e = accountEmberAsk(ctx, server, saved, "", &status)
		}
		if code == http.StatusUnauthorized {
			// Only its owner ends a key with this computer's mark. A new one would undo that,
			// so Ember stays off here until they sign out and in again.
			return map[string]any{"connected": false, "reason": "key_revoked"}, nil
		}
		if e != nil {
			return nil, e
		}
		status = accountEmberCounted(ctx, server, saved, status)
		status["connected"] = true
		return status, nil
	}
	if !found || saved.Name == "" && accountEmberReplaced(ctx, server, saved) {
		if saved, e = accountEmberMint(ctx, server, saved.Key); e != nil {
			return nil, e
		}
	}
	out := map[string]string{"key": saved.Key, "endpoint": server + "/v1/ember", "model": "ember"}
	if mark := accountEmberMark(); mark != "" && accountEmberCounts(server) {
		out["computer"] = mark
	}
	return out, nil
}

func accountEmberSaved(ctx context.Context, server string) (accountEmberKey, bool) {
	var saved accountEmberKey
	if cardAccountSecret(ctx, server, "lookup", "ember", nil, &saved) != nil || !strings.HasPrefix(saved.Key, "emb_") {
		return accountEmberKey{}, false
	}
	return saved, true
}

func accountEmberAsk(ctx context.Context, server string, saved accountEmberKey, mark string, status *map[string]any) (int, error) {
	return cardAccountRequest(context.WithValue(ctx, accountEmberMarkKey{}, mark), "GET", server+"/v1/ember", saved.Key, "", nil, status)
}

// The stamp holds the address of the server that counts free asks, so another
// server does not inherit it. Only while it stands does this computer's mark leave.
const accountEmberCountsStamp = "ember-counts"

func accountEmberCounts(server string) bool {
	dir, e := cardAccountDir()
	if e != nil {
		return false
	}
	raw, e := os.ReadFile(filepath.Join(dir, accountEmberCountsStamp))
	return e == nil && string(raw) == server
}

func accountEmberUncount() {
	if dir, e := cardAccountDir(); e == nil {
		_ = os.Remove(filepath.Join(dir, accountEmberCountsStamp))
	}
}

// accountEmberCounted takes a whole status answer. When the server counts free asks and the
// person has no plan, it asks once more with the mark and gives that answer. Only the reason
// tells who has none: a payer on hold or with terms to accept has a null plan too.
func accountEmberCounted(ctx context.Context, server string, saved accountEmberKey, status map[string]any) map[string]any {
	if status["counts"] != true || status["reason"] != "not_entitled" {
		accountEmberUncount()
		return status
	}
	mark := accountEmberMark()
	if mark == "" {
		return status
	}
	var counted map[string]any
	if _, e := accountEmberAsk(ctx, server, saved, mark, &counted); e != nil || counted == nil {
		return status
	}
	_ = cardAccountWriteBytes(accountEmberCountsStamp, []byte(server))
	return counted
}

// accountEmberReplaced reports whether the server no longer knows a key from an older desktop.
// Voice asks for the key on every question, so the server is asked at most once a minute.
func accountEmberReplaced(ctx context.Context, server string, saved accountEmberKey) bool {
	const stamp = "ember-checked"
	if dir, e := cardAccountDir(); e == nil {
		if st, e := os.Stat(filepath.Join(dir, stamp)); e == nil && time.Since(st.ModTime()).Abs() < time.Minute {
			return false
		}
	}
	ctx, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	if code, _ := accountEmberAsk(ctx, server, saved, "", nil); code == http.StatusUnauthorized {
		return true
	}
	_ = cardAccountWriteBytes(stamp, nil)
	return false
}

// accountEmberMint makes this computer's key in place of the refused one ("" when it has none).
// Callers queue: each new key revokes the one before, so the late ones take what the first made.
func accountEmberMint(ctx context.Context, server, refused string) (accountEmberKey, error) {
	var made accountEmberKey
	unlock, e := cardAccountNamedLock(ctx, "ember.lock")
	if e != nil {
		return made, e
	}
	defer unlock()
	if saved, found := accountEmberSaved(ctx, server); found && saved.Key != refused {
		return saved, nil
	}
	_, token, e := cardAccountAccess(ctx)
	if e != nil {
		return made, e
	}
	host, _ := os.Hostname()
	name, e := accountEmberName(host)
	if e != nil {
		return made, e
	}
	body, e := cardAccountJSON(map[string]string{"name": name})
	if e != nil {
		return made, e
	}
	code, e := cardAccountRequest(ctx, "POST", server+"/v1/ember/device", token, "application/json", body, &made)
	if code == http.StatusConflict {
		return made, errors.New("This account has 10 active Ember keys; revoke one you no longer use on the account website")
	}
	if e != nil {
		return made, e
	}
	if !strings.HasPrefix(made.Key, "emb_") {
		return made, errors.New("the account server sent no Ember key")
	}
	made.Name = name
	return made, cardAccountSecret(ctx, server, "store", "ember", made, nil)
}

// accountEmberDrop ends this computer's key on the server, if it can be reached and knows how,
// and always here. The caller holds ember.lock, so no key is made meanwhile.
func accountEmberDrop(ctx context.Context, server string) error {
	accountEmberUncount()
	if saved, found := accountEmberSaved(ctx, server); found {
		revokeCtx, stop := context.WithTimeout(ctx, 3*time.Second)
		_ = cardAccountAPI(revokeCtx, server, saved.Key, "DELETE", "/v1/ember/device", nil, nil)
		stop()
	}
	return cardAccountSecret(ctx, server, "clear", "ember", nil, nil)
}

var accountEmberMachineID = "/etc/machine-id"

type accountEmberMarkKey struct{}

// accountEmberMark is what free asks are counted by: one value per computer, whoever signs in.
// It is a keyed hash, so the machine id stays here. A computer without an id sends none.
func accountEmberMark() string {
	raw, _ := os.ReadFile(accountEmberMachineID)
	id, e := hex.DecodeString(strings.TrimSpace(string(raw)))
	if e != nil || len(id) != 16 {
		return ""
	}
	mark := hmac.New(sha256.New, id)
	mark.Write([]byte("ryoku ember free asks"))
	return hex.EncodeToString(mark.Sum(nil))
}

// accountEmberName is the hostname with a short mark, "ryoku · 3f2a": the installer calls every
// computer "ryoku", and the server keeps one key per name. It fits the server's 48 characters.
func accountEmberName(host string) (string, error) {
	raw, _ := os.ReadFile(accountEmberMachineID)
	id, e := hex.DecodeString(strings.TrimSpace(string(raw)))
	if e != nil || len(id) != 16 {
		var kept struct{ ID string }
		if cardAccountRead("computer.json", &kept) != nil || kept.ID == "" {
			kept.ID = rand.Text()
			if e = cardAccountWrite("computer.json", kept); e != nil {
				return "", e
			}
		}
		id = []byte(kept.ID)
	}
	// machine-id(5): never send the id itself, only a keyed hash of it made for one app.
	// The user is in it because two people on one computer each have a key.
	mark := hmac.New(sha256.New, id)
	fmt.Fprintf(mark, "ryoku ember device key, user %d", os.Getuid())
	if len(host) > 40 {
		host = strings.ToValidUTF8(host[:40], "")
	}
	if host == "" {
		host = "Ryoku computer"
	}
	return host + " · " + hex.EncodeToString(mark.Sum(nil)[:2]), nil
}
