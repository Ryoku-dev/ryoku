package ryokuapps

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ryoku-cli/internal/apprelease"
	"ryoku-cli/internal/host"
)

type fakePackages struct {
	manager   host.PackageManager
	installed map[string]string
	sizes     map[string]int64
	repo      []host.RepoPackage
	repoErr   error
}

func (f fakePackages) PackageManager() (host.PackageManager, error) { return f.manager, nil }
func (f fakePackages) PackageVersion(name string) (string, error) {
	if v, ok := f.installed[name]; ok {
		return v, nil
	}
	return "", host.ErrRepoAbsent
}
func (f fakePackages) InstalledSize(name string) (int64, bool) {
	size, ok := f.sizes[name]
	return size, ok
}
func (f fakePackages) RepoPackages() ([]host.RepoPackage, error) { return f.repo, f.repoErr }
func (f fakePackages) CompareVersions(_ host.PackageManager, a, b string) int {
	return strings.Compare(a, b)
}

func rowByID(t *testing.T, report Report, id string) Row {
	t.Helper()
	for _, row := range report.Apps {
		if row.ID == id {
			return row
		}
	}
	t.Fatalf("no %s row in %+v", id, report)
	return Row{}
}

// On pacman the GitHub-released apps take the apprelease lane and the
// unstable line makes them follow prereleases; RyoManager and Ryostore are built
// in.
func TestOniIsAnAccountInstallAndUsesRyoni(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	lister := Lister{Packages: fakePackages{manager: host.Pacman}, Latest: func(context.Context, apprelease.App) (string, error) { return "", nil }}
	read := func(installed bool) {
		t.Helper()
		report, err := lister.List(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if row := rowByID(t, report, "oni-helper"); row.Installed != installed || row.Package != "" || row.Removable || row.CanTurnOff {
			t.Fatalf("Oni Helper account row = %+v, installed want %v", row, installed)
		}
		if row := rowByID(t, report, "ryoni"); row.InUse != installed {
			t.Fatalf("Ryoni InUse = %v, want %v", row.InUse, installed)
		}
	}
	read(false)
	path := filepath.Join(home, ".local/share/oni-helper/.install.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	for record, installed := range map[string]bool{
		`{}`: true, `{"files":{}}`: true, `{"files":{},"writing":[{}]}`: true,
		`{"writing":[{"a":"b"}]}`: false, // a first install that was cut off
	} {
		if err := os.WriteFile(path, []byte(record), 0600); err != nil {
			t.Fatal(err)
		}
		read(installed)
	}
}

func TestListOnPacmanUnstable(t *testing.T) {
	var asked []string
	lister := Lister{
		Packages: fakePackages{
			manager:   host.Pacman,
			installed: map[string]string{"ryotunes": "1:1.2.6-1", "ryomanager": "0.1.0-1", "ryoku-desktop": "1.1.0-1"},
			sizes:     map[string]int64{"ryotunes": 40 << 20, "ryomanager": 9 << 20},
			repo:      []host.RepoPackage{{Name: "ryomanager", Version: "0.2.0-1"}, {Name: "ryotunes", Version: "1:1.2.6-1"}},
		},
		Line: apprelease.UnstableLine,
		Latest: func(_ context.Context, app apprelease.App) (string, error) {
			asked = append(asked, app.Name+"@"+app.Line)
			if app.Name == "ryotunes" {
				return "1:2.0.0-1", nil
			}
			return "", errors.New("offline")
		},
	}
	report, err := lister.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if report.Schema != 1 || len(report.Apps) != 9 {
		t.Fatalf("report = %+v", report)
	}
	tunes := rowByID(t, report, "ryotunes")
	want := Row{ID: "ryotunes", Name: "Ryotunes", Summary: tunes.Summary, Package: "ryotunes", Homepage: tunes.Homepage,
		Installed: true, Version: "1:1.2.6-1", Latest: "1:2.0.0-1", Update: true, SizeBytes: 40 << 20,
		Removable: true, DesktopID: "ryotunes.desktop", Lane: LaneAppRelease, Channel: "prerelease",
		State: On, CanTurnOff: true}
	if tunes != want {
		t.Fatalf("ryotunes = %+v\nwant %+v", tunes, want)
	}
	port := rowByID(t, report, "ryoport")
	if port.Installed || port.Latest != "" || port.Lane != LaneAppRelease || port.Channel != "prerelease" || port.Update {
		t.Fatalf("ryoport = %+v", port)
	}
	ryoni := rowByID(t, report, "ryoni")
	if ryoni.Installed || !ryoni.Removable || ryoni.Lane != LaneAppRelease || ryoni.Channel != "prerelease" || ryoni.DesktopID != "ryoku-ryoni.desktop" {
		t.Fatalf("ryoni = %+v", ryoni)
	}
	hikari := rowByID(t, report, "hikari")
	if hikari.Installed || !hikari.Removable || hikari.Builtin || !hikari.CanTurnOff || hikari.Lane != LaneAppRelease || hikari.Channel != "prerelease" || hikari.DesktopID != "hikari.desktop" {
		t.Fatalf("hikari = %+v", hikari)
	}
	if files := rowByID(t, report, "ryofiles"); files.Installed || files.Builtin || !files.Removable || files.Lane != LaneRepo || files.Name != "Ryofiles (experimental)" {
		t.Fatalf("ryofiles = %+v", files)
	}
	if prowl := rowByID(t, report, "prowl"); prowl.Installed || prowl.Package != "prowl-engine" || prowl.Lane != LaneRepo || !prowl.Removable {
		t.Fatalf("prowl = %+v", prowl)
	}
	manager := rowByID(t, report, "ryomanager")
	if !manager.Builtin || manager.Removable || !manager.Installed || manager.Update || manager.Version != "0.1.0-1" {
		t.Fatalf("ryomanager = %+v", manager)
	}
	store := rowByID(t, report, "ryostore")
	if store.Homepage != "https://github.com/Ryoku-dev/ryostore" {
		t.Fatalf("ryostore homepage = %q", store.Homepage)
	}
	if !store.Builtin || store.Removable || !store.Installed || store.Update || store.SizeBytes != 0 || store.Version != "1.1.0-1" {
		t.Fatalf("ryostore = %+v", store)
	}
	if strings.Join(asked, ",") != "ryotunes@unstable-dev,ryoport@unstable-dev,ryoni@unstable-dev,hikari@unstable-dev" {
		t.Fatalf("release lookups = %v", asked)
	}
}

// Fedora and Void take every app from Ryoku's repository and never ask GitHub;
// an unreachable repository leaves latest empty instead of failing the list.
func TestListOnNativeEditions(t *testing.T) {
	for _, manager := range []host.PackageManager{host.DNF, host.XBPS} {
		lister := Lister{
			Packages: fakePackages{manager: manager, installed: map[string]string{"ryotunes": "1.2.6-1.fc44"},
				repoErr: errors.New("offline")},
			Line: apprelease.UnstableLine,
			Latest: func(context.Context, apprelease.App) (string, error) {
				t.Fatalf("%s asked GitHub for a release", manager)
				return "", nil
			},
		}
		report, err := lister.List(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range report.Apps {
			if row.Package == "" {
				continue
			}
			if row.Lane != LaneRepo || row.Channel != "stable" || row.Latest != "" || row.Update {
				t.Fatalf("%s: %+v", manager, row)
			}
		}
		if !rowByID(t, report, "ryotunes").Installed {
			t.Fatalf("%s: ryotunes not installed", manager)
		}
	}
}

// The JSON keys are the contract the Settings and Ryostore pages read.
func TestReportJSONShape(t *testing.T) {
	data, err := json.Marshal(Report{Schema: 1, Apps: []Row{{ID: "ryotunes", Lane: LaneRepo, Channel: "stable"}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"schema":1`, `"id":"ryotunes"`, `"installed":false`, `"update":false`,
		`"removable":false`, `"builtin":false`, `"lane":"repo"`, `"channel":"stable"`} {
		if !bytes.Contains(data, []byte(key)) {
			t.Errorf("%s missing from %s", key, data)
		}
	}
	for _, key := range []string{`"version"`, `"latest"`, `"size_bytes"`, `"desktop_id"`} {
		if bytes.Contains(data, []byte(key)) {
			t.Errorf("empty %s present in %s", key, data)
		}
	}
}

func TestCatalogue(t *testing.T) {
	seen := map[string]bool{}
	for _, app := range All() {
		if app.ID == "" || app.Name == "" || app.Summary == "" || (app.Package == "" && app.ID != "oni-helper") || (app.DesktopID == "" && app.ID != "prowl") || app.Homepage == "" {
			t.Errorf("incomplete entry %+v", app)
		}
		if seen[app.ID] {
			t.Errorf("duplicate id %s", app.ID)
		}
		seen[app.ID] = true
		if strings.ContainsRune(app.Summary, '\u2014') {
			t.Errorf("%s summary has an em-dash", app.ID)
		}
	}
	for _, id := range []string{"ryotunes", "ryoport", "ryoni", "hikari", "ryofiles", "prowl", "ryomanager", "ryostore"} {
		if _, ok := Lookup(id); !ok {
			t.Errorf("%s missing", id)
		}
	}
	if _, ok := Lookup("firefox"); ok {
		t.Error("Lookup found an app outside the catalogue")
	}
}

func TestMainUsage(t *testing.T) {
	var out, errOut bytes.Buffer
	for _, args := range [][]string{nil, {"install"}, {"list", "--yaml"}, {"list", "--json", "x"}} {
		if code := Main(args, &out, &errOut); code != 2 {
			t.Errorf("Main(%v) = %d, want 2", args, code)
		}
	}
}
