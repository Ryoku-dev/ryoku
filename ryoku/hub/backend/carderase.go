package main

// carderase.go: deleting this machine's card from friends' binders. The gate keeps a bare
// tombstone for an erased card, and every friend's Ryoku deletes its copy when its binder next
// checks. Settings and the uninstaller call this; turning the card offline (cardonline.go) only
// withdraws it and leaves friends their copies.

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// recordErase deletes this machine's card from Ryoku's card service and from friends' binders. The
// card goes offline first so a background sync can't publish it again behind the erase. The
// gate checks the device key against the card id, so an erase works even after a withdrawal or
// expiry left it no record.
func recordErase() error {
	dir, e := badgeDataDir()
	if e != nil {
		return e
	}
	if e = atomicWrite(filepath.Join(dir, "online"), []byte("off"), 0600); e != nil {
		return e
	}
	seed, e := badgeDeviceSeed()
	if e != nil {
		return e
	}
	defer clear(seed)
	device := badgeDevicePublic(seed)
	id := cardIDText(device)
	at := time.Now().Unix()
	for clocked := false; ; clocked = true {
		// the withdrawal's layout under its own domain, so a withdrawal's signature can't erase
		payload, e := recordDeletePayload(id, at)
		if e != nil {
			return e
		}
		body, e := json.Marshal(map[string]any{"id": id, "at": at, "device": base64.StdEncoding.EncodeToString(device),
			"sig": base64.StdEncoding.EncodeToString(signDomain(seed, "ryoku-card-erase-v1", payload))})
		if e != nil {
			return e
		}
		reply, e := cardsExchange(http.MethodPost, "/v1/cards/"+id+"/erase", "application/json", body, nil, 4096)
		if e != nil {
			return e
		}
		if reply.status == http.StatusOK {
			return recordForgetErased(at)
		}
		// this computer's clock is more than ten minutes off: date the erase in the gate's time
		if !clocked && !reply.date.IsZero() && (reply.date.Unix()-at > 600 || at-reply.date.Unix() > 600) {
			at = reply.date.Unix()
			continue
		}
		return fmt.Errorf("Ryoku's card service kept the card: %s", teamRefusal(reply))
	}
}

// recordForgetErased marks the card erased and keeps the later of its last stamp and the erase
// time: the gate takes the card again only with a record stamped after both
func recordForgetErased(at int64) error {
	path, e := recordStatePath()
	if e != nil {
		return e
	}
	state, e := readBoundedFile(path, 128)
	if e != nil && !os.IsNotExist(e) {
		return e
	}
	if fields := strings.Fields(string(state)); len(fields) > 1 {
		if last, e := strconv.ParseInt(fields[1], 10, 64); e == nil {
			at = max(at, last)
		}
	}
	return atomicWrite(path, []byte("erased "+strconv.FormatInt(at, 10)), 0600)
}

// recordErasable is whether this machine has a card friends may hold that isn't erased yet: its
// picture may be in their binders even if it never went online. A machine that never made a
// device key never made a card.
func recordErasable() (bool, error) {
	if online, e := recordOnline(); e != nil || online {
		return online, e
	}
	dir, e := badgeDataDir()
	if e != nil {
		return false, e
	}
	if _, e = os.Stat(filepath.Join(dir, "device.key")); e != nil {
		if os.IsNotExist(e) {
			return false, nil
		}
		return false, e
	}
	path, e := recordStatePath()
	if e != nil {
		return false, e
	}
	state, e := readBoundedFile(path, 128)
	if os.IsNotExist(e) {
		return true, nil
	}
	if e != nil {
		return false, e
	}
	fields := strings.Fields(string(state))
	return len(fields) == 0 || fields[0] != "erased", nil
}

// badgeErase answers `badge erase`: Settings erases outright; the uninstaller passes --if-any
// so a machine without a card, or with one already erased, skips the network
func badgeErase(args []string) (map[string]bool, error) {
	if len(args) > 1 || (len(args) == 1 && args[0] != "--if-any") {
		return nil, errors.New("badge erase takes only --if-any")
	}
	if len(args) == 1 {
		erasable, e := recordErasable()
		if e != nil || !erasable {
			return map[string]bool{"erased": false}, e
		}
	}
	if e := recordErase(); e != nil {
		return nil, e
	}
	return map[string]bool{"erased": true}, nil
}
