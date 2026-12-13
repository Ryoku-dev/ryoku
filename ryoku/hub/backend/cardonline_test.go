package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// Hub and Studio are separate processes. A sync already writing the card must
// finish before the withdrawal or erase becomes the service's final write.
func TestCardGoingOfflineDuringSync(t *testing.T) {
	for _, action := range []string{"withdrawn", "erased"} {
		t.Run(action, func(t *testing.T) {
			setCardMachine(t)
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			started := make(chan struct{})
			release := make(chan struct{})
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPut {
					close(started)
					<-release
				} else if r.Method != http.MethodDelete && !(r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/erase")) {
					t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
				}
				w.Write([]byte(`{}`))
			}))
			defer srv.Close()
			t.Setenv("RYOKU_CARDS_URL", srv.URL)
			if err := recordSetOnline(true); err != nil {
				t.Fatal(err)
			}
			syncDone := make(chan error, 1)
			go func() {
				_, err := recordSync([]string{"--threads", "16"})
				syncDone <- err
			}()
			select {
			case <-started:
			case err := <-syncDone:
				t.Fatalf("sync did not reach the service: %v", err)
			case <-time.After(5 * time.Second):
				close(release)
				t.Fatal("sync did not start")
			}
			stopDone := make(chan error, 1)
			go func() {
				if action == "erased" {
					stopDone <- recordErase()
				} else {
					stopDone <- recordSetOnline(false)
				}
			}()
			select {
			case err := <-stopDone:
				close(release)
				<-syncDone
				t.Fatalf("card was %s before the pending upload finished: %v", action, err)
			case <-time.After(100 * time.Millisecond):
				close(release)
			}
			if err := <-syncDone; err != nil {
				t.Fatal(err)
			}
			if err := <-stopDone; err != nil {
				t.Fatal(err)
			}
			if on, err := recordOnline(); on || err != nil {
				t.Fatalf("local sync still enabled: %v", err)
			}
			path, err := recordStatePath()
			if err != nil {
				t.Fatal(err)
			}
			state, err := os.ReadFile(path)
			if err != nil || !strings.HasPrefix(string(state), action+" ") {
				t.Fatalf("final state %q, wanted %s: %v", state, action, err)
			}
		})
	}
}
