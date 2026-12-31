package main

import (
	"os"
	"strings"
	"testing"
)

func TestWorkspaceHomes(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	reloads := 0
	oldReload, oldOutputs := reloadCompositor, homeOutputs
	t.Cleanup(func() { reloadCompositor, homeOutputs = oldReload, oldOutputs })
	reloadCompositor = func(*daemon) { reloads++ }
	homeOutputs = func(*daemon) ([]string, error) { return []string{"DP-1"}, nil }

	d := &daemon{shellIndex: &shellIndex{}}
	set := func(json string) string { return d.subshellCommand(strings.Fields("homes set " + json)) }
	good := `[{"appid":"org.demo.Chat","workspace":3,"output":"DP-1"},{"appid":"demo","workspace":1}]`
	if reply := set(good); !strings.HasPrefix(reply, "err") {
		t.Fatalf("Ryoku's own desktop set homes: %s", reply)
	}
	d.shellIndex = &shellIndex{Subshell: "demo"}
	for _, bad := range []string{
		`[]`, `{}`,
		`[{"appid":"a\"})os.execute(\"x","workspace":1}]`,
		`[{"appid":"a","workspace":11}]`,
		`[{"appid":"a","workspace":1,"output":"HDMI-9"}]`,
		"[" + strings.Repeat(`{"appid":"a","workspace":1},`, homesLimit) + `{"appid":"a","workspace":1}]`,
	} {
		if reply := set(bad); !strings.HasPrefix(reply, "err") {
			t.Fatalf("%.60s: %s", bad, reply)
		}
	}
	if reply := set(good); reply != "ok" {
		t.Fatal(reply)
	}
	body, err := os.ReadFile(subshellHomesPath())
	if err != nil {
		t.Fatal(err)
	}
	want := `-- demo
hl.window_rule({ name = "subshell-home-org.demo.Chat", match = { class = "^org\\.demo\\.Chat$" }, workspace = "3 silent", monitor = "DP-1 silent" })
hl.window_rule({ name = "subshell-home-demo", match = { class = "^demo$" }, workspace = "1 silent" })
`
	if string(body) != want {
		t.Fatalf("rules:\n%s", body)
	}
	set(good)
	d.dropHomes("demo")
	if reloads != 1 {
		t.Fatalf("reloads = %d: the same homes or the same subshell must not reload", reloads)
	}
	d.dropHomes("")
	if _, err := os.Stat(subshellHomesPath()); !os.IsNotExist(err) || reloads != 2 {
		t.Fatalf("homes outlived their subshell (reloads %d, %v)", reloads, err)
	}
}
