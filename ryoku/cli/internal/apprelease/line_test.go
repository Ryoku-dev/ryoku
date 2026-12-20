package apprelease

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

// listRelease is one entry of a fake GitHub release list.
const tagCommit = "c19a5a35c8cdab301a1b68ab41b92a7039c9e2af"

type listRelease struct {
	target          string
	commit          string
	missingChecksum bool
	tag             string
	draft           bool
	prerelease      bool
	sourceOnly      bool // a release with the source tarball and no package
}

// listFixture serves a release list (and every release's assets) the way the
// GitHub API does, and counts hits on /releases/latest, which the prerelease
// line must never read.
type listFixture struct {
	app         App
	mainSHA     string
	comparison  string
	compareHits int32
	latest      *ghRelease
	releases    []listRelease
	latestHits  int32
	listHits    int32
	pages       int32
}

func (f *listFixture) server() *httptest.Server {
	payload := []byte("fake release package")
	app := f.app
	if app.Name == "" {
		app = Ryotunes
	}
	sum := sha256.Sum256(payload)
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/commits/main") && f.mainSHA != "":
			_ = json.NewEncoder(w).Encode(map[string]string{"sha": f.mainSHA})
		case strings.Contains(r.URL.Path, "/commits/"):
			for _, rel := range f.releases {
				if filepath.Base(r.URL.Path) == rel.tag {
					sha := rel.commit
					if sha == "" {
						sha = tagCommit
					}
					_ = json.NewEncoder(w).Encode(map[string]string{"sha": sha})
					return
				}
			}
			http.NotFound(w, r)
		case strings.Contains(r.URL.Path, "/compare/"):
			atomic.AddInt32(&f.compareHits, 1)
			sha, branch, ok := strings.Cut(filepath.Base(r.URL.Path), "...")
			if !ok || branch != UnstableLine {
				http.NotFound(w, r)
				return
			}
			status := f.comparison
			if status == "" {
				status = "ahead"
			}
			if sha == strings.Repeat("a", 40) {
				status = "diverged"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status": status, "base_commit": map[string]string{"sha": sha}, "merge_base_commit": map[string]string{"sha": sha}})
		case strings.HasSuffix(r.URL.Path, "/releases/latest"):
			atomic.AddInt32(&f.latestHits, 1)
			if f.latest != nil {
				_ = json.NewEncoder(w).Encode(f.latest)
				return
			}
			http.NotFound(w, r)
		case strings.HasSuffix(r.URL.Path, "/releases"):
			atomic.AddInt32(&f.listHits, 1)
			if r.URL.Query().Get("per_page") != "100" {
				t := fmt.Sprintf("per_page %q", r.URL.Query().Get("per_page"))
				http.Error(w, t, http.StatusBadRequest)
				return
			}
			page, _ := strconv.Atoi(r.URL.Query().Get("page"))
			if page < 1 {
				http.Error(w, "no page", http.StatusBadRequest)
				return
			}
			atomic.AddInt32(&f.pages, 1)
			from, to := (page-1)*100, page*100
			from, to = min(from, len(f.releases)), min(to, len(f.releases))
			list := make([]map[string]any, 0, to-from)
			for _, rel := range f.releases[from:to] {
				version := pkgVer(rel.tag)
				pkg := app.Name + "-" + version + "-1-x86_64.pkg.tar.zst"
				assets := []map[string]string{{"name": pkg}, {"name": pkg + ".sha256"}}
				if rel.missingChecksum {
					assets = assets[:1]
				}
				target := rel.target
				if target == "" {
					target = tagCommit
				}
				if rel.sourceOnly {
					tarball := "ryotunes-" + version + ".tar.gz"
					assets = []map[string]string{{"name": tarball}, {"name": tarball + ".sha256"}}
				}
				list = append(list, map[string]any{
					"tag_name": rel.tag, "target_commitish": target, "draft": rel.draft, "prerelease": rel.prerelease, "assets": assets,
				})
			}
			_ = json.NewEncoder(w).Encode(list)
		case strings.HasSuffix(r.URL.Path, ".sha256"):
			name := strings.TrimSuffix(filepath.Base(r.URL.Path), ".sha256")
			fmt.Fprintf(w, "%s  %s\n", hex.EncodeToString(sum[:]), name)
		case strings.HasSuffix(r.URL.Path, ".pkg.tar.zst"):
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
}

func lineClient(t *testing.T, srv *httptest.Server, app App, installed string, rec *recorder) *Client {
	t.Helper()
	f := &fixture{repo: app.Repo, pkgAsset: "ryotunes-0.0.0-1-x86_64.pkg.tar.zst"}
	c := newClient(t, srv, f, installed, pkgMeta{}, nil, rec)
	c.app = app
	c.inspect = func(_ context.Context, path string) (pkgMeta, error) {
		rest := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(path), app.Name+"-"), "-x86_64.pkg.tar.zst")
		if app.Epoch != "" {
			rest = app.Epoch + ":" + rest
		}
		return pkgMeta{Name: app.Name, Version: rest, Arch: wantArch}, nil
	}
	return c
}

func unstableFixture() *listFixture {
	return &listFixture{releases: []listRelease{
		{tag: "v1.2.6"},
		{tag: "v3.0.0"},
		{tag: "v2.1.0", draft: true},
		{tag: "v2.0.10", prerelease: true},
		{tag: "v2.0.9", prerelease: true},
		{tag: "v2.0.0"},
		{tag: "v2.5.1", sourceOnly: true},
		{tag: "v2.5.0", sourceOnly: true},
	}}
}

// The unstable line reads the release list, never /latest, and takes the
// highest prerelease that carries a package. Versions order numerically
// (2.0.10 after 2.0.9).
func TestUnstableLineTakesNewestPrerelease(t *testing.T) {
	f := unstableFixture()
	srv := f.server()
	defer srv.Close()
	var rec recorder
	c := lineClient(t, srv, Ryotunes.OnLine(UnstableLine), "1:1.2.6-1", &rec)

	st, err := c.Check(context.Background())
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	want := Status{Installed: "1:1.2.6-1", Latest: "1:2.0.10-1", Available: true}
	if st != want {
		t.Fatalf("Check = %+v, want %+v", st, want)
	}
	if f.latestHits != 0 || f.listHits != 1 {
		t.Fatalf("latest hits %d, list hits %d; want 0 and 1", f.latestHits, f.listHits)
	}
}

// Ensure on the unstable line installs the prerelease, hears the plan first, and
// keeps its cache apart from the stable line's.
func TestUnstableLineEnsureInstallsPrerelease(t *testing.T) {
	f := unstableFixture()
	srv := f.server()
	defer srv.Close()
	var rec recorder
	c := lineClient(t, srv, Ryotunes.OnLine(UnstableLine), "", &rec)
	var heard []string
	c.resolved = func(installed, latest string) { heard = append(heard, installed+"->"+latest) }

	st, err := c.Ensure(context.Background())
	if err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	if !st.Updated || st.Installed != "1:2.0.10-1" || atomic.LoadInt32(&rec.installs) != 1 {
		t.Fatalf("Ensure = %+v, installs %d", st, rec.installs)
	}
	if len(heard) != 1 || heard[0] != "->1:2.0.10-1" {
		t.Fatalf("resolved hook heard %v", heard)
	}
	if _, err := os.Stat(filepath.Join(c.cacheDir, "latest-unstable-dev.json")); err != nil {
		t.Fatalf("unstable cache: %v", err)
	}
	if _, err := os.Stat(filepath.Join(c.cacheDir, "latest.json")); !os.IsNotExist(err) {
		t.Fatalf("the stable cache was written by the unstable line: %v", err)
	}
}

// Only forward: a box already past the newest prerelease keeps what it has.
func TestUnstableLineNeverDowngrades(t *testing.T) {
	f := unstableFixture()
	srv := f.server()
	defer srv.Close()
	var rec recorder
	c := lineClient(t, srv, Ryotunes.OnLine(UnstableLine), "1:2.1.0-1", &rec)

	st, err := c.Upgrade(context.Background())
	if err != nil {
		t.Fatalf("Upgrade: %v", err)
	}
	if st.Updated || atomic.LoadInt32(&rec.installs) != 0 {
		t.Fatalf("Upgrade moved backwards: %+v", st)
	}
}

func TestRyoManagerCheckoutRepair(t *testing.T) {
	app := RyoManager.OnLine(UnstableLine)
	if err := app.validate(); err != nil {
		t.Fatal(err)
	}
	if validTag(app, "v0.6.0") || validTag(app, "v0.6") || !validTag(app, "v0.6.1") {
		t.Fatal("invalid RyoManager repair version range")
	}
	if validPkgrel(app, "2") {
		t.Fatal("accepted a package revision the Ryoku repository would reject")
	}
	f := listFixture{app: app, releases: []listRelease{
		{tag: "v0.7.0"},
		{tag: "v0.6.1", prerelease: true},
		{tag: "v0.5.2", prerelease: true},
	}}
	srv := f.server()
	defer srv.Close()
	var rec recorder
	c := lineClient(t, srv, app, "0.5.2-1", &rec)
	st, err := c.Ensure(context.Background())
	if err != nil || !st.Updated || st.Installed != "0.6.1-1" || rec.installs != 1 {
		t.Fatalf("Ensure = %+v, installs %d, error %v", st, rec.installs, err)
	}
}

// A list with no prerelease is an error, not a silent fall back to stable.
func TestUnstableLineWithoutPrerelease(t *testing.T) {
	f := &listFixture{releases: []listRelease{{tag: "v1.2.6"}, {tag: "v2.0.0", draft: true}, {tag: "v2.5.1", sourceOnly: true}}}
	srv := f.server()
	defer srv.Close()
	var rec recorder
	c := lineClient(t, srv, Ryotunes.OnLine(UnstableLine), "1:1.2.6-1", &rec)

	if st, err := c.Check(context.Background()); err == nil {
		t.Fatalf("Check without a prerelease = %+v, want an error", st)
	}
}

// Every independently released app follows testing. Pins stay stable.
func TestOnLine(t *testing.T) {
	cases := []struct {
		app  App
		line string
		want string
	}{
		{Ryotunes, UnstableLine, UnstableLine},
		{Ryotunes, "unstable-dev", UnstableLine},
		{Ryotunes, "testing", UnstableLine},
		{Ryotunes, "main", ""},
		{Ryotunes, "", ""},
		{Ryoport, UnstableLine, UnstableLine},
		{Ryoport, "unstable-dev", UnstableLine},
		{Ryoport, "testing", UnstableLine},
		{Ryoport, "stable", ""},
		{Ryoport, "v1.2.3", ""},
		{Ryotunes, "testing-1234", ""},
		{Ryoni, "unstable-dev", UnstableLine},
		{Ryoni, "hyperion", UnstableLine},
		{Ryoni, "main", ""},
		{Ryotunes.OnLine(UnstableLine), "", ""},
	}
	for _, c := range cases {
		got := c.app.OnLine(c.line)
		if got.Line != c.want || got.Prerelease() != (c.want != "") {
			t.Errorf("%s.OnLine(%q) line %q, want %q", c.app.Name, c.line, got.Line, c.want)
		}
		if err := got.validate(); err != nil {
			t.Errorf("%s.OnLine(%q): %v", c.app.Name, c.line, err)
		}
	}
	bad := Ryoni
	bad.Line = "feature"
	if bad.validate() == nil {
		t.Fatal("an unknown line passed validation")
	}
}

// Options.Output takes the privileged commands' output instead of the terminal.
func TestPrivRunWritesToStreams(t *testing.T) {
	var out bytes.Buffer
	if err := privRun(context.Background(), streams{stdout: &out, stderr: &out}, true, "sh", "-c", "echo to-out; echo to-err >&2"); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); !strings.Contains(got, "to-out") || !strings.Contains(got, "to-err") {
		t.Fatalf("streams got %q", got)
	}
}

// A line whose releases sit past the first page is still found, and the walk
// stops at the page that holds one.
func TestUnstableLinePagesPastOtherReleases(t *testing.T) {
	var releases []listRelease
	for i := 250; i > 0; i-- {
		releases = append(releases, listRelease{tag: fmt.Sprintf("v1.%d.0", i)})
	}
	releases = append(releases, listRelease{tag: "v2.0.1", prerelease: true}, listRelease{tag: "v2.0.0", prerelease: true})
	for i := 0; i < 120; i++ {
		releases = append(releases, listRelease{tag: fmt.Sprintf("v1.0.%d", i)})
	}
	f := &listFixture{releases: releases}
	srv := f.server()
	defer srv.Close()
	var rec recorder
	c := lineClient(t, srv, Ryotunes.OnLine(UnstableLine), "1:1.2.6-1", &rec)

	st, err := c.Check(context.Background())
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if st.Latest != "1:2.0.1-1" || f.pages != 3 {
		t.Fatalf("latest %q after %d pages, want 1:2.0.1-1 after 3", st.Latest, f.pages)
	}
}

// With no release on the line the walk ends at the list's end or the page cap.
func TestUnstableLinePageCap(t *testing.T) {
	var releases []listRelease
	for i := 0; i < (maxListPages+3)*100; i++ {
		releases = append(releases, listRelease{tag: fmt.Sprintf("v1.%d.0", i)})
	}
	f := &listFixture{releases: releases}
	srv := f.server()
	defer srv.Close()
	var rec recorder
	c := lineClient(t, srv, Ryotunes.OnLine(UnstableLine), "1:1.2.6-1", &rec)
	if _, err := c.Check(context.Background()); err == nil {
		t.Fatal("Check found a release on an empty line")
	}
	if f.pages != maxListPages {
		t.Fatalf("read %d pages, want the cap %d", f.pages, maxListPages)
	}
}

func TestTestingReleaseRequiresOfficialAncestry(t *testing.T) {
	for _, app := range []App{Ryotunes, Ryoport, Ryoni} {
		prefix := ""
		if app.Name == Ryoni.Name {
			prefix = "ryoni-"
		}
		t.Run(app.Name, func(t *testing.T) {
			fork := strings.Repeat("a", 40)
			f := &listFixture{app: app, releases: []listRelease{
				{tag: prefix + "v2.99.0", target: UnstableLine},
				{tag: prefix + "v2.98.0", target: "fork:unstable-dev", prerelease: true},
				{tag: prefix + "v2.97.0", target: "main", prerelease: true},
				{tag: prefix + "v2.96.0", target: fork, commit: fork, prerelease: true},
				{tag: prefix + "v2.95.0", target: strings.Repeat("d", 40), prerelease: true},
				{tag: prefix + "v2.94.0", target: UnstableLine, commit: fork, prerelease: true},
				{tag: prefix + "v2.93.0", target: UnstableLine, missingChecksum: true, prerelease: true},
				{tag: prefix + "v2.11.0", target: UnstableLine, prerelease: true},
				{tag: prefix + "v2.12.10", target: tagCommit, prerelease: true},
				{tag: prefix + "v2.12.9", target: tagCommit, prerelease: true},
			}}
			srv := f.server()
			defer srv.Close()
			var rec recorder
			c := lineClient(t, srv, app.OnLine("unstable-dev"), packageVersion(app, "1.0.1", "1"), &rec)
			st, err := c.Upgrade(context.Background())
			if err != nil || !st.Updated || st.Installed != packageVersion(app, "2.12.10", "1") || rec.installs != 1 || f.latestHits != 0 || f.compareHits != 3 {
				t.Fatalf("Upgrade=%+v err=%v installs=%d latest=%d compares=%d", st, err, rec.installs, f.latestHits, f.compareHits)
			}
		})
	}
}

func TestTestingRejectsUnverifiedLineage(t *testing.T) {
	for _, status := range []string{"behind", "diverged", "unknown"} {
		t.Run(status, func(t *testing.T) {
			f := &listFixture{app: Ryoport, comparison: status, releases: []listRelease{{tag: "v2.0.0", prerelease: true, target: UnstableLine}}}
			srv := f.server()
			defer srv.Close()
			var rec recorder
			c := lineClient(t, srv, Ryoport.OnLine("testing"), "1.0.1-1", &rec)
			if _, err := c.Upgrade(context.Background()); err == nil || rec.installs != 0 {
				t.Fatalf("accepted %s lineage", status)
			}
		})
	}
}

// Stable follows an app's main branch across a major version.
func TestStableTakesLatestAcrossMajors(t *testing.T) {
	f := &listFixture{latest: &ghRelease{TagName: "v2.9.9", Assets: []asset{
		{Name: "ryotunes-2.9.9-1-x86_64.pkg.tar.zst"}, {Name: "ryotunes-2.9.9-1-x86_64.pkg.tar.zst.sha256"}}}}
	srv := f.server()
	defer srv.Close()
	c := lineClient(t, srv, Ryotunes, "1:1.0.0-1", &recorder{})
	r, err := c.latestRelease(context.Background(), true)
	if err != nil || r.Version != "1:2.9.9-1" || f.listHits != 0 {
		t.Fatalf("release %+v err %v", r, err)
	}
}
