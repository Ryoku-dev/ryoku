package store

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestOwnedReadOnlyPathCountsAsControlled(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "locked")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(dir, "tool")
	if err := os.WriteFile(program, []byte("#!/bin/sh\n"), 0o555); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	for _, p := range []string{dir, program} {
		if !controlled(p) {
			t.Errorf("%s is the user's own but read-only, and was not counted as the user's", filepath.Base(p))
		}
	}
}

func TestLinksInTheMiddleOfAPathAreChecked(t *testing.T) {
	env := "/usr/bin/env"
	if controlled("/usr") || controlled("/usr/bin") || controlled(env) {
		t.Skip("this machine lets the user change /usr/bin")
	}
	if got, err := userControlled(env); err != nil || got {
		t.Fatalf("a system program counts as the user's: %v %v", got, err)
	}
	// /proc/self/root is a link in a directory the user owns, though no part
	// of the path is writable and the file it leads to is root's
	via := "/proc/self/root" + env
	if got, err := userControlled(via); err != nil || !got {
		t.Fatalf("a path through a link the user owns does not count as the user's: %v %v", got, err)
	}
	pinned, sum, err := pinProgram(via)
	if err != nil || !pinned || sum == "" {
		t.Fatalf("a program reached through the user's link was not pinned: %v %v", pinned, err)
	}
}

func TestPutKeepsAnExistingPin(t *testing.T) {
	_, v, _ := newStore(t)
	program := filepath.Join(t.TempDir(), "tool")
	first := []byte("#!/bin/sh\necho first\n")
	if err := os.WriteFile(program, first, 0o755); err != nil {
		t.Fatal(err)
	}
	firstSum := sha256.Sum256(first)
	bindings := []Binding{{Kind: BindProgram, Program: program, Mode: ModeAllow}}
	item := mustPut(t, v, ItemInput{Kind: KindKey, Name: new("TOOL_KEY"), Value: []byte("v"), Bindings: &bindings})
	if !item.Bindings[0].Pinned || item.Bindings[0].SHA256 != hex.EncodeToString(firstSum[:]) {
		t.Fatalf("first pin %+v", item.Bindings[0])
	}
	second := []byte("#!/bin/sh\necho tampered\n")
	if err := os.WriteFile(program, second, 0o755); err != nil {
		t.Fatal(err)
	}
	// the user saves the item for another reason; the binding comes back as listed
	again := mustPut(t, v, ItemInput{ID: item.ID, Kind: KindKey, Bindings: &item.Bindings})
	if again.Bindings[0].SHA256 != item.Bindings[0].SHA256 {
		t.Fatal("a save adopted a changed program as the new pin")
	}
	f, err := os.Open(program)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := CheckPin(again.Bindings[0], f); !errors.Is(err, ErrPinMismatch) {
		t.Fatalf("a changed program passed its pin: %v", err)
	}
	repin := cloneBindings(again.Bindings)
	repin[0].Repin = true
	renewed := mustPut(t, v, ItemInput{ID: item.ID, Kind: KindKey, Bindings: &repin})
	secondSum := sha256.Sum256(second)
	if renewed.Bindings[0].SHA256 != hex.EncodeToString(secondSum[:]) || renewed.Bindings[0].Repin {
		t.Fatalf("repin %+v", renewed.Bindings[0])
	}
	if err := CheckPin(renewed.Bindings[0], f); err != nil {
		t.Fatalf("the re-pinned program fails its pin: %v", err)
	}
	if offset, _ := f.Seek(0, 1); offset != 0 {
		t.Fatalf("CheckPin moved the file offset to %d", offset)
	}
}
