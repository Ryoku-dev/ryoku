package main

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestAppleDisplayCommand(t *testing.T) {
	old := appleDisplayRun
	defer func() { appleDisplayRun = old }()
	var calls [][]string
	output := "brightness 37\n"
	appleDisplayRun = func(_ context.Context, args ...string) ([]byte, error) {
		calls = append(calls, append([]string(nil), args...))
		if args[len(args)-1] == "get" {
			return []byte(output), nil
		}
		return nil, nil
	}
	result, err := appleDisplayCommand(appleDisplayArgs{Serial: "screen-1"}, false)
	if err != nil || !reflect.DeepEqual(result, map[string]int{"pct": 37}) {
		t.Fatalf("read = %v, %v", result, err)
	}
	pct := 70
	calls = nil
	result, err = appleDisplayCommand(appleDisplayArgs{Serial: "screen-1", Pct: &pct}, true)
	want := [][]string{{"--serial", "screen-1", "get"}, {"--serial", "screen-1", "set", "70"}}
	if err != nil || !reflect.DeepEqual(result, map[string]int{"pct": 70}) || !reflect.DeepEqual(calls, want) {
		t.Fatalf("write = %v, %v; calls %v", result, err, calls)
	}
	output = "brightness 20\nbrightness 60\n"
	calls = nil
	if _, err := appleDisplayCommand(appleDisplayArgs{Pct: &pct}, true); err == nil || len(calls) != 1 {
		t.Fatalf("ambiguous display write: err %v, calls %v", err, calls)
	}
	calls = nil
	pct = 101
	if _, err := appleDisplayCommand(appleDisplayArgs{Pct: &pct}, true); err == nil || len(calls) != 0 {
		t.Fatalf("invalid value: err %v, calls %v", err, calls)
	}
	appleDisplayRun = func(context.Context, ...string) ([]byte, error) { return nil, errors.New("unavailable") }
	if _, err := appleDisplayCommand(appleDisplayArgs{}, false); err == nil {
		t.Fatal("missing backend accepted")
	}
}
