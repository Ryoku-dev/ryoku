package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"image/gif"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestLinkedSceneChatAndLossless(t *testing.T) {
	sender := setCardMachine(t)
	d := codedDesign{kind: 2, name: "Artist", cardID: sender}
	levels, err := encodeEditionLevels(d, [12]byte{0xde, 0xad, 0x33})
	if err != nil {
		t.Fatal(err)
	}
	img := testSceneImage()
	putStickerLevels(img, image.Pt(351, 501), 4, levels)
	signed, err := attachScenePrint(img, levels, testScene())
	if err != nil {
		t.Fatal(err)
	}
	var chat bytes.Buffer
	if err = gif.Encode(&chat, img, nil); err != nil {
		t.Fatal(err)
	}
	preview := filepath.Join(t.TempDir(), "chat.gif")
	if err = os.WriteFile(preview, chat.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	share := saveScenePicture(t, signed)
	out := filepath.Join(t.TempDir(), "shared.png")
	const edition = "dead33000000000000000000"
	card := fmt.Sprintf("%x", sender)
	var response atomic.Value
	var reads atomic.Int32
	var mode atomic.Int32
	type asset struct {
		data    []byte
		headers http.Header
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/scenes/"+card+"/"+edition {
			http.NotFound(w, r)
			return
		}
		switch r.Method {
		case "PUT":
			if mode.Load() == 1 {
				w.WriteHeader(403)
				return
			}
			raw, e := io.ReadAll(r.Body)
			if e != nil {
				t.Error(e)
			}
			if r.Header.Get("Content-Type") != "application/octet-stream" || !bytes.HasPrefix(raw, []byte("\x89PNG")) {
				t.Error("not an opaque PNG upload")
			}
			response.Store(asset{raw, r.Header.Clone()})
			json.NewEncoder(w).Encode(map[string]string{"id": card, "edition": edition, "sha": fmt.Sprintf("%x", sha256.Sum256(raw))})
		case "GET":
			reads.Add(1)
			saved := response.Load().(asset)
			for _, h := range []string{"X-Ryoku-Device", "X-Ryoku-Time", "X-Ryoku-Signature"} {
				w.Header().Set(h, saved.headers.Get(h))
			}
			switch mode.Load() {
			case 2:
				w.WriteHeader(http.StatusNotFound)
				return
			case 3:
				w.Header().Set("X-Ryoku-Signature", "invalid")
			case 4:
				w.Write(append([]byte{0}, saved.data...))
				return
			}
			w.Write(saved.data)
		default:
			t.Error("unexpected method")
		}
	}))
	defer server.Close()
	t.Setenv("RYOKU_CARDS_URL", server.URL)
	mode.Store(1)
	if err = runProfile([]string{"card", "--linked", share, out}); err == nil || !strings.Contains(err.Error(), "scene upload requires") {
		t.Fatalf("unexpected refusal: %v", err)
	}
	if _, err = os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("published a broken link")
	}
	mode.Store(0)
	if err = runProfile([]string{"card", "--linked", share, out}); err != nil {
		t.Fatal(err)
	}
	for i, tc := range []struct {
		name, path string
		mode       int32
		play       bool
		requests   int32
	}{
		{"offline original", out, 2, true, 0}, {"received GIF", preview, 0, true, 1}, {"missing", preview, 2, false, 1},
		{"bad signature", preview, 3, false, 1}, {"wrong bytes", preview, 4, false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setCardMachine(t)
			t.Setenv("RYOKU_CARDS_URL", server.URL)
			reads.Store(0)
			mode.Store(tc.mode)
			entry, e := addCard(tc.path)
			if e != nil || entry.ID != card || entry.PrintRev == "" || (entry.Scene != nil) != tc.play || entry.Signed || entry.Verified || entry.Publication != "" || reads.Load() != tc.requests {
				t.Fatalf("case %d: %v, played %v, reads %d", i, e, entry.Scene != nil, reads.Load())
			}
			if tc.play && entry.Scene.Preset != "pond" {
				t.Fatal("wrong edition")
			}
			if entry.LinkUnavailable == tc.play {
				t.Fatal("only a failed linked lookup should offer to retry")
			}
			if list, e := storedCards(); e != nil || len(list) != 1 || (list[0].Scene != nil) != tc.play || reads.Load() != tc.requests {
				t.Fatal("local reread changed edition", e)
			}
		})
	}
}
