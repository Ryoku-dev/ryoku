package updater

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"ryoku-cli/internal/host"
	"ryoku-cli/internal/ryokuapps"
	"ryoku-cli/internal/sys"
	i18n "ryoku-i18n"
)

func repositoryHost() *host.App {
	return host.New(host.Config{
		PacmanConf:    sys.PacmanConf,
		PacmanSyncDir: sys.PacmanSyncDir,
	})
}

func repositoryPathsOverridden() bool {
	return sys.PacmanConf != "/etc/pacman.conf" ||
		sys.PacmanSyncDir != "/var/lib/pacman/sync" ||
		os.Getenv("RYOKU_DNF_REPO_CONFIG") != ""
}

func updatePackageManager() host.PackageManager {
	manager, err := host.Default().PackageManager()
	if err != nil {
		return host.Pacman
	}
	return manager
}

var updaterFedoraReleaseStatus = func() (host.FedoraReleaseStatus, error) {
	return host.Default().FedoraReleaseStatus()
}

func fedoraReleaseNotice() string {
	if updatePackageManager() != host.DNF {
		return ""
	}
	status, _ := updaterFedoraReleaseStatus()
	if !status.RepositoryChecked || status.Published {
		return ""
	}
	return status.UnpublishedNotice()
}

func updateInitSystem() host.InitSystem {
	init, err := host.Default().Init()
	if err != nil {
		return host.Systemd
	}
	return init
}

func packagedChannel() string {
	channel, _ := repositoryHost().RepoChannel()
	return channel
}

func packagedRepoURL() string {
	url, _ := repositoryHost().RepoURL()
	return url
}

var updaterFilteredRyokuDNS = host.FilteredRyokuDNS

func filteredDNSUpdateError(repository string) error {
	if updaterFilteredRyokuDNS(repository) {
		return fmt.Errorf("%s", host.FilteredDNSAdvice)
	}
	return nil
}

func channelRepoURL(channel string) string {
	return host.RepoURLFor(updatePackageManager(), channel)
}

func repoReleaseURL(channel string) string {
	return expandHTTPRepoURL(channelRepoURL(channel))
}

func expandHTTPRepoURL(url string) string {
	url = host.ExpandRepoURL(url)
	if strings.Contains(url, "$") {
		return ""
	}
	return url
}

func repoSetChannel(channel string) error {
	app := repositoryHost()
	if os.Geteuid() == 0 || repositoryPathsOverridden() || os.Getenv("RYOKU_PACMAN_CONF") != "" || os.Getenv("RYOKU_XBPS_CONFIG_DIR") != "" {
		return app.RepoSetChannel(channel)
	}
	return sys.Sudo("ryoku-host", "repo", "set-channel", channel)
}

func repoSetURL(url string) error {
	app := repositoryHost()
	if os.Geteuid() == 0 || repositoryPathsOverridden() || os.Getenv("RYOKU_PACMAN_CONF") != "" || os.Getenv("RYOKU_XBPS_CONFIG_DIR") != "" {
		return app.RepoSetURL(url)
	}
	return sys.Sudo("ryoku-host", "repo", "set-url", url)
}

// boundedSync is set while the boot guard reverts: it holds the login screen,
// and a refresh that starts as the network comes up can hang for good (#1225).
var boundedSync bool

func repoSync(force bool) error {
	if boundedSync {
		sync := func() error {
			return sys.Run("timeout", "--kill-after=5", "90", "ryoku-host", "repo", "sync", "--force")
		}
		if sync() == nil {
			return nil
		}
		if busy := clearStalePacmanLock(); busy != nil {
			return busy
		}
		return sync()
	}
	app := repositoryHost()
	if os.Geteuid() == 0 || repositoryPathsOverridden() || os.Getenv("RYOKU_PACMAN_CONF") != "" || os.Getenv("RYOKU_XBPS_CONFIG_DIR") != "" {
		return app.RepoSync(force)
	}
	args := []string{"ryoku-host", "repo", "sync"}
	if force {
		args = append(args, "--force")
	}
	return sys.Sudo(args...)
}

// unknownKey reports a sync that XBPS refused over a new signing key, seen from
// this process or as the exit code of ryoku-host.
func unknownKey(err error) bool {
	var exit *exec.ExitError
	return errors.Is(err, host.ErrUnknownKey) || errors.As(err, &exit) && exit.ExitCode() == host.ExitUnknownKey
}

func errUnknownKey() error {
	return errors.New(i18n.T("a package repository changed its signing key, so nothing was updated. Run sudo xbps-install -S, which shows the new key's fingerprint. Type n if it is not the one the repository publishes, then update again"))
}

func repoInstalledSet(allowDowngrade bool) ([]string, int, error) {
	excluded := map[string]bool{}
	if ryotunesHidden() {
		excluded["ryotunes"] = true
	}
	for _, pkg := range ryokuapps.HeldPackages() {
		excluded[pkg] = true
	}
	return repositoryHost().RepoInstalledSet(allowDowngrade, excluded)
}

func repoAvailableVersion(name string) string {
	version, _ := repositoryHost().RepoAvailableVersion(name)
	return version
}

var service = func(args ...string) int {
	return host.Default().Service(args)
}

func serviceError(action string, code int) error {
	if code == host.ExitOK {
		return nil
	}
	return fmt.Errorf("%s: host service exit %d", action, code)
}
