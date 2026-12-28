package host

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	i18n "ryoku-i18n"

	"ryoku-cli/internal/sys"
)

const (
	PacmanRepoBase  = "https://repo.ryoku.dev/stable"
	XBPSRepoBase    = "https://repo.ryoku.dev/stable/void"
	DNFRepoBase     = "https://repo.ryoku.dev/stable/fedora/$releasever"
	TerraKeyBaseURL = "https://repos.fyralabs.com"
	ryokuRepoName   = "ryoku"
	xbpsRepoConfig  = "20-ryoku.conf"
	dnfRepoConfig   = "/etc/yum.repos.d/ryoku.repo"
)

var ErrRepoAbsent = errors.New("no Ryoku package repository is configured")

const FilteredDNSAdvice = "DNS for ryoku.dev is being filtered on this network; see https://github.com/Ryoku-dev/ryoku/blob/main/docs/updates.md#filtered-dns"

var (
	xbpsPackagePattern      = regexp.MustCompile(`^(.+)-([^-]+_[0-9]+)$`)
	lookupRepoIPs           = net.LookupIP
	filteredDNSSinkholeIPv6 = netip.MustParsePrefix("2001:4188:2:600:10:10:34:0/112")
)

func FilteredRyokuDNS(repository string) bool {
	parsed, err := url.Parse(repository)
	if err != nil {
		return false
	}
	name := strings.TrimSuffix(strings.ToLower(parsed.Hostname()), ".")
	if name != "ryoku.dev" && !strings.HasSuffix(name, ".ryoku.dev") {
		return false
	}
	addresses, err := lookupRepoIPs(name)
	if err != nil {
		return false
	}
	for _, ip := range addresses {
		address, ok := netip.AddrFromSlice(ip)
		if !ok {
			continue
		}
		address = address.Unmap()
		if address.IsPrivate() || address.IsLoopback() || filteredDNSSinkholeIPv6.Contains(address) {
			return true
		}
	}
	return false
}

func repoBaseFor(manager PackageManager) string {
	if base := strings.TrimSpace(os.Getenv("RYOKU_RELEASE_BASE")); base != "" {
		return strings.TrimSuffix(base, "/")
	}
	switch manager {
	case XBPS:
		return XBPSRepoBase
	case DNF:
		return DNFRepoBase
	default:
		return PacmanRepoBase
	}
}

type RepoPackage struct {
	Name       string
	Version    string
	Repository string
}

func RepoURLFor(manager PackageManager, channel string) string {
	base, arch := repoBaseFor(manager), "$arch"
	if manager == XBPS || manager == DNF {
		arch = "x86_64"
	}
	switch {
	case channel == sys.ChannelStable:
		return base + "/" + arch
	case channel == sys.ChannelTesting:
		return base + "/channels/testing/" + arch
	case sys.IsReleaseTag(channel):
		return base + "/releases/" + channel + "/" + arch
	case sys.IsUnstableBuild(channel):
		return base + "/channels/testing/builds/" + sys.UnstableBuildDir(channel) + "/" + arch
	default:
		return ""
	}
}
func (a *App) Repo(args []string) int {
	if len(args) == 0 {
		return ExitUsage
	}
	switch args[0] {
	case "channel":
		if len(args) != 1 {
			return ExitUsage
		}
		channel, err := a.RepoChannel()
		if errors.Is(err, ErrRepoAbsent) {
			return ExitAbsent
		}
		if err != nil {
			return a.failf("%v", err)
		}
		fmt.Fprintln(a.cfg.Stdout, channel)
		return ExitOK
	case "set-channel":
		if len(args) != 2 {
			return ExitUsage
		}
		if err := a.RepoSetChannel(args[1]); err != nil {
			return a.failf("%v", err)
		}
		return ExitOK
	case "set-url":
		if len(args) != 2 {
			return ExitUsage
		}
		if err := a.RepoSetURL(args[1]); err != nil {
			return a.failf("%v", err)
		}
		return ExitOK
	case "sync":
		if len(args) > 2 || len(args) == 2 && args[1] != "--force" {
			return ExitUsage
		}
		if err := a.RepoSync(len(args) == 2); err != nil {
			code := a.failf("%v", err)
			if errors.Is(err, ErrUnknownKey) {
				return ExitUnknownKey
			}
			return code
		}
		return ExitOK
	case "enable":
		if len(args) == 4 && args[1] == "universal" && args[2] == "--offline-key-dir" && args[3] != "" {
			return a.repoEnable(args[1], args[3])
		}
		if len(args) != 2 {
			return ExitUsage
		}
		return a.repoEnable(args[1], "")
	default:
		return ExitUsage
	}
}

// repoEnable turns on a third-party repository a compositor package lives
// in, by the id the seam's package-source table names. Enabling is
// idempotent: an already-enabled repository just syncs (Void) or returns
// at once (Fedora, where the release package owns the repo file).
func (a *App) repoEnable(id, offlineKeyDir string) int {
	manager, err := a.PackageManager()
	if err != nil {
		return a.failf("%v", err)
	}
	switch id {
	case "terra":
		if manager != DNF {
			return a.failf("terra is a Fedora repository")
		}
		return a.enableTerraRepo()
	case "universal":
		if manager != XBPS {
			return a.failf("universal is a Void repository")
		}
		// The installer has no network. The ISO carries a separate
		// keyring that must pass the same checks as the online sync.
		if offlineKeyDir != "" {
			return a.configureUniversalRepo(offlineKeyDir)
		}
		return a.enableUniversalRepo()
	default:
		return ExitUsage
	}
}

func RepoChannelOf(manager PackageManager, raw string) string {
	base := repoBaseFor(manager)
	value := strings.TrimSuffix(strings.TrimSpace(raw), "/")
	hasArch := false
	for _, arch := range []string{"x86_64", "$basearch", "$arch"} {
		if strings.HasSuffix(value, "/"+arch) {
			value = strings.TrimSuffix(value, "/"+arch)
			hasArch = true
			break
		}
	}
	if manager == DNF && !hasArch {
		return ""
	}
	var rest string
	if manager == DNF {
		var ok bool
		rest, ok = trimDNFRepoBase(value, base)
		if !ok {
			return ""
		}
	} else {
		if !strings.HasPrefix(value, base) {
			return ""
		}
		rest = strings.Trim(strings.TrimPrefix(value, base), "/")
	}
	switch {
	case rest == "":
		return sys.ChannelStable
	case rest == "channels/testing":
		return sys.ChannelTesting
	case strings.HasPrefix(rest, "releases/"):
		tag := strings.TrimPrefix(rest, "releases/")
		if sys.IsReleaseTag(tag) {
			return tag
		}
	case strings.HasPrefix(rest, "channels/testing/builds/"):
		return sys.UnstableBuildFromDir(strings.TrimPrefix(rest, "channels/testing/builds/"))
	}
	return ""
}

func trimDNFRepoBase(value, base string) (string, bool) {
	before, after, variable := strings.Cut(base, "$releasever")
	if !variable {
		if value != base && !strings.HasPrefix(value, base+"/") {
			return "", false
		}
		return strings.Trim(strings.TrimPrefix(value, base), "/"), true
	}
	if !strings.HasPrefix(value, before) {
		return "", false
	}
	remainder := strings.TrimPrefix(value, before)
	release, remainder, found := strings.Cut(remainder, "/")
	if after != "" {
		return "", false
	}
	if release != "$releasever" && !decimalRelease(release) {
		return "", false
	}
	if !found {
		remainder = ""
	}
	return strings.Trim(remainder, "/"), true
}

func decimalRelease(value string) bool {
	if value == "" {
		return false
	}
	for index := range len(value) {
		if value[index] < '0' || value[index] > '9' {
			return false
		}
	}
	return true
}
func ExpandRepoURL(raw string) string {
	path := strings.TrimSpace(os.Getenv("RYOKU_OS_RELEASE"))
	if path == "" {
		path = "/etc/os-release"
	}
	release := osReleaseVersion(path)
	if release != "" {
		raw = strings.ReplaceAll(raw, "$releasever", release)
	}
	raw = strings.ReplaceAll(raw, "$basearch", "x86_64")
	return strings.ReplaceAll(raw, "$arch", "x86_64")
}

func osReleaseVersion(path string) string {
	body, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	scanner := bufio.NewScanner(strings.NewReader(string(body)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "VERSION_ID=") {
			value := strings.TrimSpace(strings.TrimPrefix(line, "VERSION_ID="))
			return strings.Trim(value, "\"'")
		}
	}
	return ""
}

func (a *App) xbpsConfigDir() string {
	if path := a.getenv("RYOKU_XBPS_CONFIG_DIR"); path != "" {
		return path
	}
	return a.cfg.XBPSConfigDir
}

func (a *App) xbpsShippedConfig() string {
	if path := a.getenv("RYOKU_XBPS_SHIPPED_CONFIG"); path != "" {
		return path
	}
	return a.cfg.XBPSShippedConfig
}
func (a *App) dnfRepoPath() string {
	if path := a.getenv("RYOKU_DNF_REPO_CONFIG"); path != "" {
		return path
	}
	return dnfRepoConfig
}

func (a *App) RepoURL() (string, error) {
	manager, err := a.PackageManager()
	if err != nil {
		return "", err
	}
	if manager == DNF {
		body, err := os.ReadFile(a.dnfRepoPath())
		if err != nil {
			return "", ErrRepoAbsent
		}
		if value := dnfRepoURL(string(body)); value != "" {
			return value, nil
		}
		return "", ErrRepoAbsent
	}
	if manager == Pacman {
		path := a.cfg.PacmanConf
		if override := a.getenv("RYOKU_PACMAN_CONF"); override != "" {
			path = override
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return "", ErrRepoAbsent
		}
		if value := pacmanRepoURL(string(body)); value != "" {
			return value, nil
		}
		return "", ErrRepoAbsent
	}
	path := filepath.Join(a.xbpsConfigDir(), xbpsRepoConfig)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		path = a.xbpsShippedConfig()
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return "", ErrRepoAbsent
	}
	if value := xbpsRepoURL(string(body)); value != "" {
		return value, nil
	}
	return "", ErrRepoAbsent
}

func pacmanRepoURL(body string) string {
	inRepo := false
	scanner := bufio.NewScanner(strings.NewReader(body))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "[") {
			inRepo = line == "[ryoku]"
			continue
		}
		if inRepo && strings.HasPrefix(line, "Server") {
			if _, value, ok := strings.Cut(line, "="); ok {
				return strings.TrimSpace(value)
			}
		}
	}
	return ""
}
func dnfRepoURL(body string) string {
	inRepo := false
	scanner := bufio.NewScanner(strings.NewReader(body))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "[") {
			inRepo = strings.EqualFold(line, "[ryoku]")
			continue
		}
		if !inRepo {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if ok && strings.EqualFold(strings.TrimSpace(key), "baseurl") {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func xbpsRepoURL(body string) string {
	scanner := bufio.NewScanner(strings.NewReader(body))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "#") {
			continue
		}
		if key, value, ok := strings.Cut(line, "="); ok && strings.TrimSpace(key) == "repository" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func (a *App) RepoChannel() (string, error) {
	manager, err := a.PackageManager()
	if err != nil {
		return "", err
	}
	url, err := a.RepoURL()
	if err != nil {
		return "", err
	}
	channel := RepoChannelOf(manager, url)
	if channel == "" {
		return "", ErrRepoAbsent
	}
	return channel, nil
}

func (a *App) RepoSetChannel(channel string) error {
	manager, err := a.PackageManager()
	if err != nil {
		return err
	}
	url := RepoURLFor(manager, channel)
	if url == "" {
		return fmt.Errorf("unknown Ryoku package channel %q", channel)
	}
	if manager == XBPS {
		override := strings.TrimSpace(a.getenv("RYOKU_XBPS_REPO"))
		if override != "" {
			return a.RepoSetURL(override)
		}
		if channel == "stable" && strings.TrimSpace(os.Getenv("RYOKU_RELEASE_BASE")) == "" {
			path := filepath.Join(a.xbpsConfigDir(), xbpsRepoConfig)
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				return err
			}
			return nil
		}
	}
	return a.RepoSetURL(url)
}

func (a *App) RepoSetURL(url string) error {
	manager, err := a.PackageManager()
	if err != nil {
		return err
	}
	if manager == DNF {
		path := a.dnfRepoPath()
		body, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				return ErrRepoAbsent
			}
			return err
		}
		rewritten, ok := rewriteDNFRepoURL(string(body), strings.TrimSpace(url))
		if !ok {
			return ErrRepoAbsent
		}
		if err := replaceFile(path, rewritten, 0o644); err != nil {
			return err
		}
		return a.clearDNFRepoCache()
	}
	if manager == XBPS {
		path := filepath.Join(a.xbpsConfigDir(), xbpsRepoConfig)
		return replaceFile(path, "repository="+strings.TrimSpace(url)+"\n", 0o644)
	}
	path := a.cfg.PacmanConf
	if override := a.getenv("RYOKU_PACMAN_CONF"); override != "" {
		path = override
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(string(body), "\n")
	inRepo, changed := false, false
	for index, raw := range lines {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "[") {
			inRepo = line == "[ryoku]"
			continue
		}
		if inRepo && strings.HasPrefix(line, "Server") && strings.Contains(line, "=") {
			lines[index] = "Server = " + strings.TrimSpace(url)
			changed = true
		}
	}
	if !changed {
		return ErrRepoAbsent
	}
	if err := replaceFile(path, strings.Join(lines, "\n"), 0o644); err != nil {
		return err
	}
	for _, name := range []string{"ryoku.db", "ryoku.db.sig", "ryoku.files", "ryoku.files.sig"} {
		if err := os.Remove(filepath.Join(a.cfg.PacmanSyncDir, name)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
func rewriteDNFRepoURL(body, url string) (string, bool) {
	lines := strings.Split(body, "\n")
	inRepo, changed := false, false
	for index, raw := range lines {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "[") {
			inRepo = strings.EqualFold(line, "[ryoku]")
			continue
		}
		if !inRepo {
			continue
		}
		equal := strings.IndexByte(raw, '=')
		if equal < 0 || !strings.EqualFold(strings.TrimSpace(raw[:equal]), "baseurl") {
			continue
		}
		value := raw[equal+1:]
		space := value[:len(value)-len(strings.TrimLeft(value, " \t"))]
		lines[index] = raw[:equal+1] + space + url
		changed = true
	}
	return strings.Join(lines, "\n"), changed
}

func replaceFile(path, body string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".ryoku-repo-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.WriteString(body); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// ErrUnknownKey stops an XBPS run at a repository whose signing key is new
// here. The sentence that says what to do about it is UnknownKeyError.
var ErrUnknownKey = errors.New("a package repository has a new signing key")

// xbpsKeyQuestion is what XBPS asks before it imports a key, even under -y.
// Given no input it refuses, prints the fingerprint and fails.
const xbpsKeyQuestion = "import this public key?"

// xbpsSignedBy names the repository in the words XBPS prints: the address sits between a
// backquote and a straight quote, and other lines quote an address the same way, so the
// rest of the wording has to match too. Both streams are read together.
var xbpsSignedBy = regexp.MustCompile("`([^'`\n]+)' repository has been RSA signed by")

// UnknownKeyAddress is the repository an XBPS run stopped at, read from what it
// printed. Empty when the text shows no question or names no repository.
func UnknownKeyAddress(said string) string {
	if !strings.Contains(said, xbpsKeyQuestion) {
		return ""
	}
	found := xbpsSignedBy.FindStringSubmatch(said)
	if found == nil {
		return ""
	}
	return cleanRepoAddress(found[1])
}

// cleanRepoAddress keeps XBPS's own text safe to show: printable, and no quote
// a shell or a terminal could take for the end of a word.
func cleanRepoAddress(raw string) string {
	var kept strings.Builder
	for _, r := range raw {
		if !unicode.IsPrint(r) || r == '\'' || r == '"' || r == '`' {
			continue
		}
		kept.WriteRune(r)
	}
	return strings.TrimSpace(kept.String())
}

// UnknownKeyError says which repository stopped the run, and where it was found.
// Own keeps quiet about removing it: a box with no Ryoku or Void repository gets
// no updates at all, so the sentence stops after the fingerprint. File sits in Dir
// when a person can remove it, and in the shipped folder when a package owns it.
type UnknownKeyError struct {
	Address string // what XBPS printed, "" when it could not be read
	File    string // the file that selects the repository, "" when none does
	Dir     string // the config directory a person writes in
	Shipped string // the config directory a package writes in
	Own     bool   // a repository that has to stay: Ryoku's own, or one of Void's
}

func (e *UnknownKeyError) Error() string {
	if e.Address == "" {
		return i18n.T("A package repository has a new signing key, so this stopped. Run sudo xbps-install -S to see the key's fingerprint, and type y only if the repository publishes the same one.")
	}
	said := i18n.Tf("The package repository %s has a new signing key, so this stopped. Run sudo xbps-install -S to see the key's fingerprint, and type y only if the repository publishes the same one.", e.Address)
	if e.Own {
		return said
	}
	if e.File == "" {
		return said + " " + i18n.Tf("Ryoku could not find the file that names this repository. XBPS reads %s and %s.", e.Dir, e.Shipped)
	}
	if filepath.Dir(e.File) != e.Dir {
		return said + " " + i18n.Tf("It is named in %s, which belongs to a package. To update without it, put an empty file of the same name in %s, then update again.", e.File, e.Dir)
	}
	said += " " + i18n.Tf("To update without this repository, remove %s, then update again.", e.File)
	if filepath.Base(e.File) == universalRepoFile {
		said += " " + i18n.T("The packages from it (Umbriel, its portal, the CachyOS kernel) then get no updates until you add it again with sudo ryoku-host repo enable universal. That command works only once Ryoku knows the new key.")
	}
	return said
}

func (e *UnknownKeyError) Unwrap() error { return ErrUnknownKey }

// UnknownKey names the repository XBPS stopped at, and the file that points at
// it. The address comes from UnknownKeyAddress, or from an XBPS run that printed
// the question without a readable name, which leaves it empty.
func (a *App) UnknownKey(address string) *UnknownKeyError {
	dir := a.xbpsConfigDir()
	stop := &UnknownKeyError{Address: cleanRepoAddress(address), Dir: dir, Shipped: filepath.Dir(a.xbpsShippedConfig())}
	if stop.Address == "" {
		return stop
	}
	for _, base := range []string{XBPSRepoBase, repoBaseFor(XBPS)} {
		if base != "" && strings.HasPrefix(stop.Address, base) {
			stop.Own = true
		}
	}
	if own, err := a.RepoURL(); err == nil && own == stop.Address {
		stop.Own = true
	}
	// Without Void's own repositories a box gets no system updates. A mirror
	// elsewhere is known by the name of its file, further down.
	if ref, err := url.Parse(stop.Address); err == nil {
		if host := ref.Hostname(); host == "voidlinux.org" || strings.HasSuffix(host, ".voidlinux.org") {
			stop.Own = true
		}
	}
	// These are the files XBPS reads, in its order: the .conf files in its own
	// directory, then the one .repo file a shipped .conf includes by name, then the
	// .conf files a package shipped, which a file of the same name here overrides.
	var named []string
	if files, err := filepath.Glob(filepath.Join(dir, "*.conf")); err == nil {
		named = append(named, files...)
	}
	named = append(named, filepath.Join(dir, universalRepoFile))
	if files, err := filepath.Glob(filepath.Join(stop.Shipped, "*.conf")); err == nil {
		for _, path := range files {
			if _, err := os.Stat(filepath.Join(dir, filepath.Base(path))); err != nil {
				named = append(named, path)
			}
		}
	}
	for _, path := range named {
		if !confSelects(path, stop.Address) {
			continue
		}
		stop.File = path
		voidFile, _ := filepath.Match("[0-9][0-9]-repository-*.conf", filepath.Base(path))
		if voidFile || path == filepath.Join(dir, xbpsRepoConfig) || path == a.xbpsShippedConfig() {
			stop.Own = true
		}
		return stop
	}
	return stop
}

// confSelects reports a repository=<address> line in one XBPS config file, however
// it is spaced around the sign.
func confSelects(path, address string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	sc := bufio.NewScanner(file)
	for sc.Scan() {
		key, value, ok := strings.Cut(sc.Text(), "=")
		if ok && strings.TrimSpace(key) == "repository" && strings.TrimSpace(value) == address {
			return true
		}
	}
	return false
}

// xbpsInstall runs XBPS with no terminal input, so a key it does not have is
// refused instead of waiting for an answer nobody can see: these calls run from
// the updater, the doctor and a deploy, where the terminal belongs to someone
// else or to nobody. Each stream is kept beside where it is shown, because the
// question and the line naming the repository do not share one.
func (a *App) xbpsInstall(args ...string) error {
	var out, errs bytes.Buffer
	result := a.cfg.Runner.Run(Command{
		Name: "xbps-install", Args: args, Stdin: strings.NewReader(""),
		Stdout: io.MultiWriter(a.cfg.Stdout, &out),
		Stderr: io.MultiWriter(a.cfg.Stderr, &errs),
	})
	if result.Code == 0 {
		return nil
	}
	said := out.String() + errs.String()
	if strings.Contains(said, xbpsKeyQuestion) {
		return a.UnknownKey(UnknownKeyAddress(said))
	}
	return fmt.Errorf("xbps-install %s: exit %d", strings.Join(args, " "), result.Code)
}

// xbpsStop is the code for a failed xbps-install: ExitUnknownKey with the
// sentence, and ExitFailure in silence as before, where XBPS has already said
// its own piece.
func (a *App) xbpsStop(err error) int {
	if err == nil {
		return ExitOK
	}
	var key *UnknownKeyError
	if errors.As(err, &key) {
		a.failf("%v", key)
		return ExitUnknownKey
	}
	return ExitFailure
}

func (a *App) RepoSync(force bool) error {
	manager, err := a.PackageManager()
	if err != nil {
		return err
	}
	name, args := "pacman", []string{"-Sy", "--noconfirm"}
	if manager == XBPS {
		a.renewUniversalKey()
		return a.xbpsInstall("-S")
	} else if manager == DNF {
		name, args = a.dnfCommand(), []string{"makecache", "-y", "--refresh", "--repo=" + ryokuRepoName}
	} else if force {
		args[0] = "-Syy"
	}
	result := a.run(name, args...)
	if result.Code != 0 && (manager != Pacman || !a.syncOwnList(args)) {
		return fmt.Errorf("%s: exit %d", strings.Join(append([]string{name}, args...), " "), result.Code)
	}
	return nil
}

// syncOwnList refreshes the list of [ryoku] alone. pacman gives up on every
// list after the first source that does not answer, and [ryoku] stands last.
func (a *App) syncOwnList(args []string) bool {
	var conf strings.Builder
	keep, listed := false, false
	for _, line := range strings.Split(a.query("pacman-conf").Output, "\n") {
		if strings.HasPrefix(line, "[") {
			own := line == "["+ryokuRepoName+"]"
			keep, listed = own || line == "[options]", listed || own
		}
		if keep && line != "" {
			conf.WriteString(line + "\n")
		}
	}
	if !listed {
		return false
	}
	file, err := os.CreateTemp("", "ryoku-pacman-*.conf")
	if err != nil {
		return false
	}
	defer os.Remove(file.Name())
	_, err = file.WriteString(conf.String())
	if errors.Join(err, file.Close()) != nil {
		return false
	}
	return a.run("pacman", append([]string{"--config", file.Name()}, args...)...).Code == 0
}

func (a *App) RepoPackages() ([]RepoPackage, error) {
	manager, err := a.PackageManager()
	if err != nil {
		return nil, err
	}
	if manager == DNF {
		if a.cfg.UID != 0 {
			if packages, err := a.dnfSystemRepoPackages(); err == nil {
				return packages, nil
			}
		}
		return a.dnfRepoPackages(false)
	}

	if manager == Pacman {
		result := a.query("pacman", "-Sl", ryokuRepoName)
		if result.Code != 0 {
			return nil, commandError("pacman", []string{"-Sl", ryokuRepoName}, result)
		}
		var packages []RepoPackage
		for _, line := range strings.Split(result.Output, "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 3 && fields[0] == ryokuRepoName {
				packages = append(packages, RepoPackage{Name: fields[1], Version: fields[2], Repository: ryokuRepoName})
			}
		}
		if len(packages) == 0 {
			return nil, fmt.Errorf("the [ryoku] repository package list is empty")
		}
		return packages, nil
	}
	url, err := a.RepoURL()
	if err != nil {
		return nil, err
	}
	result := a.query("xbps-query", "-i", "-M", "--repository", url, "-Rs", "")
	if result.Code != 0 {
		return nil, commandError("xbps-query", []string{"-i", "-M", "--repository", url, "-Rs", ""}, result)
	}
	packages := parseXBPSRepoPackages(result.Output, url)
	if len(packages) == 0 {
		return nil, fmt.Errorf("the Ryoku XBPS repository package list is empty")
	}
	return packages, nil
}
func dnfRepoArgs(command string) []string {
	args := []string{"repoquery", "-y"}
	if command == "dnf5" {
		args = append(args, "--available")
	}
	return append(args, "--repo="+ryokuRepoName, "--qf", dnfRepoQueryFormat)
}

func (a *App) dnfRepoPackages(privileged bool) ([]RepoPackage, error) {
	command := a.dnfCommand()
	args := dnfRepoArgs(command)
	if privileged && a.cfg.UID != 0 {
		args = append([]string{command}, args...)
		command = "sudo"
	}
	return a.queryDNFRepoPackages(command, args)
}

// Status reads the root-refreshed cache without escalating or writing it. If
// the system cache is absent, RepoPackages falls back to the user's DNF view.
func (a *App) dnfSystemRepoPackages() ([]RepoPackage, error) {
	command := a.dnfCommand()
	cacheDir := "/var/cache/dnf"
	if command == "dnf5" {
		cacheDir = "/var/cache/libdnf5"
	}
	args := append([]string{"-C", "--setopt=cachedir=" + cacheDir}, dnfRepoArgs(command)...)
	return a.queryDNFRepoPackages(command, args)
}

func (a *App) queryDNFRepoPackages(command string, args []string) ([]RepoPackage, error) {
	result := a.query(command, args...)
	if result.Code != 0 {
		return nil, commandError(command, args, result)
	}
	packages := parseDNFRepoPackages(result.Output)
	if len(packages) == 0 {
		return nil, fmt.Errorf("the Ryoku DNF repository package list is empty")
	}
	return packages, nil
}

func parseXBPSRepoPackages(output, repository string) []RepoPackage {
	seen := map[string]bool{}
	var packages []RepoPackage
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		match := xbpsPackagePattern.FindStringSubmatch(fields[1])
		if len(match) != 3 || seen[match[1]] {
			continue
		}
		seen[match[1]] = true
		packages = append(packages, RepoPackage{Name: match[1], Version: match[2], Repository: repository})
	}
	sort.Slice(packages, func(i, j int) bool { return packages[i].Name < packages[j].Name })
	return packages
}
func parseDNFRepoPackages(output string) []RepoPackage {
	byName := map[string]RepoPackage{}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.SplitN(strings.TrimSpace(line), "\t", 2)
		if len(fields) != 2 || fields[0] == "" || fields[1] == "" {
			continue
		}
		candidate := RepoPackage{Name: fields[0], Version: normalizeRPMEVR(fields[1]), Repository: ryokuRepoName}
		current, exists := byName[candidate.Name]
		if !exists || compareRPMEVR(current.Version, candidate.Version) < 0 {
			byName[candidate.Name] = candidate
		}
	}
	packages := make([]RepoPackage, 0, len(byName))
	for _, pkg := range byName {
		packages = append(packages, pkg)
	}
	sort.Slice(packages, func(i, j int) bool { return packages[i].Name < packages[j].Name })
	return packages
}

func repoPackageVersion(packages []RepoPackage, name string) (string, error) {
	for _, pkg := range packages {
		if pkg.Name == name {
			return pkg.Version, nil
		}
	}
	return "", fmt.Errorf("%s is not served by the Ryoku repository", name)
}

func (a *App) RepoAvailableVersion(name string) (string, error) {
	packages, err := a.RepoPackages()
	if err != nil {
		return "", err
	}
	return repoPackageVersion(packages, name)
}

// RepoTransactionVersion reads through the same privilege boundary as the
// package transaction. DNF keeps separate metadata caches per user.
func (a *App) RepoTransactionVersion(name string) (string, error) {
	manager, err := a.PackageManager()
	if err != nil {
		return "", err
	}
	if manager != DNF {
		return a.RepoAvailableVersion(name)
	}
	packages, err := a.dnfRepoPackages(true)
	if err != nil {
		return "", err
	}
	return repoPackageVersion(packages, name)
}

func (a *App) RepoInstalledSet(allowDowngrade bool, excluded map[string]bool) ([]string, int, error) {
	manager, err := a.PackageManager()
	if err != nil {
		return nil, 0, err
	}
	var packages []RepoPackage
	if manager == DNF {
		// Updates and channel moves refresh and transact as root. Read the same
		// cache so the decision cannot lag behind the transaction.
		packages, err = a.dnfRepoPackages(true)
	} else {
		packages, err = a.RepoPackages()
	}
	if err != nil {
		return nil, 0, err
	}
	var targets []string
	skipped := 0
	for _, pkg := range packages {
		if excluded[pkg.Name] {
			continue
		}
		installed, ok := a.installedVersion(manager, pkg.Name)
		if !ok {
			continue
		}
		compared := 0
		if ok {
			compared = a.CompareVersions(manager, installed, pkg.Version)
		}
		if manager == DNF {
			if !allowDowngrade {
				if compared > 0 {
					skipped++
					continue
				}
			}
			targets = append(targets, pkg.Name+"-"+pkg.Version)
			continue
		}
		if !allowDowngrade && compared > 0 {
			skipped++
			continue
		}
		target := pkg.Name
		if manager == Pacman {
			target = ryokuRepoName + "/" + target
		}
		targets = append(targets, target)
	}
	sort.Strings(targets)
	return targets, skipped, nil
}

func (a *App) PackageVersion(name string) (string, error) {
	manager, err := a.PackageManager()
	if err != nil {
		return "", err
	}
	version, ok := a.installedVersion(manager, name)
	if !ok {
		return "", ErrRepoAbsent
	}
	return version, nil
}

func (a *App) installedVersion(manager PackageManager, name string) (string, bool) {
	command, args := "pacman", []string{"-Q", name}
	if manager == XBPS {
		command, args = "xbps-query", []string{"-p", "pkgver", name}
	} else if manager == DNF {
		command, args = "rpm", []string{"-q", "--whatprovides", "--qf", "%{EPOCHNUM}:%{VERSION}-%{RELEASE}\n", name}
	}
	result := a.query(command, args...)
	if result.Code != 0 {
		return "", false
	}
	value := strings.TrimSpace(result.Output)
	if manager == DNF {
		value, _, _ = strings.Cut(value, "\n")
		value = normalizeRPMEVR(strings.TrimSpace(value))
	}
	if manager == Pacman {
		value = strings.TrimSpace(strings.TrimPrefix(value, name+" "))
	} else if manager == XBPS {
		value = strings.TrimSpace(strings.TrimPrefix(value, name+"-"))
	}
	return value, value != ""
}

// CompareVersions orders two versions the way manager does: negative when
// installed is older than available, zero when equal or unknown, positive when
// newer. xbps-uhelper answers through its exit status (0, 1 or 255).
func (a *App) CompareVersions(manager PackageManager, installed, available string) int {
	switch manager {
	case DNF:
		return compareRPMEVR(installed, available)
	case XBPS:
		switch a.probe("xbps-uhelper", "cmpver", installed, available).Code {
		case 1:
			return 1
		case 255:
			return -1
		}
		return 0
	}
	result := a.query("vercmp", installed, available)
	if result.Code != 0 {
		return 0
	}
	value, err := strconv.Atoi(strings.TrimSpace(result.Output))
	if err != nil {
		return 0
	}
	return value
}

func commandError(name string, args []string, result Result) error {
	detail := strings.TrimSpace(result.Output)
	if detail == "" {
		detail = fmt.Sprintf("exit %d", result.Code)
	}
	return fmt.Errorf("%s: %s", strings.Join(append([]string{name}, args...), " "), detail)
}

// terraRepoEnabled reports whether dnf currently lists the terra
// repository as enabled, which is the state the switch transaction needs,
// as opposed to terra-release merely being installed.
func (a *App) terraRepoEnabled() bool {
	result := a.query(a.dnfCommand(), "repolist", "enabled", "-q")
	if result.Code != 0 {
		return false
	}
	for _, line := range strings.Split(result.Output, "\n") {
		if fields := strings.Fields(line); len(fields) > 0 && fields[0] == "terra" {
			return true
		}
	}
	return false
}

// terraKeyFingerprints pins the primary OpenPGP signing-key fingerprint of
// Terra's per-release repository key (terra<releasever>/key.asc) so
// terra-release is never installed without signature verification.
var terraKeyFingerprints = map[string]string{
	"41": "13C97683122B3B4C28E5D4133B922F8474A2DEA2",
	"42": "63FBD5230A95AACC5F9D2A19CD9A823AD6A7A542",
	"43": "47F7A5060E38FC07F674D11BE43DBFE05C4F92A3",
	"44": "AE09157A4DE88B497EA1D5D300CDAB43DE226D6F",
	"45": "C2AC02124AF114F086592E3C8DDE7D14C1C23D8C",
}

func (a *App) osReleasePath() string {
	if a.cfg.OSReleasePath != "" {
		return a.cfg.OSReleasePath
	}
	if path := a.getenv("RYOKU_OS_RELEASE"); path != "" {
		return path
	}
	return "/etc/os-release"
}

func (a *App) enableTerraRepo() int {
	if a.probe("rpm", "-q", "terra-release").Code == 0 {
		if a.terraRepoEnabled() {
			return ExitOK
		}
		// The release package is installed but its repository was
		// switched off; turn it back on instead of reinstalling.
		if a.run(a.dnfCommand(), "config-manager", "setopt", "terra.enabled=1").Code == 0 {
			return ExitOK
		}
		return commandExit(a.run(a.dnfCommand(), "config-manager", "--setopt=terra.enabled=1"))
	}

	release := osReleaseVersion(a.osReleasePath())
	wantFingerprint, pinned := terraKeyFingerprints[release]
	if release == "" || !pinned {
		return a.failf("no pinned Terra signing key fingerprint is configured for Fedora %q; refusing to install terra-release without signature verification", release)
	}

	work, err := os.MkdirTemp("", "ryoku-terra-key-*")
	if err != nil {
		return a.failf("create temporary directory: %v", err)
	}
	defer os.RemoveAll(work)
	if err := os.Chmod(work, 0o700); err != nil {
		return a.failf("secure temporary directory: %v", err)
	}

	keyURL := strings.TrimRight(a.cfg.TerraKeyBaseURL, "/") + "/terra" + release + "/key.asc"
	keyData, err := a.fetchKeyBytes(keyURL)
	if err != nil {
		return a.failf("download Terra signing key %s: %v", keyURL, err)
	}
	download := filepath.Join(work, "terra-key.asc")
	if err := os.WriteFile(download, keyData, 0o600); err != nil {
		return a.failf("write Terra signing key: %v", err)
	}

	gnupg := filepath.Join(work, "gnupg")
	if err := os.Mkdir(gnupg, 0o700); err != nil {
		return a.failf("create gpg home: %v", err)
	}
	if res := a.query("gpg", "--batch", "--homedir", gnupg, "--import-options", "import-minimal", "--import", download); res.Code != 0 {
		return a.failf("%v", commandError("gpg", []string{"--import", download}, res))
	}
	list := a.query("gpg", "--batch", "--homedir", gnupg, "--with-colons", "--fingerprint", "--list-keys")
	if list.Code != 0 {
		return a.failf("%v", commandError("gpg", []string{"--list-keys"}, list))
	}
	fingerprint, err := rpmPrimaryFingerprint(list.Output, wantFingerprint)
	if err != nil {
		return a.failf("verify Terra signing key: %v", err)
	}
	verified := filepath.Join(work, "RPM-GPG-KEY-terra"+release)
	if res := a.query("gpg", "--batch", "--homedir", gnupg, "--armor", "--export", "--output", verified, fingerprint); res.Code != 0 {
		return a.failf("%v", commandError("gpg", []string{"--export", fingerprint}, res))
	}
	if code := commandExit(a.run("rpm", "--import", verified)); code != ExitOK {
		return code
	}
	return commandExit(a.run(a.dnfCommand(), "install", "-y",
		"--repofrompath", "terra,https://repos.fyralabs.com/terra"+release,
		"--setopt=terra.gpgcheck=1",
		"--setopt=terra.gpgkey=file://"+verified,
		"terra-release"))
}

func (a *App) fetchKeyBytes(rawURL string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := a.cfg.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}

func rpmPrimaryFingerprint(colons, wantFingerprint string) (string, error) {
	var fingerprints []string
	primaryCount := 0
	wantNext := false
	for _, line := range strings.Split(colons, "\n") {
		fields := strings.Split(line, ":")
		if len(fields) < 10 {
			continue
		}
		switch fields[0] {
		case "pub":
			primaryCount++
			wantNext = true
		case "fpr":
			if wantNext {
				fingerprints = append(fingerprints, strings.ToUpper(fields[9]))
				wantNext = false
			}
		case "sub":
			wantNext = false
		}
	}
	if primaryCount != 1 || len(fingerprints) != 1 {
		return "", fmt.Errorf("release key contains %d primary keys; expected exactly one", primaryCount)
	}
	if fingerprints[0] != wantFingerprint {
		return "", fmt.Errorf("release key fingerprint is %s; expected %s", fingerprints[0], wantFingerprint)
	}
	return fingerprints[0], nil
}

const (
	universalRepoURL  = "https://universalrepo.pages.dev/void"
	universalRepoFile = "ryoku-universal.repo"
	// universalRepoFingerprint and universalRepoPublicKeyDERHash pin the
	// UniversalRepository signing key published in its Void guide.
	universalRepoFingerprint = "24:31:74:2d:c9:be:6e:67:29:4b:1a:54:8c:54:9a:e7"
	// they signed with this one until 25 December 2026
	universalRepoRetiredFingerprint = "0f:fa:c3:8e:fd:cd:c9:52:88:f0:34:ca:df:6c:c6:fa"
	universalRepoPublicKeyDERHash   = "68968dfcb6674bc3bde225c86b4cb548481d6420d001699d4658a30f6557e842"
)

var xbpsPublicKeyPattern = regexp.MustCompile(`(?s)<key>public-key</key>\s*<data>(.*?)</data>`)

// enableUniversalRepo verifies UniversalRepository's signing key in an
// isolated XBPS root first, installs that verified key into the host
// keyring, writes the repository entry, and syncs without -y so other
// configured repositories are neither conflated with it nor auto-trusted.
func (a *App) enableUniversalRepo() int {
	if code := a.importUniversalKey(); code != ExitOK {
		return code
	}
	return a.xbpsStop(a.xbpsInstall("-S"))
}

// renewUniversalKey replaces a retired key on a host that already uses the
// repository. XBPS would otherwise ask about a key nobody told the user about.
// A failure leaves the rest of the sync alone.
func (a *App) renewUniversalKey() {
	if !a.universalRepoEnabled() {
		return
	}
	if _, err := os.Stat(filepath.Join(a.cfg.XBPSKeyDir, universalRepoFingerprint+".plist")); err == nil {
		os.Remove(filepath.Join(a.cfg.XBPSKeyDir, universalRepoRetiredFingerprint+".plist"))
		return
	}
	if a.importUniversalKey() != ExitOK {
		fmt.Fprintln(a.cfg.Stderr, "ryoku-host: could not renew the UniversalRepository signing key, its packages wait for the next update")
	}
}

func (a *App) importUniversalKey() int {
	tmpRoot, err := os.MkdirTemp("", "ryoku-universal-xbps-*")
	if err != nil {
		return a.failf("create temporary XBPS root: %v", err)
	}
	defer os.RemoveAll(tmpRoot)
	tmpKeys := filepath.Join(tmpRoot, "var", "db", "xbps", "keys")
	if err := os.MkdirAll(tmpKeys, 0o755); err != nil {
		return a.failf("create temporary XBPS key dir: %v", err)
	}

	// XBPS still prompts for a new key under -y. Answer once in the empty
	// root with no packages or other repositories. Only the verified key
	// may leave that root, and the system sync keeps its original stdin.
	probe := a.cfg.Runner.Run(Command{
		Name:   "xbps-install",
		Args:   []string{"-r", tmpRoot, "-i", "--repository=" + universalRepoURL, "-Sy"},
		Stdin:  strings.NewReader("y\n"),
		Stdout: a.cfg.Stdout,
		Stderr: a.cfg.Stderr,
	})
	if code := commandExit(probe); code != ExitOK {
		return code
	}

	return a.configureUniversalRepo(tmpKeys)
}

func (a *App) configureUniversalRepo(keyDir string) int {
	plistBytes, err := readVerifiedUniversalKey(keyDir)
	if err != nil {
		return a.failf("%v", err)
	}

	// The shipped XBPS include reads this opt-in after the distribution mirrors.
	path := filepath.Join(a.xbpsConfigDir(), universalRepoFile)
	info, err := os.Lstat(path)
	if err != nil && !os.IsNotExist(err) {
		return a.failf("check %s: %v", path, err)
	}
	if info != nil && (!info.Mode().IsRegular() || !a.universalRepoEnabled()) {
		return a.failf("refusing to replace local repository settings in %s", path)
	}

	if err := os.MkdirAll(a.cfg.XBPSKeyDir, 0o755); err != nil {
		return a.failf("create %s: %v", a.cfg.XBPSKeyDir, err)
	}
	keyPath := filepath.Join(a.cfg.XBPSKeyDir, universalRepoFingerprint+".plist")
	if err := os.WriteFile(keyPath, plistBytes, 0o644); err != nil {
		return a.failf("write %s: %v", keyPath, err)
	}
	os.Remove(filepath.Join(a.cfg.XBPSKeyDir, universalRepoRetiredFingerprint+".plist"))

	if info == nil {
		if err := replaceFile(path, "repository="+universalRepoURL+"\n", 0o644); err != nil {
			return a.failf("write %s: %v", path, err)
		}
	}
	return ExitOK
}

// readVerifiedUniversalKey ensures the isolated keyring holds only the
// pinned UniversalRepository key plist and checks the RSA public-key DER
// digest inside the plist rather than trusting the filename alone.
func readVerifiedUniversalKey(keyDir string) ([]byte, error) {
	entries, err := os.ReadDir(keyDir)
	if err != nil {
		return nil, fmt.Errorf("read isolated XBPS keyring: %w", err)
	}
	var plists []string
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".plist") {
			plists = append(plists, entry.Name())
		}
	}
	expected := universalRepoFingerprint + ".plist"
	if len(plists) != 1 || plists[0] != expected {
		return nil, fmt.Errorf("UniversalRepository signing key does not match the documented fingerprint %s (got %v); refusing to trust it", universalRepoFingerprint, plists)
	}
	body, err := os.ReadFile(filepath.Join(keyDir, expected))
	if err != nil {
		return nil, fmt.Errorf("read UniversalRepository key plist: %w", err)
	}
	if err := verifyUniversalKeyPlist(body); err != nil {
		return nil, err
	}
	return body, nil
}

func verifyUniversalKeyPlist(body []byte) error {
	match := xbpsPublicKeyPattern.FindSubmatch(body)
	if match == nil {
		return fmt.Errorf("UniversalRepository key plist lacks public-key data; refusing to trust it")
	}
	cleaned := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, string(match[1]))
	pemBytes, err := base64.StdEncoding.DecodeString(cleaned)
	if err != nil {
		return fmt.Errorf("decode UniversalRepository key plist: %w", err)
	}
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return fmt.Errorf("UniversalRepository key plist does not contain a valid PEM public key")
	}
	sum := sha256.Sum256(block.Bytes)
	if hex.EncodeToString(sum[:]) != universalRepoPublicKeyDERHash {
		return fmt.Errorf("UniversalRepository signing public key digest mismatch; refusing to trust it")
	}
	return nil
}
