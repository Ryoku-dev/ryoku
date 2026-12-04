package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// asdbctl talks to USB HID devices. Keep it strictly on demand, and serialize
// transactions so a drag cannot race another caller's read or write.
var appleDisplayMu sync.Mutex

var appleDisplayRun = func(ctx context.Context, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, "asdbctl", args...).Output()
}

type appleDisplayArgs struct {
	Serial string `json:"serial"`
	Pct    *int   `json:"pct"`
}

func appleDisplayCommand(args appleDisplayArgs, write bool) (any, error) {
	if len(args.Serial) > 256 || strings.ContainsAny(args.Serial, "\x00\r\n") {
		return nil, fmt.Errorf("invalid display serial")
	}
	if write && (args.Pct == nil || *args.Pct < 0 || *args.Pct > 100) {
		return nil, fmt.Errorf("brightness must be between 0 and 100")
	}
	appleDisplayMu.Lock()
	defer appleDisplayMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	prefix := []string{}
	if args.Serial != "" {
		prefix = append(prefix, "--serial", args.Serial)
	}
	// Refuse an ambiguous result before a write: without a matching serial,
	// asdbctl can otherwise apply a value to more than one display.
	out, err := appleDisplayRun(ctx, append(append([]string{}, prefix...), "get")...)
	if err != nil {
		return nil, fmt.Errorf("read Studio Display brightness: %w", err)
	}
	fields := strings.Fields(string(out))
	if len(fields) != 2 || fields[0] != "brightness" {
		return nil, fmt.Errorf("ambiguous Studio Display brightness response")
	}
	pct, err := strconv.Atoi(fields[1])
	if err != nil || pct < 0 || pct > 100 {
		return nil, fmt.Errorf("invalid Studio Display brightness response")
	}
	if write {
		_, err = appleDisplayRun(ctx, append(append([]string{}, prefix...), "set", strconv.Itoa(*args.Pct))...)
		if err != nil {
			return nil, fmt.Errorf("set Studio Display brightness: %w", err)
		}
		pct = *args.Pct
	}
	return map[string]int{"pct": pct}, nil
}

func (d *daemon) registerAppleDisplayCalls() {
	for _, method := range []struct {
		name  string
		write bool
	}{{"apple-display.get", false}, {"apple-display.set", true}} {
		d.registerCall(method.name, func(raw json.RawMessage) (any, error) {
			var args appleDisplayArgs
			if err := json.Unmarshal(raw, &args); err != nil {
				return nil, err
			}
			return appleDisplayCommand(args, method.write)
		})
	}
}
