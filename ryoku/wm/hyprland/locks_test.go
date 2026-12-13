package main

import (
	"encoding/json"
	"testing"
)

func TestLockKeyboardsKeepsFlagsAndDropsMice(t *testing.T) {
	raw := []byte(`{
		"mice": [{"name": "headset"}],
		"keyboards": [
			{"name": "headset", "main": true, "capsLock": false, "numLock": true},
			{"name": "at-translated-set-2-keyboard", "main": false, "capsLock": false, "numLock": false}
		]
	}`)
	out, err := lockKeyboards(raw)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Keyboards []struct {
			Name     string `json:"name"`
			Main     bool   `json:"main"`
			CapsLock bool   `json:"capsLock"`
			NumLock  bool   `json:"numLock"`
		} `json:"keyboards"`
		Mice []any `json:"mice"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Mice) != 0 {
		t.Fatalf("mice leaked: %v", got.Mice)
	}
	if len(got.Keyboards) != 2 {
		t.Fatalf("keyboards: got %d", len(got.Keyboards))
	}
	if !got.Keyboards[0].Main || !got.Keyboards[0].NumLock {
		t.Fatalf("layout keyboard: %+v", got.Keyboards[0])
	}
	if got.Keyboards[1].Name != "at-translated-set-2-keyboard" || got.Keyboards[1].NumLock {
		t.Fatalf("laptop keyboard: %+v", got.Keyboards[1])
	}
}

func TestLockKeyboardsEmpty(t *testing.T) {
	out, err := lockKeyboards([]byte(`{"keyboards":null}`))
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Keyboards []any `json:"keyboards"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if got.Keyboards == nil || len(got.Keyboards) != 0 {
		t.Fatalf("empty keyboards: %s", out)
	}
}
