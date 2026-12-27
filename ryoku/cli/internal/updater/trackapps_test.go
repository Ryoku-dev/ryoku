package updater

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ryoku-cli/internal/apprelease"
	"ryoku-cli/internal/findings"
	"ryoku-cli/internal/sys"
)

// trackBox is a pacman box in a directory: db/<name> holds an installed
// version, list what the box knows of [ryoku], server what [ryoku] has now.
func trackBox(t *testing.T, installed, list, server map[string]string) (dir string, versions func() map[string]string) {
	t.Helper()
	dir = isolateHome(t)
	packagedConf(t, "testing")
	write := func(sub string, set map[string]string) {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
		for name, version := range set {
			if err := os.WriteFile(filepath.Join(dir, sub, name), []byte(version+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	write("db", installed)
	write("list", list)
	write("server", server)
	write("bin", nil)
	pacman := `#!/bin/bash
cd "` + dir + `" || exit 9
echo "$*" >>calls
case $1 in
-Q) [[ -f db/$2 ]] || exit 1; echo "$2 $(<db/$2)" ;;
-Qu) for f in db/*; do n=${f#db/}; [[ ! -f list/$n || $(<$f) == $(<list/$n) ]] || echo "$n $(<$f) -> $(<list/$n)"; done; echo "linux 7.1-1 -> 7.2-1" ;;
-Sl) for f in list/*; do echo "ryoku ${f#list/} $(<$f)"; done ;;
-Sy*) [[ ! -e db.lck && ! -e offline && ! -e dead ]] || exit 1; rm -f list/*; cp server/* list/ ;;
--config) [[ ! -e db.lck && ! -e offline && $(<$2) != *dead* ]] || exit 1; rm -f list/*; cp server/* list/ ;;
-S) [[ ! -e broken ]] || { echo "error: failed to commit transaction (conflicting files)"; exit 1; }; for a; do [[ $a != ryoku/* ]] || cp "list/${a#ryoku/}" "db/${a#ryoku/}" || exit 1; done ;;
esac
`
	for name, body := range map[string]string{
		"pacman": pacman, "pacman-conf": "#!/bin/sh\nprintf '[options]\\n[dead]\\n[ryoku]\\n'\n", "sudo": "#!/bin/sh\nexec \"$@\"\n",
		"ryoku-host": "#!/bin/sh\nexec pacman -Sy\n",
		"yay":        "#!/bin/sh\n", "flatpak": "#!/bin/sh\n", // never this PC's own
		"vercmp": "#!/bin/bash\n[[ $1 == \"$2\" ]] && echo 0 && exit\n[[ $(printf '%s\\n' \"$1\" \"$2\" | sort -V | tail -1) == \"$1\" ]] && echo 1 || echo -1\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, "bin", name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", filepath.Join(dir, "bin")+":/usr/bin:/bin")
	oldT, oldP, oldH := upgradeRyotunesRelease, upgradeRyoportRelease, upgradeHikariRelease
	t.Cleanup(func() { upgradeRyotunesRelease, upgradeRyoportRelease, upgradeHikariRelease = oldT, oldP, oldH })
	quiet := func(context.Context) (apprelease.Status, error) { return apprelease.Status{}, nil }
	upgradeRyotunesRelease, upgradeRyoportRelease, upgradeHikariRelease = quiet, quiet, quiet
	return dir, func() map[string]string {
		out := map[string]string{}
		files, _ := os.ReadDir(filepath.Join(dir, "db"))
		for _, f := range files {
			body, _ := os.ReadFile(filepath.Join(dir, "db", f.Name()))
			out[f.Name()] = strings.TrimSpace(string(body))
		}
		return out
	}
}

// The state `ryoku track unstable` left behind: [ryoku] points at testing, the
// list is still the old one, and Ryofiles and Ryoni never move.
func TestUpdateAppsMovesWhatTheSourceBuildDoesNotLay(t *testing.T) {
	chooseApps(t, `{"prowl": "off"}`)
	old := map[string]string{
		"ryofiles": "0.36.1.r231-1", "ryoni": "0.5.25-1", "ryomanager": "0.6.31-1", "ryotunes": "1:2.13.59-1",
		"prowl-engine": "0.19.3-1", "ryoku-desktop": "1:2.1.0.r8547-5", "ryoku-shell": "1:2.1.0.r8547-1",
	}
	dir, versions := trackBox(t, old, old, map[string]string{
		"ryofiles": "0.36.1.r312-1", "ryoni": "0.7.2-1", "ryomanager": "0.6.30-1", "ryotunes": "1:2.13.61-1", "hikari": "0.10.4-1",
		"prowl-engine": "0.20.0-1", "ryoku-desktop": "1:2.1.1.r8606-5", "ryoku-shell": "1:2.1.1.r8606-1",
	})
	said := captureUpdaterOutput(t, UpdateApps)
	got := versions()
	for name, want := range map[string]string{
		"ryofiles": "0.36.1.r312-1", "ryoni": "0.7.2-1",
		"ryomanager":    old["ryomanager"],    // newer here
		"ryotunes":      old["ryotunes"],      // its release lane moves it
		"prowl-engine":  old["prowl-engine"],  // turned off
		"ryoku-desktop": old["ryoku-desktop"], // the checkout is the desktop
		"ryoku-shell":   old["ryoku-shell"],
		"hikari":        "", // absent stays absent
	} {
		if got[name] != want {
			t.Errorf("%s = %q, want %q", name, got[name], want)
		}
	}
	for _, want := range []string{"Ryofiles (experimental) updated to 0.36.1.r312-1", "Ryoni updated to 0.7.2-1", "RyoManager stays at 0.6.31-1; this track has the older 0.6.30-1"} {
		if !strings.Contains(said, want) {
			t.Errorf("the run does not say %q:\n%s", want, said)
		}
	}

	// A second run has nothing to install.
	calls, _ := os.ReadFile(filepath.Join(dir, "calls"))
	UpdateApps()
	again, _ := os.ReadFile(filepath.Join(dir, "calls"))
	if strings.Contains(string(again[len(calls):]), "-S --needed") {
		t.Errorf("a second run installed again:\n%s", again[len(calls):])
	}
}

// The whole update on a source box: it tells deploy.sh to leave the apps to it,
// moves them itself, and counts neither them nor the desktop as waiting.
func TestUpdateOnASourceBoxMovesTheApps(t *testing.T) {
	private := os.Getenv("PATH")
	chooseApps(t, `{}`)
	dir, versions := trackBox(t,
		map[string]string{"ryofiles": "1-1", "ryoku-desktop": "1-1"}, map[string]string{"ryofiles": "1-1", "ryoku-desktop": "1-1"},
		map[string]string{"ryofiles": "2-1", "ryoku-desktop": "2-1"})
	t.Setenv("PATH", filepath.Join(dir, "bin")+":"+private)
	origin, work := filepath.Join(dir, "origin.git"), filepath.Join(dir, "work")
	mustGit(t, "", "init", "--bare", "-b", "main", origin)
	mustGit(t, "", "clone", origin, work)
	deploy, doctor := filepath.Join(work, "ryoku", "shell", "deploy.sh"), filepath.Join(dir, ".local", "bin", "ryoku")
	writeFile(t, deploy, "#!/bin/sh\necho \"$RYOKU_UPDATE_APPS\" >"+dir+"/told\n")
	writeFile(t, doctor, "#!/bin/sh\n")
	for _, script := range []string{deploy, doctor} {
		if err := os.Chmod(script, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mustGit(t, work, "add", "-A")
	mustGit(t, work, "commit", "-m", "seed with deploy stub")
	mustGit(t, work, "push", "origin", "main")
	t.Setenv("RYOKU_REPO", work)
	t.Setenv("RYOKU_CHANNEL", "main")
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv(appsUpdatedEnv, "")
	t.Setenv("RYOKU_UPDATE_PROGRESS", "")

	var err error
	said := captureUpdaterOutput(t, func() { err = Update([]string{"--force", "--verbose"}) })
	if err != nil {
		t.Fatalf("Update: %v\n%s", err, said)
	}
	if got := versions(); got["ryofiles"] != "2-1" || got["ryoku-desktop"] != "1-1" {
		t.Errorf("after the update: %v\n%s", got, said)
	}
	if told, _ := os.ReadFile(filepath.Join(dir, "told")); string(told) != "1\n" {
		t.Errorf("deploy.sh was told %q and moves the apps as well", told)
	}
	if !strings.Contains(said, "1 system package(s) waiting") {
		t.Errorf("only linux waits; said:\n%s", said)
	}
}

// A repository signed with a key this box does not know ends the update with the
// sentence that names it, and nothing after the stop runs. Both lanes hold a
// stop: the source checkout syncs for itself, the packaged one through
// ryoku-host, which over sudo leaves only an exit code and its own output. The
// apps step has no stop of its own, so it says the sentence and leaves them be.
func TestUnknownKeyStopsBothUpdateLanes(t *testing.T) {
	const other = "http://127.0.0.1:8001/other"
	for _, tc := range []struct {
		name     string
		checkout bool
		inLane   bool
	}{
		{"source checkout", true, true},
		{"packaged", false, true},
		{"apps step", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			private := os.Getenv("PATH")
			chooseApps(t, `{}`)
			old := map[string]string{"ryofiles": "1-1", "ryoku-desktop": "1-1"}
			dir, versions := trackBox(t, old, old, map[string]string{"ryofiles": "2-1", "ryoku-desktop": "2-1"})
			// A stop leaves the run state up for the Hub, as a real one does; this
			// process goes on to other tests.
			t.Cleanup(progress.idle)
			// XBPS's own output for a key this box does not have, given no
			// input: it names the repository on stdout and asks the question on
			// stderr. \140 and \047 keep a backquote and a quote out of the shell's
			// own quoting, where a backquote would run a command.
			const record = `printf '[*] Updating repository \140http://127.0.0.1:8001/new/x86_64-repodata\047 ...\n'
printf '[*] Updating repository \140%s/x86_64-repodata\047 ...\n' "$OTHER"
printf 'x86_64-repodata: [1010B 100%%] 161MB/s ETA: 00m00s\n'
printf 'x86_64-repodata: 1010B [avg rate: 161MB/s]\n'
printf '[*] Updating repository \140https://repo-default.voidlinux.org/current/x86_64-repodata\047 ...\n'
printf '\140%s\047 repository has been RSA signed by "third-b"\n' "$OTHER"
printf 'Fingerprint: c0:71:4f:d3:e8:bb:15:82:76:d9:bf:8c:be:d5:db:fe\n'
printf 'Do you want to import this public key? [Y/n] ERROR: Failed to import pubkey from %s: Resource temporarily unavailable\n' "$OTHER" >&2
`
			host := "#!/bin/sh\ncase \"$*\" in\n*repo\\ sync*)\n" + record + "\texit 6\n\t;;\nesac\nexec pacman -Sy\n"
			writeFile(t, filepath.Join(dir, "bin", "ryoku-host"), host)
			if err := os.Chmod(filepath.Join(dir, "bin", "ryoku-host"), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", filepath.Join(dir, "bin")+":"+private)
			t.Setenv("OTHER", other)
			args := []string{"--force", "--verbose", "--system"}
			if !tc.inLane {
				// No --system: the lane's own sync is skipped, and the apps step
				// refreshes through the host running in this process, which asks
				// xbps-install directly and finds the file to remove in its own dir.
				args = []string{"--force", "--verbose"}
				xbps := filepath.Join(dir, "xbps.d")
				if err := os.MkdirAll(xbps, 0o755); err != nil {
					t.Fatal(err)
				}
				writeFile(t, filepath.Join(xbps, "99-other.conf"), "repository="+other+"\n")
				install := "#!/bin/sh\n" + record + "exit 1\n"
				writeFile(t, filepath.Join(dir, "bin", "xbps-install"), install)
				if err := os.Chmod(filepath.Join(dir, "bin", "xbps-install"), 0o755); err != nil {
					t.Fatal(err)
				}
				t.Setenv("RYOKU_HOST_PKGMGR", "xbps")
				t.Setenv("RYOKU_XBPS_CONFIG_DIR", xbps)
			}
			if tc.checkout {
				origin, work := filepath.Join(dir, "origin.git"), filepath.Join(dir, "work")
				mustGit(t, "", "init", "--bare", "-b", "main", origin)
				mustGit(t, "", "clone", origin, work)
				deploy := filepath.Join(work, "ryoku", "shell", "deploy.sh")
				writeFile(t, deploy, "#!/bin/sh\necho \"$RYOKU_UPDATE_APPS\" >"+dir+"/told\n")
				if err := os.Chmod(deploy, 0o755); err != nil {
					t.Fatal(err)
				}
				mustGit(t, work, "add", "-A")
				mustGit(t, work, "commit", "-m", "seed with deploy stub")
				mustGit(t, work, "push", "origin", "main")
				t.Setenv("RYOKU_REPO", work)
				t.Setenv("RYOKU_CHANNEL", "main")
			}
			t.Setenv("XDG_RUNTIME_DIR", dir)
			t.Setenv(appsUpdatedEnv, "")
			t.Setenv("RYOKU_UPDATE_PROGRESS", "")
			var err error
			said := captureUpdaterOutput(t, func() { err = Update(args) })
			want := "The package repository " + other + " has a new signing key, so this stopped. Run sudo xbps-install -S to see the key's fingerprint, and type y only if the repository publishes the same one."
			if tc.inLane {
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("Update returned %v, want the sentence:\n%s\nrun said:\n%s", err, want, said)
				}
				if told, err := os.Stat(filepath.Join(dir, "told")); err == nil {
					t.Errorf("deploy.sh ran after the stop: %v", told)
				}
			} else if !strings.Contains(said, want) {
				t.Fatalf("the run did not say the sentence:\n%s", said)
			}
			if got := versions(); got["ryofiles"] != "1-1" || got["ryoku-desktop"] != "1-1" {
				t.Errorf("packages moved after the stop: %v", got)
			}
			if calls, _ := os.ReadFile(filepath.Join(dir, "calls")); strings.Contains(string(calls), "-S ") {
				t.Errorf("a transaction ran after the stop:\n%s", calls)
			}
		})
	}
}

// After an update the list is fresh and the desktop's packages trail the
// checkout, but only what the distribution has is said to wait for it.
func TestTheDesktopsPackagesAreNotSaidToWait(t *testing.T) {
	chooseApps(t, `{"prowl": "off"}`)
	trackBox(t,
		map[string]string{"ryoku-desktop": "1-1", "ryoku-shell": "1-1", "ryofiles": "2-1", "prowl-engine": "1-1"},
		map[string]string{"ryoku-desktop": "2-1", "ryoku-shell": "2-1", "ryofiles": "2-1", "prowl-engine": "2-1"}, nil)
	if said := captureUpdaterOutput(t, reportSourceBoxLane); !strings.Contains(said, "1 system package(s) waiting") {
		t.Errorf("only linux waits; said:\n%s", said)
	}
}

func TestOneAppThatFailsKeepsNoOtherBack(t *testing.T) {
	chooseApps(t, `{}`)
	old := map[string]string{"ryofiles": "1-1", "ryoni": "1-1"}
	dir, versions := trackBox(t, old, old, map[string]string{"ryofiles": "2-1", "ryoni": "2-1"})
	if err := os.Chmod(filepath.Join(dir, "db", "ryoni"), 0o444); err != nil { // the box cannot write it
		t.Fatal(err)
	}
	said := captureUpdaterOutput(t, UpdateApps)
	if got := versions(); got["ryofiles"] != "2-1" || got["ryoni"] != "1-1" || !strings.Contains(said, "Ryoni: stays at 1-1, 2-1 could not be installed") {
		t.Fatalf("versions %v; said:\n%s", got, said)
	}
}

func TestUpdateAppsOfflineInstallsNothing(t *testing.T) {
	chooseApps(t, `{}`)
	dir, versions := trackBox(t, map[string]string{"ryofiles": "1-1"}, map[string]string{"ryofiles": "2-1"}, map[string]string{"ryofiles": "2-1"})
	if err := os.WriteFile(filepath.Join(dir, "offline"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	said := captureUpdaterOutput(t, UpdateApps)
	want := "Ryofiles (experimental): stays at 1-1, the package list could not be refreshed"
	if got := versions()["ryofiles"]; got != "1-1" || !strings.Contains(said, want) || strings.Contains(said, "Ryoni") {
		t.Fatalf("ryofiles = %q from an old list; said:\n%s", got, said)
	}
	// It is still said when the run is over, there and in the Settings window.
	if got := openIssues(nowMs()); len(got) != 1 || got[0].Name != "Ryofiles (experimental)" || !strings.Contains(got[0].Detail, "stays at 1-1") {
		t.Errorf("left open: %v", got)
	}
	if err := os.Remove(filepath.Join(dir, "offline")); err != nil {
		t.Fatal(err)
	}
	UpdateApps()
	if got := openIssues(nowMs()); got != nil {
		t.Errorf("said again after a run that moved it: %v", got)
	}
}

// An update that was killed leaves the lock behind. The next one takes it away
// itself instead of leaving the apps for the one after.
func TestALockLeftBehindKeepsNoAppBack(t *testing.T) {
	chooseApps(t, `{}`)
	dir, versions := trackBox(t, map[string]string{"ryofiles": "1-1"}, map[string]string{"ryofiles": "1-1"}, map[string]string{"ryofiles": "2-1"})
	pacmanBox(t, dir, false)
	if said := captureUpdaterOutput(t, UpdateApps); versions()["ryofiles"] != "2-1" {
		t.Fatalf("ryofiles stayed at %s; said:\n%s", versions()["ryofiles"], said)
	}
}

const packagekitBusy = "The package system is in use by packagekitd. Wait until it is done, or restart the PC, then update again."

// pacmanBox gives the box a lock and a process table with one program in it,
// which has the lock open or not.
func pacmanBox(t *testing.T, dir string, atWork bool) {
	t.Helper()
	oldLock, oldProc := sys.PacmanLock, sys.ProcDir
	t.Cleanup(func() { sys.PacmanLock, sys.ProcDir = oldLock, oldProc })
	sys.PacmanLock, sys.ProcDir = filepath.Join(dir, "db.lck"), filepath.Join(dir, "proc")
	writeFile(t, sys.PacmanLock, "")
	writeFile(t, filepath.Join(sys.ProcDir, "7", "comm"), "packagekitd\n")
	if err := os.MkdirAll(filepath.Join(sys.ProcDir, "7", "fd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if atWork {
		if err := os.Symlink(sys.PacmanLock, filepath.Join(sys.ProcDir, "7", "fd", "5")); err != nil {
			t.Fatal(err)
		}
	}
}

func TestALockAProgramHoldsIsLeftAndSaid(t *testing.T) {
	chooseApps(t, `{}`)
	old := map[string]string{"ryofiles": "1-1"}
	dir, versions := trackBox(t, old, old, map[string]string{"ryofiles": "2-1"})
	pacmanBox(t, dir, true)
	said := captureUpdaterOutput(t, UpdateApps)
	if versions()["ryofiles"] != "1-1" || !sys.Exists(sys.PacmanLock) || !strings.Contains(said, "Ryofiles (experimental): stays at 1-1, "+packagekitBusy) {
		t.Fatalf("ryofiles %s; said:\n%s", versions()["ryofiles"], said)
	}
}

// The update of a packaged box stops there, before it changed anything, and
// that sentence is all Settings gets: no word of deleting the lock.
func TestAnUpdateStopsAtAHeldLockAndSaysWhatToDo(t *testing.T) {
	chooseApps(t, `{}`)
	old := map[string]string{"ryoku-desktop": "1-1"}
	dir, versions := trackBox(t, old, old, map[string]string{"ryoku-desktop": "2-1"})
	pacmanBox(t, dir, true)
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("RYOKU_UPDATE_PROGRESS", "")
	t.Cleanup(func() { progress, con = &publisher{}, nil })
	var err error
	captureUpdaterOutput(t, func() { err = Update([]string{"--force", "--verbose"}) })
	if err == nil || err.Error() != packagekitBusy || progress.errMsg != packagekitBusy {
		t.Errorf("the update ends with %v, Settings gets %q", err, progress.errMsg)
	}
	if calls, _ := os.ReadFile(filepath.Join(dir, "calls")); strings.Contains(string(calls), "-S") || versions()["ryoku-desktop"] != "1-1" {
		t.Errorf("pacman was asked all the same:\n%s", calls)
	}
}

// One that begins in the middle of the update. pacman says it in the language
// of the PC, so its words are not read.
func TestAProgramThatTakesTheLockMeanwhileIsNamed(t *testing.T) {
	dir, _ := trackBox(t, nil, nil, nil)
	pacmanBox(t, dir, true)
	_, err := runUpgradeCollecting("test", []string{"sh", "-c", "echo 'fout: kan database niet vergrendelen'; exit 1"})
	if err == nil || err.Error() != packagekitBusy {
		t.Errorf("a failed transaction says %v", err)
	}
	if _, err := moveRyokuSetToChannel(); err == nil || err.Error() != packagekitBusy {
		t.Errorf("a channel move says %v", err)
	}
	if _, err := runUpgradeCollecting("test", []string{"sh", "-c", "exit 0"}); err != nil {
		t.Errorf("one that worked says %v", err)
	}
}

// Arch takes three apps from GitHub; one that stays old is named like the rest.
func TestAnAppFromGitHubThatStaysOldIsNamed(t *testing.T) {
	chooseApps(t, `{"hikari": "off"}`)
	trackBox(t, nil, nil, nil)
	failed := func(have string) func(context.Context) (apprelease.Status, error) {
		return func(context.Context) (apprelease.Status, error) {
			return apprelease.Status{Installed: have}, errors.New("no route to github.com")
		}
	}
	// Ryoport is not installed, Hikari is turned off
	upgradeRyotunesRelease, upgradeRyoportRelease, upgradeHikariRelease = failed("1-1"), failed(""), failed("1-1")
	UpdateApps()
	want := []runIssue{{ID: appLeftID, Name: "Ryotunes", Detail: "stays at 1-1, no route to github.com"}}
	if got := openIssues(nowMs()); !slices.Equal(got, want) {
		t.Fatalf("left open: %v", got)
	}
}

// Settings shows the first four: the apps must not stand before the faults.
func TestTheAppsComeAfterTheFaultsThatMatterMore(t *testing.T) {
	isolateHome(t)
	appsLeft = []runIssue{{ID: appLeftID, Name: "Ryoni"}}
	t.Cleanup(func() { appsLeft = nil })
	t.Setenv(systemErrorEnv, "exit status 1")
	began := nowMs()
	if err := findings.Save(findings.Run{At: nowMs(), Findings: []findings.Finding{{ID: "disk", Name: "disk", Status: "todo"}}}); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, issue := range openIssues(began) {
		ids = append(ids, issue.ID)
	}
	if want := []string{"system-packages", "disk", appLeftID}; !slices.Equal(ids, want) {
		t.Fatalf("order %v, want %v", ids, want)
	}
}

func TestADeadPackageSourceKeepsNoAppBack(t *testing.T) {
	chooseApps(t, `{}`)
	old := map[string]string{"ryofiles": "1-1", "ryoni": "1-1"}
	dir, versions := trackBox(t, old, old, map[string]string{"ryofiles": "2-1", "ryoni": "2-1"})
	writeFile(t, filepath.Join(dir, "dead"), "")
	said := captureUpdaterOutput(t, UpdateApps)
	if got := versions(); got["ryofiles"] != "2-1" || got["ryoni"] != "2-1" || openIssues(nowMs()) != nil {
		t.Fatalf("versions %v; said:\n%s", got, said)
	}
}

func TestChannelMoveSaysWhichAppsGoBack(t *testing.T) {
	chooseApps(t, `{"prowl": "off"}`)
	stable := map[string]string{"ryofiles": "0.36.1.r231-1", "ryoni": "0.5.25-1", "prowl-engine": "0.19.3-1", "ryomanager": "0.6.31-1", "ryoku-desktop": "1-1"}
	_, versions := trackBox(t, map[string]string{
		"ryofiles": "0.36.1.r312-1", "ryoni": "0.7.2-1", "prowl-engine": "0.20.0-1", "ryomanager": "0.6.30-1", "ryoku-desktop": "1-1",
	}, stable, stable)
	oldMove := runRyokuMove
	t.Cleanup(func() { runRyokuMove = oldMove })
	runRyokuMove = func(set []string) error {
		if slices.Contains(set, "ryoku/prowl-engine") {
			t.Error("the move takes an app that is turned off")
		}
		_, err := runRyokuUpgrade(set)
		return err
	}
	said := captureUpdaterOutput(t, func() {
		if _, err := moveRyokuSetToChannel(); err != nil {
			t.Fatal(err)
		}
	})
	for _, want := range []string{
		"Ryofiles (experimental) goes back from 0.36.1.r312-1 to 0.36.1.r231-1", "Ryoni goes back from 0.7.2-1 to 0.5.25-1",
		"Prowl is turned off, so it stays at 0.20.0-1; this track has the older 0.19.3-1",
	} {
		if !strings.Contains(said, want) {
			t.Errorf("the move does not say %q:\n%s", want, said)
		}
	}
	if strings.Contains(said, "RyoManager goes back") {
		t.Errorf("RyoManager goes up, not back:\n%s", said)
	}
	if got := versions(); got["ryofiles"] != stable["ryofiles"] || got["ryoni"] != stable["ryoni"] || got["prowl-engine"] != "0.20.0-1" {
		t.Errorf("after the move: %v", got)
	}
}

func TestAFailedInstallSaysWhatPacmanSaid(t *testing.T) {
	chooseApps(t, `{}`)
	old := map[string]string{"ryofiles": "1-1"}
	dir, _ := trackBox(t, old, old, map[string]string{"ryofiles": "2-1"})
	writeFile(t, filepath.Join(dir, "broken"), "")
	said := captureUpdaterOutput(t, UpdateApps)
	if !strings.Contains(said, "stays at 1-1, 2-1 could not be installed (failed to commit transaction (conflicting files))") {
		t.Fatalf("said:\n%s", said)
	}
}

// A packaged box names the apps in the second half of the update, a new
// process, so the failed refresh has to travel there.
func TestAPackagedBoxNamesTheAppsAnOldListKeeps(t *testing.T) {
	chooseApps(t, `{"prowl": "off"}`)
	old := map[string]string{"ryofiles": "1-1", "ryoku-desktop": "1-1", "prowl-engine": "1-1", "ryotunes": "1-1"}
	dir, _ := trackBox(t, old, old, old)
	left := func() []runIssue {
		appsLeft = nil
		upgradeIndependentApps()
		return appsLeft
	}
	t.Cleanup(func() { appsLeft = nil })
	t.Setenv(listErrorEnv, "an older run")
	if err := refreshList(); err != nil || len(left()) != 0 {
		t.Fatalf("named after a good refresh: %v, %v", appsLeft, err)
	}
	writeFile(t, filepath.Join(dir, "offline"), "")
	if err := refreshList(); err == nil {
		t.Fatal("the refresh worked offline")
	}
	// Prowl is turned off, and Ryotunes comes from GitHub
	want := []runIssue{{ID: appLeftID, Name: "Ryofiles (experimental)", Detail: "stays at 1-1, the package list could not be refreshed"}}
	if got := left(); !slices.Equal(got, want) {
		t.Fatalf("left: %v", got)
	}
	// the whole system was updated after all, and the apps with it
	if err := os.Remove(filepath.Join(dir, "offline")); err != nil {
		t.Fatal(err)
	}
	runSystemLane(nil)
	if got := left(); len(got) != 0 {
		t.Fatalf("named although it was updated: %v", got)
	}
}

// The old fault could leave a source box with no list at all.
func TestAppsAreNamedWithoutAnyList(t *testing.T) {
	chooseApps(t, `{}`)
	dir, _ := trackBox(t, map[string]string{"ryofiles": "1-1"}, nil, nil)
	writeFile(t, filepath.Join(dir, "offline"), "")
	if said := captureUpdaterOutput(t, UpdateApps); !strings.Contains(said, "Ryofiles (experimental): stays at 1-1, the package list could not be refreshed") {
		t.Fatalf("said:\n%s", said)
	}
}
