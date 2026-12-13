package host

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var ryokuPackageName = regexp.MustCompile(`^ryoku-[a-z0-9][a-z0-9-]*$`)

// A missing package in the local index may have been published since the
// last update. Probe only the configured Ryoku repository. The result tells
// the caller which transaction can install it without a partial upgrade.
func (a *App) packageInstallPlan(manager PackageManager, name string) int {
	if !ryokuPackageName.MatchString(name) {
		return ExitUsage
	}
	var code int
	switch manager {
	case Pacman:
		code = a.pacmanInstallCheck(name)
	case DNF:
		table, err := a.fedoraTable()
		if err != nil || translatePackage(table, name).Special == "-" {
			return ExitNotProvided
		}
		code = ExitFalse
		if packages, err := a.dnfSystemRepoPackages(); err == nil {
			if _, err := repoPackageVersion(packages, name); err == nil {
				code = ExitOK
			}
		}
	case XBPS:
		code = a.xbps([]string{"available", name})
	default:
		return ExitNotProvided
	}
	if code == ExitOK {
		fmt.Fprintln(a.cfg.Stdout, "install")
		return ExitOK
	}
	if code != ExitFalse {
		return code
	}
	raw, err := a.RepoURL()
	if err != nil || RepoChannelOf(manager, raw) == "" {
		return ExitFalse
	}
	repo := strings.TrimSuffix(ExpandRepoURL(raw), "/")
	switch manager {
	case Pacman:
		if a.publishedPacmanPackage(repo, name) {
			fmt.Fprintln(a.cfg.Stdout, "upgrade")
			return ExitOK
		}
	case DNF:
		command := a.dnfCommand()
		args := append([]string{"--refresh", "--setopt=timeout=4", "--setopt=retries=1"}, dnfRepoArgs(command)...)
		if packages, err := a.queryDNFRepoPackages(command, append(args, name)); err == nil {
			if _, err := repoPackageVersion(packages, name); err == nil {
				fmt.Fprintln(a.cfg.Stdout, "refresh")
				return ExitOK
			}
		}
	case XBPS:
		// -M keeps the downloaded index in memory. Normal installs already
		// sync the target repository as part of xbps-install -Sy.
		result := a.query("xbps-query", "-M", "-R", "-i", "--repository="+repo, "--property=pkgver", name)
		match := xbpsPackagePattern.FindStringSubmatch(strings.TrimSpace(result.Output))
		if result.Code == 0 && len(match) == 3 && match[1] == name {
			fmt.Fprintln(a.cfg.Stdout, "install")
			return ExitOK
		}
	}
	return ExitFalse
}

// The Ryoku index can be newer than the distro index, and each variant
// pins its desktop version. Ask pacman to resolve the whole transaction
// without downloading anything. Replacing an installed desktop requires a
// synchronized upgrade so its other installed variants stay in step.
func (a *App) pacmanInstallCheck(name string) int {
	args := a.pacmanTransactionArgs("-Sp", "--needed", "--noconfirm", "--print-format", "%n", ryokuRepoName+"/"+name)
	result := a.query("pacman", args...)
	if result.Code != 0 {
		return ExitFalse
	}
	for _, dependency := range nonemptyLines(result.Output) {
		if dependency == "ryoku-desktop" && a.probe("pacman", a.pacmanTransactionArgs("-Q", dependency)...).Code == 0 {
			return ExitFalse
		}
	}
	return ExitOK
}

// Refreshing the system's sync database in a read-only availability check
// would leave Arch half upgraded. Give pacman a private database instead and
// let it check the detached signature against the configured keyring.
func (a *App) publishedPacmanPackage(repo, name string) bool {
	dir, err := os.MkdirTemp("", "ryoku-published-*")
	if err != nil {
		return false
	}
	defer os.RemoveAll(dir)
	sync := filepath.Join(dir, "sync")
	if err := os.Mkdir(sync, 0700); err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, filename := range []string{"ryoku.db", "ryoku.db.sig"} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, repo+"/"+filename, nil)
		if err != nil || req.URL.Scheme != "https" || req.URL.Host != "repo.ryoku.dev" {
			return false
		}
		resp, err := a.cfg.HTTPClient.Do(req)
		if err != nil {
			return false
		}
		const limit = 4 << 20
		body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK || len(body) == 0 || len(body) > limit {
			return false
		}
		if os.WriteFile(filepath.Join(sync, filename), body, 0600) != nil {
			return false
		}
	}
	args := a.pacmanTransactionArgs("--dbpath", dir, "-Si", ryokuRepoName+"/"+name)
	return a.probe("pacman", args...).Code == 0
}
