package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeAudioHelper(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0755); err != nil {
		t.Fatal(err)
	}
	return path
}

func waitAudioSubscribe(t *testing.T, sub audioSubscribe) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- sub.Wait() }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("subscribe child did not exit")
	}
}

func readAudioSubscribeLine(t *testing.T, sub audioSubscribe) {
	t.Helper()
	select {
	case line, open := <-sub.Lines():
		if !open || line != "Event 'change' on server" {
			t.Fatalf("line = %q open=%v", line, open)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no subscribe line")
	}
}

func TestAudioSubscribeDirectKillEndsChild(t *testing.T) {
	dir := t.TempDir()
	writeAudioHelper(t, dir, "pactl", "#!/bin/sh\necho \"Event 'change' on server\"\nexec sleep 30\n")
	t.Setenv("PATH", dir)
	stubNLLookPath(t, map[string]string{})
	sub, err := startAudioSubscribe()
	if err != nil {
		t.Fatal(err)
	}
	readAudioSubscribeLine(t, sub)
	sub.Kill()
	waitAudioSubscribe(t, sub)
}

func TestAudioSubscribeScopedKillEndsChild(t *testing.T) {
	dir := t.TempDir()
	writeAudioHelper(t, dir, "pactl", "#!/bin/sh\necho \"Event 'change' on server\"\nexec sleep 30\n")
	runner := writeAudioHelper(t, dir, "systemd-run", `#!/bin/sh
while [ $# -gt 0 ] && [ "$1" != "--" ]; do shift; done
[ "$1" = "--" ] && shift
"$@" &
pid=$!
trap 'kill -TERM "$pid" 2>/dev/null; wait "$pid"' TERM INT
wait "$pid"
`)
	systemctl := writeAudioHelper(t, dir, "systemctl", "#!/bin/sh\necho running\n")
	t.Setenv("PATH", dir)
	stubNLLookPath(t, map[string]string{"systemd-run": runner, "systemctl": systemctl})
	stubNLProbe(t, fixedNLProbe("running\n", nil))
	sub, err := startAudioSubscribe()
	if err != nil {
		t.Fatal(err)
	}
	readAudioSubscribeLine(t, sub)
	sub.Kill()
	waitAudioSubscribe(t, sub)
}
