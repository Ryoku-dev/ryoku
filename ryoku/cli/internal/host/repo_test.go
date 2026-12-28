package host

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestFilteredRyokuDNS(t *testing.T) {
	oldLookup := lookupRepoIPs
	t.Cleanup(func() { lookupRepoIPs = oldLookup })

	lookupRepoIPs = func(host string) ([]net.IP, error) {
		if host != "repo.ryoku.dev" {
			t.Fatalf("lookup host = %q", host)
		}
		return []net.IP{net.ParseIP("10.10.34.35")}, nil
	}
	if !FilteredRyokuDNS("https://repo.ryoku.dev/stable/$arch") {
		t.Fatal("private sinkhole address was not classified as filtered DNS")
	}
	if FilteredRyokuDNS("https://mirror.example.org/ryoku/$arch") {
		t.Fatal("a custom mirror must not probe ryoku.dev")
	}

	lookupRepoIPs = func(string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("104.21.19.117")}, nil
	}
	if FilteredRyokuDNS("https://repo.ryoku.dev/stable/$arch") {
		t.Fatal("public address was classified as filtered DNS")
	}

	lookupRepoIPs = func(string) ([]net.IP, error) {
		return nil, errors.New("resolver unavailable")
	}
	if FilteredRyokuDNS("https://repo.ryoku.dev/stable/$arch") {
		t.Fatal("resolver failure was classified as filtered DNS")
	}
}

func TestRepoChannelAndSetChannelPacman(t *testing.T) {
	dir := t.TempDir()
	conf := filepath.Join(dir, "pacman.conf")
	body := "[options]\nHoldPkg = pacman\n\n[ryoku]\nSigLevel = Required\nServer = " + RepoURLFor(Pacman, "stable") + "\n"
	if err := os.WriteFile(conf, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	syncDir := filepath.Join(dir, "sync")
	if err := os.MkdirAll(syncDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(syncDir, "ryoku.db"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	app, _, _ := testApp(&fakeRunner{}, map[string]string{"RYOKU_HOST_PKGMGR": "pacman"})
	app.cfg.PacmanConf = conf
	app.cfg.PacmanSyncDir = syncDir

	if got, err := app.RepoChannel(); err != nil || got != "stable" {
		t.Fatalf("channel = %q, %v", got, err)
	}
	if err := app.RepoSetChannel("testing"); err != nil {
		t.Fatal(err)
	}
	if got, err := app.RepoChannel(); err != nil || got != "testing" {
		t.Fatalf("channel after set = %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(syncDir, "ryoku.db")); !os.IsNotExist(err) {
		t.Fatalf("stale sync database survived: %v", err)
	}
}

func TestRepoChannelAndSetChannelXBPS(t *testing.T) {
	dir := t.TempDir()
	shipped := filepath.Join(dir, "usr", "20-ryoku.conf")
	if err := os.MkdirAll(filepath.Dir(shipped), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shipped, []byte("repository="+RepoURLFor(XBPS, "stable")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app, _, _ := testApp(&fakeRunner{}, map[string]string{"RYOKU_HOST_PKGMGR": "xbps"})
	app.cfg.XBPSConfigDir = filepath.Join(dir, "etc")
	app.cfg.XBPSShippedConfig = shipped

	if got, err := app.RepoChannel(); err != nil || got != "stable" {
		t.Fatalf("shipped channel = %q, %v", got, err)
	}
	if err := app.RepoSetChannel("v1.2.3"); err != nil {
		t.Fatal(err)
	}
	if got, err := app.RepoChannel(); err != nil || got != "v1.2.3" {
		t.Fatalf("override channel = %q, %v", got, err)
	}
	body, err := os.ReadFile(filepath.Join(app.cfg.XBPSConfigDir, xbpsRepoConfig))
	if err != nil {
		t.Fatal(err)
	}
	if want := "repository=" + RepoURLFor(XBPS, "v1.2.3") + "\n"; string(body) != want {
		t.Fatalf("override = %q, want %q", body, want)
	}
	if err := app.RepoSetChannel("stable"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(app.cfg.XBPSConfigDir, xbpsRepoConfig)); !os.IsNotExist(err) {
		t.Fatalf("production stable override survived: %v", err)
	}
}

func TestRepoReleaseBaseOverrideForBothManagers(t *testing.T) {
	t.Setenv("RYOKU_RELEASE_BASE", "http://127.0.0.1:8080/bucket/")
	build := "v0.94.1-beta.20.dev.12+g1234567"
	buildDir := "v0.94.1-beta.20.dev.12_g1234567"
	for _, manager := range []PackageManager{Pacman, XBPS, DNF} {
		t.Run(string(manager), func(t *testing.T) {
			arch := "$arch"
			if manager == XBPS || manager == DNF {
				arch = "x86_64"
			}
			for _, channel := range []string{"stable", "testing", "v1.2.3", build} {
				url := RepoURLFor(manager, channel)
				var suffix string
				switch channel {
				case "stable":
					suffix = "/" + arch
				case "testing":
					suffix = "/channels/testing/" + arch
				case build:
					suffix = "/channels/testing/builds/" + buildDir + "/" + arch
				default:
					suffix = "/releases/" + channel + "/" + arch
				}
				want := "http://127.0.0.1:8080/bucket" + suffix
				if url != want {
					t.Fatalf("RepoURLFor(%s, %q) = %q, want %q", manager, channel, url, want)
				}
				if got := RepoChannelOf(manager, url); got != channel {
					t.Fatalf("RepoChannelOf(%s, %q) = %q, want %q", manager, url, got, channel)
				}
			}
		})
	}
}

func TestRepoSetStableHonorsReleaseBaseOverride(t *testing.T) {
	const base = "http://127.0.0.1:8080/bucket"
	t.Setenv("RYOKU_RELEASE_BASE", base)

	t.Run("pacman", func(t *testing.T) {
		dir := t.TempDir()
		conf := filepath.Join(dir, "pacman.conf")
		if err := os.WriteFile(conf, []byte("[ryoku]\nServer = "+PacmanRepoBase+"/$arch\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		app, _, _ := testApp(&fakeRunner{}, map[string]string{"RYOKU_HOST_PKGMGR": "pacman"})
		app.cfg.PacmanConf = conf
		app.cfg.PacmanSyncDir = filepath.Join(dir, "sync")
		if err := app.RepoSetChannel("stable"); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(conf)
		if err != nil {
			t.Fatal(err)
		}
		want := "Server = " + base + "/$arch"
		if !strings.Contains(string(raw), want) {
			t.Fatalf("pacman stable override = %q, want %q", raw, want)
		}
	})

	t.Run("xbps", func(t *testing.T) {
		dir := t.TempDir()
		shipped := filepath.Join(dir, "shipped.conf")
		if err := os.WriteFile(shipped, []byte("repository="+XBPSRepoBase+"/x86_64\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		app, _, _ := testApp(&fakeRunner{}, map[string]string{"RYOKU_HOST_PKGMGR": "xbps"})
		app.cfg.XBPSConfigDir = filepath.Join(dir, "etc")
		app.cfg.XBPSShippedConfig = shipped
		if err := app.RepoSetChannel("stable"); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(filepath.Join(app.cfg.XBPSConfigDir, xbpsRepoConfig))
		if err != nil {
			t.Fatal(err)
		}
		want := "repository=" + base + "/x86_64\n"
		if string(raw) != want {
			t.Fatalf("XBPS stable override = %q, want %q", raw, want)
		}
	})
}

func TestRepoProductionBasesWithoutOverride(t *testing.T) {
	t.Setenv("RYOKU_RELEASE_BASE", "")
	if got := RepoURLFor(Pacman, "stable"); got != PacmanRepoBase+"/$arch" {
		t.Fatalf("Pacman stable URL = %q", got)
	}
	if got := RepoURLFor(XBPS, "stable"); got != XBPSRepoBase+"/x86_64" {
		t.Fatalf("XBPS stable URL = %q", got)
	}
	if got := RepoURLFor(DNF, "stable"); got != DNFRepoBase+"/x86_64" {
		t.Fatalf("DNF stable URL = %q", got)
	}
}

func TestRepoCommandExitAndSync(t *testing.T) {
	runner := &fakeRunner{}
	app, stdout, _ := testApp(runner, map[string]string{"RYOKU_HOST_PKGMGR": "xbps"})
	app.cfg.XBPSConfigDir = t.TempDir()
	app.cfg.XBPSShippedConfig = filepath.Join(t.TempDir(), "missing")
	if code := app.Repo([]string{"channel"}); code != ExitAbsent {
		t.Fatalf("missing channel exit = %d", code)
	}
	if code := app.Repo([]string{"sync"}); code != ExitOK {
		t.Fatalf("sync exit = %d", code)
	}
	if got := argv(runner.commands[0]); got != "xbps-install -S" {
		t.Fatalf("sync argv = %q", got)
	}
	if stdout.Len() != 0 {
		t.Fatalf("missing channel wrote %q", stdout.String())
	}
}

func TestParseXBPSRepoPackagesAndInstalledSet(t *testing.T) {
	listing := "[-] ryoku-desktop-0.75.0_1 Desktop\n[-] ryoku-desktop-niri-0.75.0_1 Desktop\n[-] ryogami-2.4.1_3 Wallpaper\n"
	packages := parseXBPSRepoPackages(listing, "/repo")
	if got := []string{packages[0].Name, packages[1].Name, packages[2].Name}; !reflect.DeepEqual(got, []string{"ryogami", "ryoku-desktop", "ryoku-desktop-niri"}) {
		t.Fatalf("packages = %v", got)
	}

	dir := t.TempDir()
	conf := filepath.Join(dir, "20-ryoku.conf")
	if err := os.WriteFile(conf, []byte("repository=/repo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{answer: func(command Command) Result {
		joined := argv(command)
		switch {
		case strings.Contains(joined, "--repository /repo -Rs"):
			return Result{Output: listing}
		case joined == "xbps-query -p pkgver ryoku-desktop":
			return Result{Output: "ryoku-desktop-0.74.0_1\n"}
		case joined == "xbps-query -p pkgver ryoku-desktop-niri":
			return Result{Output: "ryoku-desktop-niri-0.76.0_1\n"}
		case joined == "xbps-query -p pkgver ryogami":
			return Result{Code: 2}
		case strings.HasPrefix(joined, "xbps-uhelper cmpver 0.74.0_1"):
			return Result{Code: 255}
		case strings.HasPrefix(joined, "xbps-uhelper cmpver 0.76.0_1"):
			return Result{Code: 1}
		default:
			return Result{Code: 1}
		}
	}}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_PKGMGR": "xbps"})
	app.cfg.XBPSConfigDir = dir
	app.cfg.XBPSShippedConfig = filepath.Join(t.TempDir(), "missing")
	set, held, err := app.RepoInstalledSet(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(set, []string{"ryoku-desktop"}) || held != 1 {
		t.Fatalf("set = %v, held = %d", set, held)
	}
}

func TestDNFRepoURLRoundTrips(t *testing.T) {
	t.Setenv("RYOKU_RELEASE_BASE", "")
	build := "v0.94.1-beta.20.dev.12+g1234567"
	channels := []string{"stable", "testing", "v1.2.3", build}
	for _, channel := range channels {
		url := RepoURLFor(DNF, channel)
		if got := RepoChannelOf(DNF, url); got != channel {
			t.Errorf("RepoChannelOf(DNF, %q) = %q, want %q", url, got, channel)
		}
		for _, arch := range []string{"x86_64", "$basearch", "$arch"} {
			concrete := strings.Replace(url, "$releasever", "44", 1)
			concrete = strings.TrimSuffix(concrete, "x86_64") + arch
			if got := RepoChannelOf(DNF, concrete); got != channel {
				t.Errorf("RepoChannelOf(DNF, %q) = %q, want %q", concrete, got, channel)
			}
		}
	}
	if got := RepoURLFor(DNF, "stable"); got != DNFRepoBase+"/x86_64" {
		t.Fatalf("DNF stable URL = %q", got)
	}

	t.Setenv("RYOKU_RELEASE_BASE", "http://127.0.0.1:8080/fedora/$releasever/")
	for _, channel := range channels {
		url := RepoURLFor(DNF, channel)
		if !strings.HasPrefix(url, "http://127.0.0.1:8080/fedora/$releasever/") {
			t.Fatalf("override URL = %q", url)
		}
		if got := RepoChannelOf(DNF, url); got != channel {
			t.Errorf("override channel = %q, want %q", got, channel)
		}
	}
}

func TestExpandDNFRepoURL(t *testing.T) {
	osRelease := filepath.Join(t.TempDir(), "os-release")
	if err := os.WriteFile(osRelease, []byte("ID=fedora\nVERSION_ID=\"44\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RYOKU_OS_RELEASE", osRelease)
	raw := "https://repo.example/fedora/$releasever/channels/testing/$basearch/$arch"
	want := "https://repo.example/fedora/44/channels/testing/x86_64/x86_64"
	if got := ExpandRepoURL(raw); got != want {
		t.Fatalf("ExpandRepoURL = %q, want %q", got, want)
	}
}

func TestDNFRepoConfigRewritesOnlyRyokuBaseURL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ryoku.repo")
	old := "[other]\nbaseurl=https://other.invalid/repo\n\n[ryoku]\nname=Ryoku\nbaseurl = https://old.invalid/repo\nenabled=1\ngpgcheck=1\nrepo_gpgcheck=1\ngpgkey=file:///etc/pki/rpm-gpg/RPM-GPG-KEY-ryoku\n"
	if err := os.WriteFile(path, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	app, _, _ := testApp(&fakeRunner{}, map[string]string{
		"RYOKU_HOST_PKGMGR":     "dnf",
		"RYOKU_DNF_REPO_CONFIG": path,
		"RYOKU_DNF_CACHE_DIR":   t.TempDir(),
	})
	wantURL := RepoURLFor(DNF, "testing")
	if err := app.RepoSetChannel("testing"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(old, "baseurl = https://old.invalid/repo", "baseurl = "+wantURL, 1)
	if string(got) != want {
		t.Fatalf("rewritten repo file = %q, want %q", got, want)
	}
	if url, err := app.RepoURL(); err != nil || url != wantURL {
		t.Fatalf("RepoURL = %q, %v", url, err)
	}
	if channel, err := app.RepoChannel(); err != nil || channel != "testing" {
		t.Fatalf("RepoChannel = %q, %v", channel, err)
	}

	missing := filepath.Join(t.TempDir(), "missing.repo")
	app, _, _ = testApp(&fakeRunner{}, map[string]string{
		"RYOKU_HOST_PKGMGR":     "dnf",
		"RYOKU_DNF_REPO_CONFIG": missing,
	})
	if err := app.RepoSetURL(wantURL); err != ErrRepoAbsent {
		t.Fatalf("missing RepoSetURL error = %v, want ErrRepoAbsent", err)
	}
}

func TestDNFRepoURLChangeDropsRyokuCacheIncludingPubring(t *testing.T) {
	dir := t.TempDir()
	repo := filepath.Join(dir, "ryoku.repo")
	if err := os.WriteFile(repo, []byte("[ryoku]\nbaseurl=https://old.invalid/repo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(dir, "cache")
	stale := filepath.Join(cache, "ryoku-deadbeef", "pubring")
	other := filepath.Join(cache, "fedora-deadbeef", "repodata")
	for _, path := range []string{stale, other} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(stale, "stale.pub"), []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}

	app, _, _ := testApp(&fakeRunner{}, map[string]string{
		"RYOKU_HOST_PKGMGR":     "dnf",
		"RYOKU_DNF_REPO_CONFIG": repo,
		"RYOKU_DNF_CACHE_DIR":   cache,
	})
	if err := app.RepoSetURL("https://new.invalid/repo"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(cache, "ryoku-deadbeef")); !os.IsNotExist(err) {
		t.Fatalf("stale Ryoku cache survived URL change: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("unrelated DNF cache was removed: %v", err)
	}
}

func TestParseDNFRepoPackagesHandlesRealDNF5AndDNF4Rows(t *testing.T) {
	tests := []struct {
		name   string
		output string
	}{
		{
			name:   "dnf5",
			output: "bash\t0:5.3.9-3.fc44\nglibc\t0:2.43-2.fc44\nglibc\t0:2.43-9.fc44\n",
		},
		{
			name:   "dnf4",
			output: "bash\t0:5.1.8-2.el9\n\nbash\t0:5.1.8-9.el9\n\nglibc\t0:2.34-274.el9\n\nglibc\t0:2.34-285.el9\n\n",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			packages := parseDNFRepoPackages(tc.output)
			if len(packages) != 2 {
				t.Fatalf("packages = %v, want two rows", packages)
			}
			got := []RepoPackage{
				{Name: "bash", Version: packages[0].Version, Repository: packages[0].Repository},
				{Name: "glibc", Version: packages[1].Version, Repository: packages[1].Repository},
			}
			want := []RepoPackage{
				{Name: "bash", Version: map[string]string{"dnf5": "0:5.3.9-3.fc44", "dnf4": "0:5.1.8-9.el9"}[tc.name], Repository: "ryoku"},
				{Name: "glibc", Version: map[string]string{"dnf5": "0:2.43-9.fc44", "dnf4": "0:2.34-285.el9"}[tc.name], Repository: "ryoku"},
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("packages = %v, want %v", got, want)
			}
		})
	}
}

func TestDNFRepoArgvForDNF5AndDNF4(t *testing.T) {
	for _, tc := range []struct {
		name  string
		paths map[string]bool
	}{
		{"dnf5", map[string]bool{"dnf5": true}},
		{"dnf4", map[string]bool{"dnf": true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runner := &fakeRunner{paths: tc.paths, answer: func(command Command) Result {
				if command.Args[0] == "repoquery" {
					output := "ryoku\t0:1.0-1.fc44\n"
					if tc.name == "dnf4" {
						output += "\n"
					}
					return Result{Output: output}
				}
				return Result{}
			}}
			app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_PKGMGR": "dnf"})
			app.cfg.UID = 0
			command := "dnf"
			query := " repoquery -y --repo=ryoku --qf %{name}\t%{epoch}:%{version}-%{release}\n"
			if tc.name == "dnf5" {
				command = "dnf5"
				query = " repoquery -y --available --repo=ryoku --qf %{name}\t%{epoch}:%{version}-%{release}\n"
			}
			if err := app.RepoSync(false); err != nil {
				t.Fatal(err)
			}
			if _, err := app.RepoPackages(); err != nil {
				t.Fatal(err)
			}
			got := []string{argv(runner.commands[0]), argv(runner.commands[1])}
			want := []string{
				command + " makecache -y --refresh --repo=ryoku",
				command + query,
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("repo argv = %v, want %v", got, want)
			}
		})
	}
}

func TestDNFStatusUsesRootRefreshedCacheWithoutSudo(t *testing.T) {
	for _, tc := range []struct {
		name     string
		paths    map[string]bool
		command  string
		cacheDir string
		query    string
	}{
		{
			name:     "dnf5",
			paths:    map[string]bool{"dnf5": true},
			command:  "dnf5",
			cacheDir: "/var/cache/libdnf5",
			query:    "repoquery -y --available",
		},
		{
			name:     "dnf4",
			paths:    map[string]bool{"dnf": true},
			command:  "dnf",
			cacheDir: "/var/cache/dnf",
			query:    "repoquery -y",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runner := &fakeRunner{paths: tc.paths, answer: func(command Command) Result {
				if strings.Contains(argv(command), "-C --setopt=cachedir="+tc.cacheDir) {
					return Result{Output: "ryoku-desktop\t0:2.0-1.fc44\n"}
				}
				return Result{Output: "ryoku-desktop\t0:1.0-1.fc44\n"}
			}}
			app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_PKGMGR": "dnf"})
			app.cfg.UID = 1000

			version, err := app.RepoAvailableVersion("ryoku-desktop")
			if err != nil {
				t.Fatal(err)
			}
			if version != "0:2.0-1.fc44" {
				t.Fatalf("available version = %q, want root-refreshed cache version", version)
			}
			want := tc.command + " -C --setopt=cachedir=" + tc.cacheDir + " " + tc.query +
				" --repo=ryoku --qf %{name}\t%{epoch}:%{version}-%{release}\n"
			if len(runner.commands) != 1 || argv(runner.commands[0]) != want {
				t.Fatalf("status commands = %v, want only %q", runner.commands, want)
			}
		})
	}
}

func TestDNFStatusFallsBackWhenSystemCacheIsAbsent(t *testing.T) {
	runner := &fakeRunner{paths: map[string]bool{"dnf5": true}, answer: func(command Command) Result {
		if strings.Contains(argv(command), "-C --setopt=cachedir=/var/cache/libdnf5") {
			return Result{}
		}
		return Result{Output: "ryoku-desktop\t0:1.0-1.fc44\n"}
	}}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_PKGMGR": "dnf"})
	app.cfg.UID = 1000

	version, err := app.RepoAvailableVersion("ryoku-desktop")
	if err != nil {
		t.Fatal(err)
	}
	if version != "0:1.0-1.fc44" {
		t.Fatalf("fallback available version = %q", version)
	}
	if len(runner.commands) != 2 || strings.Contains(argv(runner.commands[1]), "sudo") {
		t.Fatalf("fallback commands = %v, want system cache then ordinary user query", runner.commands)
	}
}

func TestDNFRepoSyncAndInstalledSet(t *testing.T) {
	listing := "up\t0:2.0-1.fc44\ndown\t0:2.0-1.fc44\nequal\t(none):2.0-1.fc44\nabsent\t0:1.0-1.fc44\n"
	runner := &fakeRunner{paths: map[string]bool{"dnf5": true}, answer: func(command Command) Result {
		switch argv(command) {
		case "sudo dnf5 repoquery -y --available --repo=ryoku --qf %{name}\t%{epoch}:%{version}-%{release}\n":
			return Result{Output: listing}
		case "rpm -q --whatprovides --qf %{EPOCHNUM}:%{VERSION}-%{RELEASE}\n up":
			return Result{Output: "0:1.0-1.fc44\n"}
		case "rpm -q --whatprovides --qf %{EPOCHNUM}:%{VERSION}-%{RELEASE}\n down":
			return Result{Output: "0:3.0-1.fc44\n"}
		case "rpm -q --whatprovides --qf %{EPOCHNUM}:%{VERSION}-%{RELEASE}\n equal":
			return Result{Output: "0:2.0-1.fc44\n"}
		case "rpm -q --whatprovides --qf %{EPOCHNUM}:%{VERSION}-%{RELEASE}\n absent":
			return Result{Code: 1}
		default:
			return Result{}
		}
	}}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_PKGMGR": "dnf"})
	app.cfg.UID = 1000
	if err := app.RepoSync(false); err != nil {
		t.Fatal(err)
	}
	if got := argv(runner.commands[0]); got != "dnf5 makecache -y --refresh --repo=ryoku" {
		t.Fatalf("RepoSync argv = %q", got)
	}
	runner.commands = nil

	set, skipped, err := app.RepoInstalledSet(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(set, []string{"equal-0:2.0-1.fc44", "up-0:2.0-1.fc44"}) || skipped != 1 {
		t.Fatalf("ordinary set = %v, skipped = %d", set, skipped)
	}
	for _, command := range runner.commands {
		if strings.Contains(argv(command), "unserved") {
			t.Fatalf("unserved package was queried: %q", argv(command))
		}
	}

	set, skipped, err = app.RepoInstalledSet(true, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"down-0:2.0-1.fc44", "equal-0:2.0-1.fc44", "up-0:2.0-1.fc44"}
	if !reflect.DeepEqual(set, want) || skipped != 0 {
		t.Fatalf("channel-move set = %v, skipped = %d, want %v", set, skipped, want)
	}
}

// Testing boxes carry 0:1.11.x from before VERSION named the next release; the
// epoch-1 1.0.9 build must read as an upgrade, not a package to hold back.
func TestDNFInstalledSetTakesEpochOverResetVersion(t *testing.T) {
	const served = "1:1.0.9.r6200.gbbbbbbb-1.fc44"
	installed := map[string]string{"testing": "0:1.11.4.r6100.gaaaaaaa-1.fc44", "stable": "0:1.0.8.r6060.g2befae3-1.fc44"}
	runner := &fakeRunner{paths: map[string]bool{"dnf5": true}, answer: func(command Command) Result {
		const query = "rpm -q --whatprovides --qf %{EPOCHNUM}:%{VERSION}-%{RELEASE}\n "
		switch line := argv(command); {
		case line == "sudo dnf5 repoquery -y --available --repo=ryoku --qf %{name}\t%{epoch}:%{version}-%{release}\n":
			return Result{Output: "testing\t" + served + "\nstable\t" + served + "\n"}
		case strings.HasPrefix(line, query):
			return Result{Output: installed[strings.TrimPrefix(line, query)] + "\n"}
		default:
			return Result{}
		}
	}}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_PKGMGR": "dnf"})
	app.cfg.UID = 1000
	set, skipped, err := app.RepoInstalledSet(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"stable-" + served, "testing-" + served}
	if !reflect.DeepEqual(set, want) || skipped != 0 {
		t.Fatalf("set = %v, skipped = %d, want %v and nothing held back", set, skipped, want)
	}
}

func TestDNFInstalledSetReadsFirstProvideLine(t *testing.T) {
	const version = "0:0.6.10-1.fc44"
	runner := &fakeRunner{paths: map[string]bool{"dnf5": true}, answer: func(command Command) Result {
		switch argv(command) {
		case "sudo dnf5 repoquery -y --available --repo=ryoku --qf %{name}\t%{epoch}:%{version}-%{release}\n":
			return Result{Output: "gpk\t" + version + "\n"}
		case "rpm -q --whatprovides --qf %{EPOCHNUM}:%{VERSION}-%{RELEASE}\n gpk":
			return Result{Output: version + "\n" + version + "\n"}
		default:
			return Result{}
		}
	}}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_PKGMGR": "dnf"})
	app.cfg.UID = 1000
	set, skipped, err := app.RepoInstalledSet(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(set, []string{"gpk-" + version}) || skipped != 0 {
		t.Fatalf("set = %v, skipped = %d, want gpk updated and nothing held back", set, skipped)
	}
}

func TestDNFRepoInstalledSetIncludesUpToDatePackages(t *testing.T) {
	const version = "0:2.0-1.fc44"
	runner := &fakeRunner{paths: map[string]bool{"dnf5": true}, answer: func(command Command) Result {
		switch argv(command) {
		case "sudo dnf5 repoquery -y --available --repo=ryoku --qf %{name}\t%{epoch}:%{version}-%{release}\n":
			return Result{Output: "ryoku\t" + version + "\n"}
		case "rpm -q --whatprovides --qf %{EPOCHNUM}:%{VERSION}-%{RELEASE}\n ryoku":
			return Result{Output: version + "\n"}
		default:
			return Result{}
		}
	}}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_PKGMGR": "dnf"})
	app.cfg.UID = 1000
	set, skipped, err := app.RepoInstalledSet(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(set, []string{"ryoku-" + version}) || skipped != 0 {
		t.Fatalf("up-to-date set = %v, skipped = %d", set, skipped)
	}
}

func TestDNFInstalledSetUsesTransactionMetadataCache(t *testing.T) {
	const (
		oldVersion = "0:0.95.8-1.fc44"
		newVersion = "0:0.95.9-1.fc44"
	)
	runner := &fakeRunner{paths: map[string]bool{"dnf5": true}, answer: func(command Command) Result {
		switch argv(command) {
		case "dnf5 repoquery -y --available --repo=ryoku --qf %{name}\t%{epoch}:%{version}-%{release}\n":
			return Result{Output: "ryoku-desktop\t" + oldVersion + "\n"}
		case "sudo dnf5 repoquery -y --available --repo=ryoku --qf %{name}\t%{epoch}:%{version}-%{release}\n":
			return Result{Output: "ryoku-desktop\t" + newVersion + "\n"}
		case "rpm -q --whatprovides --qf %{EPOCHNUM}:%{VERSION}-%{RELEASE}\n ryoku-desktop":
			return Result{Output: oldVersion + "\n"}
		default:
			return Result{Code: 1}
		}
	}}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_PKGMGR": "dnf"})
	app.cfg.UID = 1000

	set, skipped, err := app.RepoInstalledSet(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"ryoku-desktop-" + newVersion}; !reflect.DeepEqual(set, want) || skipped != 0 {
		t.Fatalf("installed set = %v, skipped = %d, want %v from root's refreshed metadata", set, skipped, want)
	}
	if got := argv(runner.commands[0]); !strings.HasPrefix(got, "sudo dnf5 repoquery ") {
		t.Fatalf("repository decision used %q, want the root DNF cache used by the transaction", got)
	}
}

const testUniversalPublicKeyPEM = "-----BEGIN PUBLIC KEY-----\n" +
	"MIICIjANBgkqhkiG9w0BAQEFAAOCAg8AMIICCgKCAgEA2iVHIeiYEKOsPf9z6PrC\n" +
	"AQ67Q9etKXZod4Z2gT2RHVJOo4/jRLetj80mRpjrYjBkkc/e/sWzg9mcWLAEexnG\n" +
	"6CP1272zUi1/QgjTnGKbolgPsTCD2dVIDVEtK+93X1RrlJpVvH9KiBe90yongRlj\n" +
	"CyzAJAs3gbF+zInwBTEyUexrjk8ASB6VIbXufKSoaE0B9KFd+q78t2Dtntx5AJQg\n" +
	"vTGekcyBblJwcLr00oN7haOXe5uYzSVY2afYsLhkv72IZXbL4CG1vMWGzXwVTpSG\n" +
	"OdWBm5Jt/pBl4Qbytcv0/SmUBTeVyz+4/iKtzOP/fS89eIa1LRTMkdACbBKOF/as\n" +
	"OE/J2YI9SP4HQ5Trn/LuWw47EYIhoImYCEeKIahxKgTL2U3mn2dxvocW086aI3mS\n" +
	"hrVp4NUXLEHxfSOh24AQTona42r48hVKGbtZH+7Su/wt+RVrbjKnzsAudxT8SVWD\n" +
	"RCqqpdyCXkaUpS4nK9N9EMdv2gExg874t/SD1a9adBoo3h0IM71RBq7MhbNbZ2Ik\n" +
	"SNrCUAtoP1MUf1warTZ0hndTupoliTlF8Q5HyWfAb30xtzcsPHYlnnzMfjf4SMmz\n" +
	"fp6OM3MqaOYwTzdzQuHQv+GIQuT7OxtDH9+DhichChiLU/Dg+a/Hu7ALhVUuloGR\n" +
	"7BT90tmK84oWcnvQ4oJ2tYUCAwEAAQ==\n" +
	"-----END PUBLIC KEY-----\n"

func testUniversalPlist() []byte {
	encoded := base64.StdEncoding.EncodeToString([]byte(testUniversalPublicKeyPEM))
	return []byte("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n" +
		"<plist version=\"1.0\"><dict>\n" +
		"<key>public-key</key>\n" +
		"<data>" + encoded + "</data>\n" +
		"<key>signature-by</key><string>UniversalRepository</string>\n" +
		"</dict></plist>\n")
}

func isolatedXBPSSyncRoot(command Command) string {
	for i := 0; i+1 < len(command.Args); i++ {
		if command.Args[i] == "-r" {
			return command.Args[i+1]
		}
	}
	return ""
}

func TestRepoEnableTerraInstallsReleasePackage(t *testing.T) {
	keyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/terra44/key.asc" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte("-----BEGIN PGP PUBLIC KEY BLOCK-----\ntest\n-----END PGP PUBLIC KEY BLOCK-----\n"))
	}))
	defer keyServer.Close()

	osRelease := filepath.Join(t.TempDir(), "os-release")
	if err := os.WriteFile(osRelease, []byte("ID=fedora\nVERSION_ID=44\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	runner := &fakeRunner{paths: map[string]bool{"dnf5": true}, answer: func(command Command) Result {
		switch command.Name {
		case "rpm":
			if len(command.Args) > 0 && command.Args[0] == "-q" {
				return Result{Code: 1}
			}
			return Result{}
		case "gpg":
			for _, arg := range command.Args {
				if arg == "--list-keys" {
					return Result{Output: "pub:::::::::\nfpr:::::::::" + terraKeyFingerprints["44"] + ":\n"}
				}
			}
			return Result{}
		}
		return Result{}
	}}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_PKGMGR": "dnf"})
	app.cfg.HTTPClient = keyServer.Client()
	app.cfg.TerraKeyBaseURL = keyServer.URL
	app.cfg.OSReleasePath = osRelease
	if code := app.Repo([]string{"enable", "terra"}); code != ExitOK {
		t.Fatalf("enable terra = %d, want %d", code, ExitOK)
	}
	joined := []string{}
	imported := false
	installed := false
	for _, c := range runner.commands {
		line := argv(c)
		joined = append(joined, line)
		if strings.Contains(line, "--nogpgcheck") {
			t.Fatalf("terra install bypassed GPG checks: %q", line)
		}
		if c.Name == "rpm" && len(c.Args) >= 2 && c.Args[0] == "--import" {
			imported = true
		}
		if c.Name == "dnf5" && strings.Contains(line, "terra-release") &&
			strings.Contains(line, "--setopt=terra.gpgcheck=1") &&
			strings.Contains(line, "https://repos.fyralabs.com/terra44") {
			installed = true
		}
	}
	if !imported || !installed {
		t.Fatalf("commands = %v, want verified rpm --import and gpg-checked dnf5 install", joined)
	}
}

func TestRepoEnableTerraFailsClosedWithoutPinnedKey(t *testing.T) {
	osRelease := filepath.Join(t.TempDir(), "os-release")
	if err := os.WriteFile(osRelease, []byte("ID=fedora\nVERSION_ID=99\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{paths: map[string]bool{"dnf5": true}, answer: func(command Command) Result {
		if command.Name == "rpm" {
			return Result{Code: 1}
		}
		return Result{}
	}}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_PKGMGR": "dnf"})
	app.cfg.OSReleasePath = osRelease
	if code := app.Repo([]string{"enable", "terra"}); code == ExitOK {
		t.Fatal("unpinned Fedora release was accepted")
	}
	for _, c := range runner.commands {
		if c.Name == "dnf5" {
			t.Fatalf("dnf5 ran without pinned key: %q", argv(c))
		}
	}
}

func TestRepoEnableTerraRejectsMismatchedFingerprint(t *testing.T) {
	keyServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("key"))
	}))
	defer keyServer.Close()

	osRelease := filepath.Join(t.TempDir(), "os-release")
	if err := os.WriteFile(osRelease, []byte("ID=fedora\nVERSION_ID=44\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{paths: map[string]bool{"dnf5": true}, answer: func(command Command) Result {
		switch command.Name {
		case "rpm":
			return Result{Code: 1}
		case "gpg":
			for _, arg := range command.Args {
				if arg == "--list-keys" {
					return Result{Output: "pub:::::::::\nfpr:::::::::0000000000000000000000000000000000000000:\n"}
				}
			}
		}
		return Result{}
	}}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_PKGMGR": "dnf"})
	app.cfg.HTTPClient = keyServer.Client()
	app.cfg.TerraKeyBaseURL = keyServer.URL
	app.cfg.OSReleasePath = osRelease
	if code := app.Repo([]string{"enable", "terra"}); code == ExitOK {
		t.Fatal("mismatched Terra fingerprint was accepted")
	}
	for _, c := range runner.commands {
		if c.Name == "dnf5" || (c.Name == "rpm" && len(c.Args) > 0 && c.Args[0] == "--import") {
			t.Fatalf("unexpected rpm/dnf call on fingerprint mismatch: %q", argv(c))
		}
	}
}

func TestRepoEnableTerraAlreadyEnabled(t *testing.T) {
	runner := &fakeRunner{answer: func(command Command) Result { return Result{} }}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_PKGMGR": "dnf"})
	if code := app.Repo([]string{"enable", "terra"}); code != ExitOK {
		t.Fatalf("enable terra (installed) = %d, want %d", code, ExitOK)
	}
	for _, c := range runner.commands {
		if strings.Contains(argv(c), "install") {
			t.Fatalf("already-enabled terra ran %q", argv(c))
		}
	}
}

func TestRepoEnableUniversalOffline(t *testing.T) {
	for _, tc := range []struct {
		name, manager    string
		body             []byte
		extraKey, wantOK bool
	}{
		{"pinned", "xbps", testUniversalPlist(), false, true},
		{"wrong-manager", "dnf", testUniversalPlist(), false, false},
		{"forged", "xbps", []byte("untrusted"), false, false},
		{"missing", "xbps", nil, false, false},
		{"extra", "xbps", testUniversalPlist(), true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src, target := t.TempDir(), t.TempDir()
			key := universalRepoFingerprint + ".plist"
			if tc.body != nil {
				if err := os.WriteFile(filepath.Join(src, key), tc.body, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if tc.extraKey {
				if err := os.WriteFile(filepath.Join(src, "other.plist"), tc.body, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			runner := &fakeRunner{}
			app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_PKGMGR": tc.manager})
			app.cfg.XBPSConfigDir = filepath.Join(target, "conf")
			app.cfg.XBPSKeyDir = filepath.Join(target, "keys")
			code := app.Repo([]string{"enable", "universal", "--offline-key-dir", src})
			if (code == ExitOK) != tc.wantOK || len(runner.commands) != 0 {
				t.Fatalf("exit = %d, commands = %v", code, runner.commands)
			}
			if !tc.wantOK {
				if entries, err := os.ReadDir(target); err != nil || len(entries) != 0 {
					t.Fatalf("failed verification touched the target: %v, %v", entries, err)
				}
				return
			}
			for path, want := range map[string]string{
				filepath.Join(app.cfg.XBPSKeyDir, key):                       string(testUniversalPlist()),
				filepath.Join(app.cfg.XBPSConfigDir, "ryoku-universal.repo"): "repository=" + universalRepoURL + "\n",
			} {
				if got, err := os.ReadFile(path); err != nil || string(got) != want {
					t.Errorf("%s = %q, %v", path, got, err)
				}
			}
		})
	}
}

func TestRepoEnableUniversalWritesOptInAndSyncs(t *testing.T) {
	dir := t.TempDir()
	keys := filepath.Join(t.TempDir(), "keys")
	closed := strings.NewReader("")
	runner := &fakeRunner{answer: func(command Command) Result {
		if command.Name == "xbps-install" {
			if root := isolatedXBPSSyncRoot(command); root != "" {
				if !reflect.DeepEqual(command.Args, []string{"-r", root, "-i", "--repository=" + universalRepoURL, "-Sy"}) {
					t.Fatalf("unexpected isolated sync: %v", command.Args)
				}
				if answer, err := io.ReadAll(command.Stdin); err != nil || string(answer) != "y\n" {
					t.Fatalf("isolated key import input = %q, %v", answer, err)
				}
				_ = os.WriteFile(filepath.Join(root, "var", "db", "xbps", "keys", universalRepoFingerprint+".plist"), testUniversalPlist(), 0o644)
			} else if answer, err := io.ReadAll(command.Stdin); err != nil || len(answer) != 0 {
				t.Fatal("host sync must never answer signing key prompts automatically")
			}
		}
		return Result{}
	}}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_PKGMGR": "xbps"})
	app.cfg.Stdin = closed
	app.cfg.XBPSConfigDir = dir
	app.cfg.XBPSKeyDir = keys
	if code := app.Repo([]string{"enable", "universal"}); code != ExitOK {
		t.Fatalf("enable universal = %d, want %d", code, ExitOK)
	}
	if files, err := filepath.Glob(filepath.Join(dir, "*.conf")); err != nil || len(files) != 0 {
		t.Fatalf("enabled a third-party repository ahead of shipped mirrors: %v, %v", files, err)
	}
	if !app.universalRepoEnabled() {
		t.Fatal("UniversalRepository opt-in not detected")
	}
	body, err := os.ReadFile(filepath.Join(dir, "ryoku-universal.repo"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "repository=https://universalrepo.pages.dev/void\n" {
		t.Fatalf("conf = %q", body)
	}
	if _, err := os.Stat(filepath.Join(keys, universalRepoFingerprint+".plist")); err != nil {
		t.Fatalf("verified key plist not installed: %v", err)
	}
	isolatedSync := false
	finalSync := false
	for _, c := range runner.commands {
		line := argv(c)
		if c.Name == "xbps-install" && isolatedXBPSSyncRoot(c) != "" &&
			strings.Contains(line, " -i ") &&
			strings.Contains(line, "--repository="+universalRepoURL) {
			isolatedSync = true
		}
		if line == "xbps-install -S" {
			finalSync = true
		}
	}
	if !isolatedSync || !finalSync {
		t.Fatalf("sync commands = %v, want isolated -i -Sy and final -S", runner.commands)
	}
	if code := app.Repo([]string{"enable", "terra"}); code == ExitOK {
		t.Fatal("terra on an XBPS host was accepted")
	}
	if code := app.Repo([]string{"enable", "nope"}); code != ExitUsage {
		t.Fatalf("unknown repo = %d, want %d", code, ExitUsage)
	}
}

func TestRepoEnableTerraInstalledButDisabled(t *testing.T) {
	runner := &fakeRunner{paths: map[string]bool{"dnf5": true}, answer: func(command Command) Result {
		switch command.Name {
		case "rpm":
			return Result{}
		case "dnf5":
			if len(command.Args) > 0 && command.Args[0] == "repolist" {
				return Result{Output: "fedora\nupdates\n"}
			}
			return Result{}
		}
		return Result{}
	}}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_PKGMGR": "dnf"})
	if code := app.Repo([]string{"enable", "terra"}); code != ExitOK {
		t.Fatalf("enable terra (disabled) = %d, want %d", code, ExitOK)
	}
	found := false
	for _, c := range runner.commands {
		if argv(c) == "dnf5 config-manager setopt terra.enabled=1" {
			found = true
		}
		if strings.Contains(argv(c), "install") && strings.Contains(argv(c), "terra-release") {
			t.Fatalf("disabled-but-installed terra reinstalled instead of enabling: %q", argv(c))
		}
	}
	if !found {
		t.Fatalf("setopt not run: %v", runner.commands)
	}
}

func TestRepoEnableUniversalCreatesMissingDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "absent", "xbps.d")
	keys := filepath.Join(t.TempDir(), "keys")
	runner := &fakeRunner{answer: func(command Command) Result {
		if command.Name == "xbps-install" {
			if root := isolatedXBPSSyncRoot(command); root != "" {
				_ = os.WriteFile(filepath.Join(root, "var", "db", "xbps", "keys", universalRepoFingerprint+".plist"), testUniversalPlist(), 0o644)
			}
		}
		return Result{}
	}}
	app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_PKGMGR": "xbps"})
	app.cfg.XBPSConfigDir = dir
	app.cfg.XBPSKeyDir = keys
	if code := app.Repo([]string{"enable", "universal"}); code != ExitOK {
		t.Fatalf("enable universal (no dir) = %d, want %d", code, ExitOK)
	}
	body, err := os.ReadFile(filepath.Join(dir, "ryoku-universal.repo"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "repository=https://universalrepo.pages.dev/void\n" {
		t.Fatalf("conf = %q", body)
	}
}

func TestRepoEnableUniversalRejectsWrongOrForgedKey(t *testing.T) {
	otherKey := filepath.Join(t.TempDir(), "other.plist")
	_ = os.WriteFile(otherKey, []byte("other"), 0o644)

	for _, tc := range []struct {
		name     string
		filename string
		body     []byte
	}{
		{
			name:     "wrong fingerprint",
			filename: "00:11:22:33:44:55:66:77:88:99:aa:bb:cc:dd:ee:ff.plist",
			body:     testUniversalPlist(),
		},
		{
			name:     "matching filename but wrong public key bytes",
			filename: universalRepoFingerprint + ".plist",
			body:     []byte("<plist><dict><key>public-key</key><data>" + base64.StdEncoding.EncodeToString([]byte("-----BEGIN PUBLIC KEY-----\nAAAA\n-----END PUBLIC KEY-----\n")) + "</data></dict></plist>"),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			keys := filepath.Join(dir, "keys")
			if err := os.MkdirAll(keys, 0o755); err != nil {
				t.Fatal(err)
			}
			// A pre-existing key in the global keyring must neither satisfy nor be removed by the check.
			existing := filepath.Join(keys, universalRepoFingerprint+".plist")
			if err := os.WriteFile(existing, []byte("existing"), 0o644); err != nil {
				t.Fatal(err)
			}
			runner := &fakeRunner{answer: func(command Command) Result {
				if command.Name == "xbps-install" {
					if root := isolatedXBPSSyncRoot(command); root != "" {
						_ = os.WriteFile(filepath.Join(root, "var", "db", "xbps", "keys", tc.filename), tc.body, 0o644)
					}
				}
				return Result{}
			}}
			app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_PKGMGR": "xbps"})
			conf := filepath.Join(dir, "xbps.d")
			app.cfg.XBPSConfigDir = conf
			app.cfg.XBPSKeyDir = keys
			if code := app.Repo([]string{"enable", "universal"}); code == ExitOK {
				t.Fatal("untrusted signing key was accepted")
			}
			if _, err := os.Stat(filepath.Join(conf, "ryoku-universal.repo")); !os.IsNotExist(err) {
				t.Fatalf("repository config written despite rejected key: %v", err)
			}
			if got, err := os.ReadFile(existing); err != nil || string(got) != "existing" {
				t.Fatalf("pre-existing global keyring file was altered: %q, %v", got, err)
			}
		})
	}
	_ = otherKey
}

// A host that trusted the retired key gets the new one before its sync, and a
// key that does not match the pin changes nothing.
func TestRepoSyncRenewsUniversalKey(t *testing.T) {
	for _, tc := range []struct {
		name       string
		enabled    bool
		has, serve string
		want       []string
		probed     bool
	}{
		{"retired key", true, universalRepoRetiredFingerprint, universalRepoFingerprint, []string{universalRepoFingerprint}, true},
		{"both keys", true, universalRepoRetiredFingerprint + " " + universalRepoFingerprint, "", []string{universalRepoFingerprint}, false},
		{"unknown key served", true, universalRepoRetiredFingerprint, "00:11", []string{universalRepoRetiredFingerprint}, true},
		{"repository not in use", false, universalRepoRetiredFingerprint, "", []string{universalRepoRetiredFingerprint}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			probed, synced := false, false
			runner := &fakeRunner{answer: func(command Command) Result {
				if root := isolatedXBPSSyncRoot(command); root != "" {
					probed = true
					_ = os.WriteFile(filepath.Join(root, "var", "db", "xbps", "keys", tc.serve+".plist"), testUniversalPlist(), 0o644)
				} else if argv(command) == "xbps-install -S" {
					synced = true
				}
				return Result{}
			}}
			app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_PKGMGR": "xbps"})
			app.cfg.XBPSConfigDir, app.cfg.XBPSKeyDir = t.TempDir(), t.TempDir()
			if tc.enabled {
				_ = os.WriteFile(filepath.Join(app.cfg.XBPSConfigDir, universalRepoFile), []byte("repository="+universalRepoURL+"\n"), 0o644)
			}
			for _, name := range strings.Fields(tc.has) {
				_ = os.WriteFile(filepath.Join(app.cfg.XBPSKeyDir, name+".plist"), []byte("key"), 0o644)
			}
			if err := app.RepoSync(false); err != nil || !synced {
				t.Fatalf("sync = %v, ran %v", err, synced)
			}
			entries, _ := os.ReadDir(app.cfg.XBPSKeyDir)
			var got []string
			for _, entry := range entries {
				got = append(got, strings.TrimSuffix(entry.Name(), ".plist"))
			}
			if !reflect.DeepEqual(got, tc.want) || probed != tc.probed {
				t.Fatalf("keys = %v, want %v, probed %v", got, tc.want, probed)
			}
		})
	}
}

// xbpsKeyRecord is what XBPS prints for a repository signed with a key this system
// does not have, given no input, as recorded: the repository lines and the
// fingerprint on stdout, the question and its failure on stderr. Two other
// repositories are quoted in the same run, so reading the address from the wrong
// line shows up here.
func xbpsKeyRecord(address string) (stdout, stderr string) {
	const newRepo = "http://127.0.0.1:8001/new"
	out := "[*] Updating repository `" + newRepo + "/x86_64-repodata' ...\n" +
		"[*] Updating repository `" + address + "/x86_64-repodata' ...\n" +
		"x86_64-repodata: [1010B 100%] 161MB/s ETA: 00m00s\n" +
		"x86_64-repodata: 1010B [avg rate: 161MB/s]\n" +
		"[*] Updating repository `https://repo-default.voidlinux.org/current/x86_64-repodata' ...\n" +
		"`" + address + "' repository has been RSA signed by \"third-b\"\n" +
		"Fingerprint: c0:71:4f:d3:e8:bb:15:82:76:d9:bf:8c:be:d5:db:fe\n"
	return out, "Do you want to import this public key? [Y/n] ERROR: Failed to import pubkey from " +
		address + ": Resource temporarily unavailable\n"
}

// ryoku update hides XBPS's output, so a question about a new key must never
// wait there: the sync gives XBPS no input and says what happened.
func TestRepoSyncStopsAtUnknownKey(t *testing.T) {
	const other = "http://127.0.0.1:8001/other"
	record, ask := xbpsKeyRecord(other)
	for _, tc := range []struct {
		name    string
		out     string
		errs    string
		code    int
		address string // what the sentence must name, "" when nothing can be read
	}{
		{"the record", record, ask, ExitUnknownKey, other},
		{"the question alone", "", ask, ExitUnknownKey, ""},
		{"a repository that is only away", "", "ERROR: [reposync] failed to fetch file `https://example.org/void': Not Found", ExitFailure, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, errs := tc.out, tc.errs
			runner := &fakeRunner{answer: func(command Command) Result {
				if argv(command) != "xbps-install -S" {
					return Result{}
				}
				if in, err := io.ReadAll(command.Stdin); err != nil || len(in) != 0 {
					t.Errorf("XBPS can read %q, %v", in, err)
				}
				fmt.Fprint(command.Stdout, out)
				fmt.Fprint(command.Stderr, errs)
				return Result{Code: 1}
			}}
			app, _, stderr := testApp(runner, map[string]string{"RYOKU_HOST_PKGMGR": "xbps"})
			app.cfg.Stdin = strings.NewReader("y\n")
			app.cfg.XBPSConfigDir, app.cfg.XBPSKeyDir = t.TempDir(), t.TempDir()
			isolateShipped(t, app)
			if code := app.Repo([]string{"sync"}); code != tc.code {
				t.Errorf("exit %d, want %d: %s", code, tc.code, stderr)
			}
			if tc.address == "" {
				if named := strings.Contains(stderr.String(), "has a new signing key"); named != (tc.code == ExitUnknownKey) {
					t.Errorf("said %q", stderr)
				}
				return
			}
			if !strings.Contains(stderr.String(), "The package repository "+tc.address+" has a new signing key") {
				t.Errorf("said:\n%s\nwant it to name %s", stderr, tc.address)
			}
		})
	}
}

// The repository line and the question do not share a stream, and the address is
// only as trustworthy as XBPS printed it.
func TestUnknownKeyAddress(t *testing.T) {
	const other = "http://127.0.0.1:8001/other"
	out, errs := xbpsKeyRecord(other)
	for _, tc := range []struct {
		said string
		want string
	}{
		{out + errs, other},
		{errs, ""},
		// Only XBPS's own spelling counts: a straight quote opens the address.
		{strings.Replace(out, "`"+other+"' repository", "'"+other+"' repository", 1) + errs, ""},
		// A control character, a quote or a sign only a terminal acts on must not
		// reach a person or a shell.
		{strings.ReplaceAll(out, other, "http://x/o\"the\r\\\x01repo") + errs, "http://x/othe\\repo"},
		{strings.ReplaceAll(out, other, "http://x/\u202e\u0085\u009b\u2066repo") + errs, "http://x/repo"},
	} {
		if got := UnknownKeyAddress(tc.said); got != tc.want {
			t.Errorf("%q gives %q, want %q", tc.said, got, tc.want)
		}
	}
}

// Every xbps-install Ryoku runs itself takes no input, so a key this system does
// not have stops with the sentence instead of waiting for an answer nobody sees.
// One row per call, as in ryoku update, ryoku doctor and a deploy.
func TestXBPSInstallNeverWaitsOnAKey(t *testing.T) {
	const other = "http://127.0.0.1:8001/other"
	record, ask := xbpsKeyRecord(other)
	signed := "`" + other + "' repository has been RSA signed by \"third-b\""
	for _, tc := range []struct {
		name string
		run  func(*App) int
		argv string
	}{
		{"repo sync", func(a *App) int { return a.Repo([]string{"sync"}) }, "xbps-install -S"},
		{"pkg upgrade", func(a *App) int { return a.Package([]string{"install", "--upgrade", "combo"}) }, "xbps-install -Syu void-a void-b"},
		{"pkg install", func(a *App) int { return a.Package([]string{"install", "combo", "identity"}) }, "xbps-install -Sy void-b identity"},
		{"enablers", func(a *App) int { return a.ensureXBPSEnablers([]string{"void-enabler"}) }, "xbps-install -Sy void-enabler"},
		{"universal opt-in", func(a *App) int { return a.enableUniversalRepo() }, "xbps-install -S"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runner := &fakeRunner{answer: func(command Command) Result {
				if argv(command) == "xbps-query void-a" {
					return Result{}
				}
				if command.Name == "xbps-query" {
					return Result{Code: 1}
				}
				if command.Name != "xbps-install" {
					return Result{}
				}
				// The opt-in imports its own key into an empty root and answers for
				// that root alone; it is not a call that can wait on a person.
				if root := isolatedXBPSSyncRoot(command); root != "" {
					_ = os.WriteFile(filepath.Join(root, "var", "db", "xbps", "keys", universalRepoFingerprint+".plist"), testUniversalPlist(), 0o644)
					return Result{}
				}
				if argv(command) != tc.argv {
					return Result{}
				}
				if in, err := io.ReadAll(command.Stdin); err != nil || len(in) != 0 {
					t.Errorf("%s could read input %q, %v", argv(command), in, err)
				}
				// XBPS puts the line naming the repository on stdout and its question
				// on stderr.
				fmt.Fprint(command.Stdout, record)
				fmt.Fprint(command.Stderr, ask)
				return Result{Code: 1}
			}}
			app, stdout, stderr := testApp(runner, map[string]string{"RYOKU_HOST_PKGMGR": "xbps", "RYOKU_HOST_PKG_TABLE": packageFixture(t)})
			app.cfg.Stdin = strings.NewReader("y\n")
			app.cfg.XBPSConfigDir, app.cfg.XBPSKeyDir = t.TempDir(), t.TempDir()
			isolateShipped(t, app)
			conf := filepath.Join(app.cfg.XBPSConfigDir, "99-other.conf")
			if err := os.WriteFile(conf, []byte("repository="+other+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if code := tc.run(app); code != ExitUnknownKey {
				t.Fatalf("exit %d, want %d: %s", code, ExitUnknownKey, stderr)
			}
			// One line must reach one stream, or a terminal reads it twice and an
			// error arrives where the progress belongs.
			if got := strings.Count(stdout.String(), signed); got != 1 {
				t.Errorf("stdout said the repository line %d times, want once:\n%s", got, stdout)
			}
			if strings.Contains(stderr.String(), signed) {
				t.Errorf("the repository line reached stderr, want it only on stdout:\n%s", stderr)
			}
			if got := strings.Count(stderr.String(), ask); got != 1 {
				t.Errorf("stderr said the question %d times, want once:\n%s", got, stderr)
			}
			if strings.Contains(stdout.String(), ask) {
				t.Errorf("the question reached stdout, want it only on stderr:\n%s", stdout)
			}
			want := "The package repository " + other + " has a new signing key, so this stopped. Run sudo xbps-install -S to see the key's fingerprint, and type y only if the repository publishes the same one. To update without this repository, remove " + conf + ", then update again."
			if got := stderr.String(); !strings.Contains(got, want) {
				t.Errorf("said:\n%s\nwant it to contain:\n%s", got, want)
			}
		})
	}
}

// isolateShipped gives an app a shipped config folder of its own, so no test
// reads this PC's /usr/share/xbps.d.
func isolateShipped(t *testing.T, app *App) string {
	t.Helper()
	app.cfg.XBPSShippedConfig = filepath.Join(t.TempDir(), xbpsRepoConfig)
	return app.cfg.XBPSShippedConfig
}

// The way out is only offered for a repository that is not Ryoku's own: a box
// without it gets no updates at all, however the channel or the pin reads. Where
// the file sits decides what a person is told to do about it.
func TestUnknownKeyKeepsRyokuRepo(t *testing.T) {
	const (
		other = "http://127.0.0.1:8001/other"
		pin   = "https://mirror.example/pin"
		void  = "https://repo-default.voidlinux.org/current"
		cost  = "The packages from it (Umbriel, its portal, the CachyOS kernel) then get no updates until you add it again with sudo ryoku-host repo enable universal. That command works only once Ryoku knows the new key."
	)
	for _, tc := range []struct {
		name    string
		address string
		line    string // how the file names it, "" for the plain spelling
		file    string // the file that names it, "" for none
		shipped bool   // the file sits in the folder a package writes in
		masked  bool   // an empty file of the same name stands in the other folder
		ends    string // here, shipped or nowhere: which way out the sentence gives
	}{
		{"a channel of the base", XBPSRepoBase + "/channels/testing", "", "", false, false, "own"},
		{"a pinned mirror", pin, "", xbpsRepoConfig, false, false, "own"},
		{"Void's main, shipped", void, "", "00-repository-main.conf", true, false, "own"},
		{"Void's nonfree, shipped", void + "/nonfree", "", "10-repository-nonfree.conf", true, false, "own"},
		{"a person's mirror in Void's file", other, "", "00-repository-main.conf", false, false, "own"},
		{"a Void host in a person's file", void, "", "90-mirror.conf", false, false, "own"},
		{"a Void host no file names", void, "", "", false, false, "own"},
		{"a host that starts like Void", "https://voidlinux.org.evil.example/x", "", "99-other.conf", false, false, "here"},
		{"a host that ends like Void", "https://evilvoidlinux.org/x", "", "99-other.conf", false, false, "here"},
		{"a third party here", other, "", "99-other.conf", false, false, "here"},
		{"the universal file here", other, "", universalRepoFile, false, false, "here"},
		{"spaces around the sign", other, "repository = " + other, "99-spaced.conf", false, false, "here"},
		{"a third party a package shipped", other, "", "30-third.conf", true, false, "shipped"},
		{"a shipped file masked by one here", other, "", "30-third.conf", true, true, "nowhere"},
		{"a file XBPS does not read", other, "", "99-other.conf.bak", false, false, "nowhere"},
		{"another .repo file here", other, "", "mine.repo", false, false, "nowhere"},
		{"no file names it", other, "", "", false, false, "nowhere"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, _, _ := testApp(&fakeRunner{}, map[string]string{"RYOKU_HOST_PKGMGR": "xbps"})
			app.cfg.XBPSConfigDir, app.cfg.XBPSKeyDir = t.TempDir(), t.TempDir()
			shipped := isolateShipped(t, app)
			line := "repository=" + tc.address + "\n"
			if tc.line != "" {
				line = tc.line + "\n"
			}
			folder := app.cfg.XBPSConfigDir
			if tc.shipped {
				folder = filepath.Dir(shipped)
			}
			if tc.file != "" {
				if err := os.WriteFile(filepath.Join(folder, tc.file), []byte(line), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if tc.masked {
				if err := os.WriteFile(filepath.Join(app.cfg.XBPSConfigDir, tc.file), nil, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			said := app.UnknownKey(tc.address).Error()
			if !strings.Contains(said, tc.address) || !strings.Contains(said, "sudo xbps-install -S") {
				t.Errorf("%q neither names the repository nor the command", said)
			}
			if !strings.HasPrefix(said, "The package repository ") {
				t.Errorf("%q", said)
			}
			path := filepath.Join(folder, tc.file)
			switch tc.ends {
			case "own":
				if !strings.HasSuffix(said, "publishes the same one.") {
					t.Errorf("%q offers to remove the repository Ryoku updates from", said)
				}
				if strings.Contains(said, "remove") || strings.Contains(said, "empty file") || strings.Contains(said, "could not find") {
					t.Errorf("%q gives a way out of a repository that has to stay", said)
				}
			case "here":
				want := "To update without this repository, remove " + path + ", then update again."
				if tc.file == universalRepoFile {
					want += " " + cost
				}
				if !strings.HasSuffix(said, want) {
					t.Errorf("%q does not end with %q", said, want)
				}
				if strings.Contains(said, "empty file") {
					t.Errorf("%q treats a file a person can take out as packaged", said)
				}
			case "shipped":
				want := "It is named in " + path + ", which belongs to a package. To update without it, put an empty file of the same name in " + app.cfg.XBPSConfigDir + ", then update again."
				if !strings.Contains(said, want) {
					t.Errorf("%q does not say %q", said, want)
				}
				if strings.Contains(said, "remove "+path) {
					t.Errorf("%q tells a person to take out a file a package owns", said)
				}
			default:
				want := "Ryoku could not find the file that names this repository. XBPS reads " + app.cfg.XBPSConfigDir + " and " + filepath.Dir(shipped) + "."
				if !strings.Contains(said, want) {
					t.Errorf("%q does not say %q", said, want)
				}
				if strings.Contains(said, "remove") || strings.Contains(said, "empty file") {
					t.Errorf("%q gives an instruction about a file it did not find", said)
				}
			}
			if tc.file != universalRepoFile && strings.Contains(said, "repo enable universal") {
				t.Errorf("%q costs UniversalRepository for another file", said)
			}
		})
	}
}

// A new key on the repository Ryoku updates from is never answered with "take it
// out", however that repository is pinned: a box without it gets no updates at all.
func TestUnknownKeyNeverRemovesRyokusOwnRepo(t *testing.T) {
	const pinned = "https://mirror.example/pin"
	for _, tc := range []struct {
		name    string
		address string
		own     string // the file in the XBPS directory that names it, "" for none
		shipped bool   // only the shipped file names it
	}{
		{"pinned in its own conf", pinned, xbpsRepoConfig, false},
		{"only the shipped file", pinned, "", true},
		{"a channel of the base", XBPSRepoBase + "/channels/testing", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			line := "repository=" + tc.address + "\n"
			conf, keys := t.TempDir(), t.TempDir()
			shipped := filepath.Join(t.TempDir(), xbpsRepoConfig)
			if tc.own != "" {
				if err := os.WriteFile(filepath.Join(conf, tc.own), []byte(line), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if tc.shipped {
				if err := os.WriteFile(shipped, []byte(line), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			record, ask := xbpsKeyRecord(tc.address)
			runner := &fakeRunner{answer: func(command Command) Result {
				if argv(command) != "xbps-install -S" {
					return Result{}
				}
				fmt.Fprint(command.Stdout, record)
				fmt.Fprint(command.Stderr, ask)
				return Result{Code: 1}
			}}
			app, _, stderr := testApp(runner, map[string]string{"RYOKU_HOST_PKGMGR": "xbps"})
			app.cfg.XBPSConfigDir, app.cfg.XBPSKeyDir = conf, keys
			app.cfg.XBPSShippedConfig = shipped
			if code := app.Repo([]string{"sync"}); code != ExitUnknownKey {
				t.Fatalf("exit %d, want %d: %s", code, ExitUnknownKey, stderr)
			}
			said := ""
			for _, line := range strings.Split(stderr.String(), "\n") {
				if strings.Contains(line, "signing key") {
					said = line
				}
			}
			if !strings.Contains(said, "The package repository "+tc.address+" has a new signing key") {
				t.Errorf("%q does not name %s", said, tc.address)
			}
			if strings.Contains(said, "remove") || strings.Contains(said, "empty file") || strings.Contains(said, "without this repository") {
				t.Errorf("%q offers a way out that takes a repository away", said)
			}
		})
	}
}

// The search names one .repo file because a shipped .conf includes it by that
// name. The two have to say the same thing, or the file is never found.
func TestUniversalRepoIncludeNamesTheSearchedFile(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "void", "packages", "srcpkgs", "ryoku", "files", "99-ryoku-universal.conf"))
	if err != nil {
		t.Fatal(err)
	}
	want := "include=/etc/xbps.d/" + universalRepoFile
	for _, line := range strings.Split(string(body), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "include=") {
			if got := strings.TrimSpace(line); got != want {
				t.Errorf("the shipped file says %q, want %q", got, want)
			}
			return
		}
	}
	t.Errorf("the shipped file has no include line, want %q", want)
}

func TestUniversalRepoPreservesAdminConfig(t *testing.T) {
	conf, keys := t.TempDir(), t.TempDir()
	app, _, _ := testApp(&fakeRunner{}, map[string]string{"RYOKU_HOST_PKGMGR": "xbps"})
	app.cfg.XBPSConfigDir = conf
	app.cfg.XBPSKeyDir = t.TempDir()
	if err := os.WriteFile(filepath.Join(keys, universalRepoFingerprint+".plist"), testUniversalPlist(), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(conf, "ryoku-universal.repo")
	disabled := "# repository=" + universalRepoURL + "\n"
	if err := os.WriteFile(path, []byte(disabled), 0o644); err != nil {
		t.Fatal(err)
	}
	if app.universalRepoEnabled() || app.configureUniversalRepo(keys) == ExitOK {
		t.Fatal("accepted a disabled repository")
	}
	if body, err := os.ReadFile(path); err != nil || string(body) != disabled {
		t.Fatalf("changed local opt-in: %q, %v", body, err)
	}
}

// pacman gives up on every list after the first source that does not answer,
// and [ryoku] stands last. One dead repository kept every Ryoku app old.
func TestPacmanRepoSyncReadsItsOwnListBesideADeadOne(t *testing.T) {
	const conf = "[options]\nRootDir = /\nSigLevel = Required\n[dead]\nServer = https://dead.example\n[ryoku]\nUsage = All\nServer = https://ryoku.example\n[last]\nServer = https://last.example\n"
	for _, tc := range []struct {
		name  string
		conf  string
		alone int // what pacman says to [ryoku] alone
		ok    bool
	}{
		{"another one is dead", conf, 0, true},
		{"ours is dead", conf, 1, false},
		{"ours is not listed", "[options]\n[dead]\nServer = https://dead.example\n", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var used, path string
			runner := &fakeRunner{answer: func(command Command) Result {
				switch {
				case command.Name == "pacman-conf":
					return Result{Output: tc.conf}
				case command.Args[0] == "--config":
					path = command.Args[1]
					body, _ := os.ReadFile(path)
					used = string(body)
					return Result{Code: tc.alone}
				}
				return Result{Code: 1}
			}}
			app, _, _ := testApp(runner, map[string]string{"RYOKU_HOST_PKGMGR": "pacman"})
			if err := app.RepoSync(true); (err == nil) != tc.ok {
				t.Fatalf("RepoSync = %v", err)
			}
			if !strings.Contains(tc.conf, "[ryoku]") {
				if path != "" {
					t.Fatalf("synced %q", used)
				}
				return
			}
			if want := "[options]\nRootDir = /\nSigLevel = Required\n[ryoku]\nUsage = All\nServer = https://ryoku.example\n"; used != want {
				t.Errorf("config = %q, want %q", used, want)
			}
			if got := argv(runner.commands[len(runner.commands)-1]); got != "pacman --config "+path+" -Syy --noconfirm" {
				t.Errorf("last call %q", got)
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Errorf("the config was left behind: %v", err)
			}
		})
	}
}
