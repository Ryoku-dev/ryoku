package host

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type repoTransport func(*http.Request) (*http.Response, error)

func (f repoTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestPackageInstallPlanArch(t *testing.T) {
	t.Setenv("RYOKU_RELEASE_BASE", "")
	const name = "ryoku-desktop-example"
	for _, tc := range []struct {
		name, channel, local, plan          string
		missingSignature, rejected, noProbe bool
	}{
		{name: "resolvable offline", local: name, plan: "install", noProbe: true},
		{name: "stale repository", channel: "testing", plan: "upgrade"},
		{name: "installed desktop pinned", channel: "testing", local: "ryoku-desktop\n" + name, plan: "upgrade"},
		{name: "pinned release lacks package", channel: "v1.2.3", rejected: true},
		{name: "signature missing", channel: "testing", missingSignature: true},
		{name: "pacman rejects database", channel: "testing", rejected: true},
		{name: "unconfigured", noProbe: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			conf := filepath.Join(dir, "pacman.conf")
			repo := RepoURLFor(Pacman, tc.channel)
			if repo != "" {
				if err := os.WriteFile(conf, []byte("[ryoku]\nSigLevel = Required\nServer = "+repo+"\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var dbPath string
			runner := &fakeRunner{answer: func(cmd Command) Result {
				args := cmd.Args
				if cmd.Name != "pacman" || len(args) == 0 {
					t.Fatal(argv(cmd))
				}
				if repo != "" {
					if args[0] != "--config" || args[1] != conf {
						t.Fatal(argv(cmd))
					}
					args = args[2:]
				}
				switch args[0] {
				case "-Sp":
					if !strings.Contains(argv(cmd), "--print-format %n ryoku/"+name) {
						t.Fatal(argv(cmd))
					}
					if tc.local == "" {
						return Result{Code: 1}
					}
					return Result{Output: tc.local + "\n"}
				case "-Q":
					if args[1] != "ryoku-desktop" {
						t.Fatal(argv(cmd))
					}
					return Result{}
				case "--dbpath":
					dbPath = args[1]
					if len(args) != 4 || args[2] != "-Si" || args[3] != "ryoku/"+name {
						t.Fatal(argv(cmd))
					}
					for _, file := range []string{"ryoku.db", "ryoku.db.sig"} {
						content, err := os.ReadFile(filepath.Join(dbPath, "sync", file))
						if err != nil || string(content) != file {
							t.Fatalf("private database %q: %q, %v", file, content, err)
						}
					}
					if tc.rejected {
						return Result{Code: 1}
					}
					return Result{}
				default:
					t.Fatalf("unexpected native mutation: %s", argv(cmd))
					return Result{}
				}
			}}
			a, out, _ := testApp(runner, map[string]string{"RYOKU_HOST_PKGMGR": "pacman", "RYOKU_PACMAN_CONF": conf})
			requests := 0
			a.cfg.HTTPClient = &http.Client{Transport: repoTransport(func(req *http.Request) (*http.Response, error) {
				requests++
				file := filepath.Base(req.URL.Path)
				if tc.noProbe || req.Method != http.MethodGet || req.URL.String() != ExpandRepoURL(repo)+"/"+file {
					t.Fatalf("unexpected request: %s %s", req.Method, req.URL)
				}
				status := http.StatusOK
				if tc.missingSignature && file == "ryoku.db.sig" {
					status = http.StatusNotFound
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(file))}, nil
			})}
			code := a.Package([]string{"install-plan", name})
			if (code == ExitOK) != (tc.plan != "") || strings.TrimSpace(out.String()) != tc.plan {
				t.Fatalf("plan %q (exit %d), want %q", out.String(), code, tc.plan)
			}
			if !tc.noProbe && requests != 2 {
				t.Fatalf("requests = %d", requests)
			}
			if tc.missingSignature && dbPath != "" {
				t.Fatal("unsigned data was queried")
			}
			if dbPath != "" {
				if _, err := os.Stat(dbPath); !os.IsNotExist(err) {
					t.Fatalf("database not cleaned up: %v", err)
				}
			}
		})
	}
}

func TestPackageInstallPlanNativeRefresh(t *testing.T) {
	t.Setenv("RYOKU_RELEASE_BASE", "")
	const name = "ryoku-desktop-example"
	for _, manager := range []PackageManager{DNF, XBPS} {
		t.Run(string(manager), func(t *testing.T) {
			dir := t.TempDir()
			repo := RepoURLFor(manager, "testing")
			config := filepath.Join(dir, xbpsRepoConfig)
			body, table, plan := "repository="+repo+"\n", "void", "install"
			if manager == DNF {
				body, table, plan = "[ryoku]\nbaseurl="+repo+"\n", "fedora", "refresh"
			}
			if err := os.WriteFile(config, []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "packages.tsv")
			header := "arch\t" + table + "\tlanes\tnotes\n"
			if err := os.WriteFile(path, []byte(header), 0600); err != nil {
				t.Fatal(err)
			}
			env := map[string]string{"RYOKU_HOST_PKGMGR": string(manager), "RYOKU_HOST_PKG_TABLE": path, "RYOKU_DNF_REPO_CONFIG": config}
			runner := &fakeRunner{answer: func(cmd Command) Result {
				switch {
				case strings.HasPrefix(argv(cmd), "dnf --refresh ") && strings.Contains(argv(cmd), "--repo=ryoku "):
					return Result{Output: name + "\t1:1.0-1.fc44\n"}
				case strings.Contains(argv(cmd), "xbps-query -M -R -i --repository="+repo+" --property=pkgver "+name):
					return Result{Output: name + "-1.0_1\n"}
				case cmd.Name == "dnf" && cmd.Args[0] == "install":
					return Result{}
				}
				return Result{Code: 1}
			}}
			a, out, errlog := testApp(runner, env)
			a.cfg.XBPSConfigDir = dir
			if code := a.Package([]string{"install-plan", name}); code != ExitOK || strings.TrimSpace(out.String()) != plan {
				t.Fatalf("plan = %q, exit = %d, error = %s, calls = %+v", out.String(), code, errlog.String(), runner.commands)
			}
			if manager == DNF {
				if len(runner.commands) != 2 || !strings.HasPrefix(argv(runner.commands[0]), "dnf -C --setopt=cachedir=") {
					t.Fatalf("expected the system cache before refresh: %+v", runner.commands)
				}
				if code := a.Package([]string{"install", "--refresh", "--overwrite", "unused", name}); code != ExitOK {
					t.Fatalf("install exit %d", code)
				}
				if got := argv(runner.commands[len(runner.commands)-1]); got != "dnf install -y --setopt=install_weak_deps=False --refresh "+name {
					t.Fatal(got)
				}
			}
			if err := os.WriteFile(path, []byte(header+name+"\t-\tbase\tUnavailable\n"), 0600); err != nil {
				t.Fatal(err)
			}
			runner.commands = nil
			if code := a.Package([]string{"install-plan", name}); code != ExitNotProvided || len(runner.commands) != 0 {
				t.Fatalf("unsupported variant queried: exit %d, commands = %+v", code, runner.commands)
			}
		})
	}
}
