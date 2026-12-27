package updater

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"ryoku-cli/internal/host"
	"ryoku-cli/internal/ryokuapps"
	"ryoku-cli/internal/sys"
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
	return syncChild("sudo", args...)
}

// syncDatabases refreshes the package lists as root, the one way the updater
// does it: through sudo only an exit code comes back, and the stop must name the
// repository.
func syncDatabases() error {
	args := refreshDBArgs(false)
	return syncChild(args[0], args[1:]...)
}

// syncChild runs name with args beside the terminal and keeps what it printed.
// Both streams are read because XBPS puts its key question and the line naming
// the repository on different ones.
func syncChild(name string, args ...string) error {
	var out, errs bytes.Buffer
	cmd := exec.Command(name, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = io.MultiWriter(os.Stdout, &out)
	cmd.Stderr = io.MultiWriter(os.Stderr, &errs)
	err := cmd.Run()
	return stopUnknownKey(err, out.String()+errs.String())
}

// unknownKey reports a sync that XBPS refused over a new signing key, seen from
// this process or as the exit code of ryoku-host.
func unknownKey(err error) bool {
	var exit *exec.ExitError
	return errors.Is(err, host.ErrUnknownKey) || errors.As(err, &exit) && exit.ExitCode() == host.ExitUnknownKey
}

// stopUnknownKey answers a stopped sync with the sentence that names the
// repository. An in-process host error already names it; a child leaves the
// address in what it printed, and an exit code alone names nothing.
func stopUnknownKey(err error, said string) error {
	if !unknownKey(err) {
		return err
	}
	var named *host.UnknownKeyError
	if errors.As(err, &named) {
		return named
	}
	return repositoryHost().UnknownKey(host.UnknownKeyAddress(said))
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
