package doctor

import (
	"context"
	"errors"
	"strings"
	"testing"

	"ryoku-cli/internal/apprelease"
	"ryoku-cli/internal/host"
)

func TestRyomanagerRenderer(t *testing.T) {
	manager, packages, install := doctorPackageManager, doctorPackageInstalled, doctorPackageInstall
	version, repo, ensure := reportPackageVersion, ryomanagerRepoVersion, ryomanagerEnsure
	t.Cleanup(func() {
		doctorPackageManager, doctorPackageInstalled, doctorPackageInstall = manager, packages, install
		reportPackageVersion, ryomanagerRepoVersion, ryomanagerEnsure = version, repo, ensure
	})
	t.Setenv("RYOKU_REPO", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	checks, err := selectChecks(reconcilers(), []string{"ryomanager-renderer"})
	if err != nil || len(checks) != 1 {
		t.Fatalf("RyoManager check not registered: %v", err)
	}
	check := checks[0]
	for _, tc := range []struct {
		name        string
		manager     host.PackageManager
		installed   string
		available   string
		transaction string
		want        recStatus
	}{
		{"pacman", host.Pacman, "0.5.1-1", "0.6.1-1", "ryoku/ryomanager", recFixed},
		{"last web build", host.Pacman, "0.5.2-1", "0.6.1-1", "ryoku/ryomanager", recFixed},
		{"fedora", host.DNF, "0:0.5.0-1.fc44", "0:0.6.1-1.fc44", "--upgrade ryomanager", recFixed},
		{"void", host.XBPS, "0.4.9_1", "0.6.1_1", "--upgrade ryomanager", recFixed},
		{"missing", host.DNF, "", "0:0.6.1-1.fc45", "ryomanager", recFixed},
		{"checkout", host.Pacman, "0.5.1-1", "0.6.0-1", "release", recFixed},
		{"checkout signed", host.Pacman, "0.6.0-1", "0.6.1-1", "ryoku/ryomanager", recFixed},
		{"checkout offline", host.Pacman, "0.5.1-1", "", "release", recFailed},
		{"current", host.Pacman, "0.6.1-1", "", "", recOK},
		{"newer", host.XBPS, "0.10.0_1", "", "", recOK},
		{"unmanaged", host.Pacman, "", "", "", recNote},
		{"lagging", host.Pacman, "0.5.0-1", "0.5.2-1", "", recWarn},
		{"offline", host.DNF, "0:0.5.1-1.fc44", "", "", recWarn},
		{"failure", host.Pacman, "0.5.1-1", "0.6.1-1", "ryoku/ryomanager", recFailed},
		{"unchanged", host.Pacman, "0.5.1-1", "0.6.1-1", "ryoku/ryomanager", recWarn},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if strings.HasPrefix(tc.name, "checkout") {
				repo := t.TempDir()
				gitT(t, repo, "init", "-q", "-b", "unstable-dev")
				t.Setenv("RYOKU_REPO", repo)
			}
			installed := tc.installed
			doctorPackageManager = func() (host.PackageManager, error) { return tc.manager, nil }
			doctorPackageInstalled = func(name string) bool {
				return name == "ryoku-desktop" && tc.name != "unmanaged"
			}
			reportPackageVersion = func(name string) (string, bool) {
				if name != "ryomanager" {
					t.Fatalf("unexpected package %q", name)
				}
				return installed, installed != ""
			}
			checkOnly := true
			ryomanagerRepoVersion = func(readOnly bool) (string, error) {
				if checkOnly && !readOnly || installed != tc.installed || tc.want == recOK {
					t.Fatal("unexpected repository lookup")
				}
				if tc.available == "" {
					return "", errors.New("offline")
				}
				return tc.available, nil
			}
			var transactions []string
			doctorPackageInstall = func(args ...string) int {
				transactions = append(transactions, strings.Join(args, " "))
				if tc.name == "failure" {
					return host.ExitFailure
				}
				if tc.name != "unchanged" {
					installed = tc.available
				}
				return host.ExitOK
			}
			ryomanagerEnsure = func(context.Context) (apprelease.Status, error) {
				transactions = append(transactions, "release")
				if tc.available == "" {
					return apprelease.Status{}, errors.New("offline")
				}
				installed = "0.6.1-1"
				return apprelease.Status{Installed: installed, Updated: true}, nil
			}
			preview := check.run(true)
			want := tc.want
			if tc.transaction != "" {
				want = recWouldFix
			}
			if preview.status != want || len(transactions) != 0 {
				t.Fatalf("preview = %+v, transactions = %v", preview, transactions)
			}
			checkOnly = false
			result := proveRepair(check, check.run(false))
			if result.status != tc.want {
				t.Fatalf("result = %+v, want %v", result, tc.want)
			}
			if tc.want == recFixed && check.run(false).status != recOK {
				t.Fatal("a repaired installation still needs work")
			}
			if got := strings.Join(transactions, ","); got != tc.transaction {
				t.Fatalf("transactions = %q, want %q", got, tc.transaction)
			}
		})
	}
}
