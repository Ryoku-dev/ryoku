package agentdesktop

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Typed text reaches kitty on stdin, as is: send-text would read "\e" in an
// argument as an escape key.
func TestTerminalOperationsUseTheOptInSocket(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("PATH", dir)
	if err := setTerminalsReadable(true); err != nil || !terminalsReadable() {
		t.Fatalf("on: %v", err)
	}
	if body, _ := os.ReadFile(terminalsConfPath()); !strings.Contains(string(body), "allow_remote_control socket-only") {
		t.Fatalf("conf: %s", body)
	}
	fake := "#!/bin/sh\necho \"$@\" >> " + dir + "/args\n" +
		"case \"$*\" in *send-text*) while IFS= read -r l || [ -n \"$l\" ]; do printf '%s' \"$l\" >> " + dir + "/typed; done ;; " +
		"*' ls') printf '%s' '[{\"tabs\":[{\"windows\":[{\"id\":3,\"title\":\"~/src\",\"is_focused\":true,\"foreground_processes\":[{\"cmdline\":[\"/usr/bin/fish\"]}]}]}]}]' ;; " +
		"*get-text*) printf 'hello\\n\\n' ;; esac\n"
	if err := os.WriteFile(filepath.Join(dir, "kitty"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "kitty-42.sock"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if out, err := listTerminals(ctx, nil); err != nil || out != `[{"id":"42-3","title":"~/src","focused":true,"program":"fish"}]` {
		t.Fatalf("list: %s %v", out, err)
	}
	if out, err := readTerminal(ctx, []string{"42-3"}); err != nil || out != "hello" {
		t.Fatalf("read: %q %v", out, err)
	}
	if _, err := typeInTerminal(ctx, []string{"42-3", `ls \e[A`, "nothing"}); err != nil {
		t.Fatal(err)
	}
	typed, _ := os.ReadFile(filepath.Join(dir, "typed"))
	args, _ := os.ReadFile(filepath.Join(dir, "args"))
	if string(typed) != `ls \e[A` || strings.Contains(string(args), `\e`) || !strings.Contains(string(args), "--to unix:"+dir+"/kitty-42.sock") {
		t.Fatalf("typed %q with args %q", typed, args)
	}
	if _, err := readTerminal(ctx, []string{"7-3"}); err == nil {
		t.Fatal("a window with no socket was read")
	}
	if err := setTerminalsReadable(false); err != nil || terminalsReadable() {
		t.Fatalf("off: %v", err)
	}
}
