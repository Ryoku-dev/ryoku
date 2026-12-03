package main

import (
	"context"
	"encoding/json"
	"testing"
)

func TestOniReplacementText(t *testing.T) {
	target := &oniReplaceTarget{original: "前 café 後", start: 2, end: 6, selected: true}
	got, err := oniReplacementText(target, "前 café 後", "tea", 2, 6, true)
	if err != nil || got != "前 tea 後" {
		t.Fatalf("unicode selection: %q %v", got, err)
	}
	for _, tc := range []struct {
		original, text string
		start, end     int32
		selected       bool
	}{
		{"前 altered 後", "tea", 2, 6, true},
		{"前 café 後", "tea", 3, 6, true},
		{"前 café 後", "tea", 2, 6, false},
		{"前 café 後", "a\nb", 2, 6, true},
		{"前 café 後", "", 2, 6, true},
	} {
		if _, err := oniReplacementText(target, tc.original, tc.text, tc.start, tc.end, tc.selected); err == nil {
			t.Fatalf("accepted unsafe change: %#v", tc)
		}
	}
	whole := &oniReplaceTarget{original: "draft", start: 0, end: 5}
	if got, err := oniReplacementText(whole, "draft", "new", 0, 0, false); err != nil || got != "new" {
		t.Fatalf("whole field: %q %v", got, err)
	}
	multi := &oniReplaceTarget{original: "first\nsecond", start: 6, end: 12, selected: true, multiline: true}
	if got, err := oniReplacementText(multi, "first\nsecond", "new\nlines", 6, 12, true); err != nil || got != "first\nnew\nlines" {
		t.Fatalf("multiline selection: %q %v", got, err)
	}
}

func TestOniContinuationText(t *testing.T) {
	for _, tc := range []struct {
		original     string
		start, end   int32
		continuation string
		want         string
	}{
		{"前 café 後", 2, 6, "tastes good", "café tastes good"},
		{"draft ", 0, 6, "next", "draft next"},
		{"draft", 0, 5, "\nnext", "draft\nnext"},
	} {
		target := &oniReplaceTarget{original: tc.original, start: tc.start, end: tc.end}
		got, err := oniContinuationText(target, tc.continuation)
		if err != nil || got != tc.want {
			t.Fatalf("continuation: got %q, %v; want %q", got, err, tc.want)
		}
	}
}

func TestOniEditableState(t *testing.T) {
	focusedEditable := uint32(1<<7 | 1<<12)
	for _, tc := range []struct {
		role  uint32
		state uint32
		want  bool
	}{
		{79, focusedEditable | 1<<17, true},
		{61, focusedEditable | 1<<26, true},
		{61, focusedEditable | 1<<17, false},
		{40, focusedEditable | 1<<26, false},
		{79, 1<<7 | 1<<17, false},
		{79, focusedEditable | 1<<17 | 1<<26, false},
	} {
		if got := oniEditableState(tc.role, []uint32{tc.state}); got != tc.want {
			t.Fatalf("role %d state %d: got %v want %v", tc.role, tc.state, got, tc.want)
		}
	}
}

func TestOniReplacementRefusesUnverifiedTarget(t *testing.T) {
	if err := oniApplyReplacement(context.Background(), nil, "text"); err == nil {
		t.Fatal("accepted missing target")
	}
	d := &daemon{oni: &oniService{enabled: true, run: oniRunBackend}}
	d.startOni()
	if _, err := d.callHandler("oni.replace")(json.RawMessage(`{"target":1,"text":"replacement"}`)); err == nil {
		t.Fatal("accepted unverified target")
	}
}
