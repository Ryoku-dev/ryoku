package main

import (
	"context"
	"errors"
	"os"
	"strings"
)

// Ember's assistant on this computer. The account server makes one device key per computer after
// sign-in; it lives in the keyring and is printed only for Ryoku's own apps (Ryoni, voice), which
// run as this user. Signing out clears it.
type accountEmberKey struct {
	Key string `json:"key"`
}

func accountEmber(ctx context.Context, args []string) (any, error) {
	server, e := cardAccountServer()
	if e != nil {
		return nil, e
	}
	endpoint := strings.TrimRight(server, "/") + "/v1/ember"
	var saved accountEmberKey
	found := cardAccountSecret(ctx, server, "lookup", "ember", nil, &saved) == nil && strings.HasPrefix(saved.Key, "emb_")
	if len(args) > 0 && args[0] == "status" {
		// the Hub's usage bar asks before Ryoni ever has: make this computer's key now, the
		// same one Ryoni would make. Not signed in or no Ember: nothing to show, not an error.
		if !found && accountEmberMint(ctx, server, &saved) != nil {
			return map[string]any{"connected": false}, nil
		}
		var status map[string]any
		if e = cardAccountAPI(ctx, server, saved.Key, "GET", "/v1/ember", nil, &status); e != nil {
			return nil, e
		}
		status["connected"] = true
		return status, nil
	}
	if len(args) > 0 && args[0] == "forget" {
		return map[string]bool{"forgotten": true}, cardAccountSecret(ctx, server, "clear", "ember", nil, nil)
	}
	if len(args) > 0 {
		return nil, errors.New("account ember needs no argument, status or forget")
	}
	if !found {
		if e = accountEmberMint(ctx, server, &saved); e != nil {
			return nil, e
		}
	}
	return map[string]string{"key": saved.Key, "endpoint": endpoint, "model": "ember"}, nil
}

func accountEmberMint(ctx context.Context, server string, saved *accountEmberKey) error {
	_, token, e := cardAccountAccess(ctx)
	if e != nil {
		return e
	}
	name, _ := os.Hostname()
	if name == "" || len(name) > 48 {
		name = "Ryoku computer"
	}
	if e = cardAccountAPI(ctx, server, token, "POST", "/v1/ember/device", map[string]string{"name": name}, saved); e != nil {
		return e
	}
	if !strings.HasPrefix(saved.Key, "emb_") {
		return errors.New("the account server sent no Ember key")
	}
	return cardAccountSecret(ctx, server, "store", "ember", *saved, nil)
}
