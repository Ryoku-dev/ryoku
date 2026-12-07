package browser

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ryoku/oni/wire"
)

// A bot's verbs run in a browser with the bot's own profile, logins and
// downloads, kept under bots/<id>; a verb of another profile starts the
// browser again with that one, and forgetting a bot removes its profile.
func TestEachBotHasItsOwnProfile(t *testing.T) {
	f := newFixture(t, time.Hour)
	night := f.req("s", Command{Verb: VerbFill, Ref: "@e2", Text: "hi"})
	night.Profile = "night"
	if _, err := f.m.Run(context.Background(), night); err != nil {
		t.Fatal(err)
	}
	lay := f.m.layFor("night")
	if lay.dir != filepath.Join(f.dir, "data", "browser", "bots", "night") {
		t.Fatalf("the bot's folder is %s", lay.dir)
	}
	b, err := os.ReadFile(filepath.Join(lay.dir, "chrome-argv.log"))
	if err != nil {
		t.Fatal(err)
	}
	if args := strings.Split(string(b), "\x00"); !slices.Contains(args, "--user-data-dir="+lay.profile()) {
		t.Fatalf("browser args %q", args)
	}
	agent, err := os.ReadFile(filepath.Join(lay.home(), "argv.log"))
	if err != nil || !strings.Contains(string(agent), lay.config()) || !strings.Contains(string(agent), lay.downloads()) {
		t.Fatalf("agent-browser of the bot: %q, %v", agent, err)
	}
	if _, err := os.Stat(filepath.Join(f.m.lay.dir, "chrome-argv.log")); err == nil {
		t.Fatal("the bot's verb used Oni's own profile")
	}

	if _, err := f.m.Run(context.Background(), f.req("s", Command{Verb: VerbFill, Ref: "@e2", Text: "hi"})); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(f.m.lay.dir, "chrome-argv.log")); err != nil || !strings.Contains(string(b), "--user-data-dir="+f.m.lay.profile()) {
		t.Fatalf("Oni's own profile after a bot's: %q, %v", b, err)
	}
	f.m.mu.Lock()
	profile := f.m.cur.profile
	f.m.mu.Unlock()
	if profile != "" {
		t.Fatalf("running profile %q", profile)
	}

	bad := f.req("s", Command{Verb: VerbFill, Ref: "@e2", Text: "hi"})
	bad.Profile = "../night"
	if _, err := f.m.Run(context.Background(), bad); wire.CodeOf(err) != wire.CodeInvalid {
		t.Fatalf("a profile outside bots/ = %v", err)
	}
	f.m.Forget("night")
	if _, err := os.Stat(lay.dir); !os.IsNotExist(err) {
		t.Fatalf("the forgotten bot's profile: %v", err)
	}
	if !f.m.Running() {
		t.Fatal("forgetting another bot stopped Oni's browser")
	}
	f.m.Forget("..")
	if _, err := os.Stat(f.m.lay.dir); err != nil {
		t.Fatalf("Oni's own folder: %v", err)
	}
}
