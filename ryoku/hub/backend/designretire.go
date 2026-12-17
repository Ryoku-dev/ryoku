package main

// designretire.go: a badge holder takes their own approved team design off their card, and puts
// it back. The approval stays on the gate; the holder's badge device signs which design and which
// way, and the gate stops listing it for that login, so friends' binders draw the card itself
// again. A newer approval of anything replaces the retirement by itself.

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

func designRetirePayload(sha string, at int64, undo bool) ([]byte, error) {
	raw, e := hex.DecodeString(sha)
	if e != nil || len(raw) != 32 || at < 0 {
		return nil, errors.New("invalid design retirement")
	}
	flag := byte(0)
	if undo {
		flag = 1
	}
	return append(binary.BigEndian.AppendUint64(raw, uint64(at)), flag), nil
}

// designRetire asks the gate to stop (or start) drawing this machine's approved design. The
// approval keeps its rank, so a card whose login was given a newer design wears that one again
// without anyone undoing anything.
func designRetire(undo bool) (map[string]any, error) {
	b, held, _, list := ownBadge(true)
	if !held {
		return nil, errors.New("a card design comes with a team badge, and this machine holds none")
	}
	approval, ok := teamApproval(list, b.Login)
	if !ok {
		return nil, fmt.Errorf("%s has no approved card design", b.Login)
	}
	seed, e := badgeDeviceSeed()
	if e != nil {
		return nil, e
	}
	defer clear(seed)
	at := time.Now().Unix()
	for clocked := false; ; clocked = true {
		payload, e := designRetirePayload(approval.SHA, at, undo)
		if e != nil {
			return nil, e
		}
		body, e := json.Marshal(map[string]any{"sha": approval.SHA, "at": at, "badge": b.Code, "undo": undo,
			"sig": base64.StdEncoding.EncodeToString(signDomain(seed, "ryoku-design-retire-v1", payload))})
		if e != nil {
			return nil, e
		}
		reply, e := teamExchange(http.MethodPost, "/v1/designs/retire", "application/json", body, nil, 4096)
		if e != nil {
			return nil, e
		}
		if reply.status == http.StatusOK {
			// this machine's own card follows at once rather than after the cached list expires
			_, _ = teamList(true)
			return map[string]any{"sha": approval.SHA, "retired": !undo}, nil
		}
		// this computer's clock is more than ten minutes off: date the change in the gate's time
		if !clocked && reply.status == http.StatusBadRequest && !reply.date.IsZero() && (reply.date.Unix()-at > 600 || at-reply.date.Unix() > 600) {
			at = reply.date.Unix()
			continue
		}
		return nil, fmt.Errorf("Ryoku's card service refused the design change: %s", teamRefusal(reply))
	}
}
