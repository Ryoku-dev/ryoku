// bridge_verify.go is the bridge's `verify` and `verify.cancel` ops: the
// optional Check chapter's look at the image the user booted. Four checks run
// in order, each streamed as `verify` events and summed up in the reply:
//
//   - media: the live filesystem against the sha512 the ISO builder wrote next
//     to it on the boot medium, hashed here with progress by bytes read
//   - signature: the live filesystem's detached signature, when the image carries one,
//     against the Ryoku release key the payload ships
//   - keyring: the live keyring holds Arch's master keys or Ryoku's XBPS
//     keys, and the payload's release key has the pinned fingerprint
//   - release: what the image says it is (version, codename, variant, commit)
//
// Every check is read-only. A check that cannot run reports skipped with the
// reason; ok only ever means the check ran on real files and passed. A dry run
// runs the checks the dev box can (keyring, release key, release) for real and
// paces the media and signature checks over a test fixture, reported skipped.
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"ryoku-i18n"
)

const (
	// ryokuReleaseFingerprint pins the key every Ryoku release is signed with
	// (README "Install", keys/ryoku-release-key.pub.asc).
	ryokuReleaseFingerprint = "EB6D3C0F55A7B3CABA6B2838847B274F025DD6E3"
	// ryokuVerifyURL is where the user compares the fingerprint on another device.
	ryokuVerifyURL = "https://ryoku.dev/verify#before-boot"
)

// The places the checks read, vars so a test stands in fixtures.
var (
	// verifyBootDir is archiso's install_dir on the mounted boot medium.
	verifyBootDir = archLiveMount + "/arch/x86_64"
	// verifyCopyToRAM is where archiso keeps the image after copytoram, when
	// the boot medium is already gone.
	verifyCopyToRAM = "/run/archiso/copytoram"
	// verifyPayloadDir is the baked repo payload (.payload, variant, keys/).
	verifyPayloadDir = "/usr/share/ryoku"
	// verifyArchTrusted lists Arch's master keys, "FPR:4:" per line.
	verifyArchTrusted = "/usr/share/pacman/keyrings/archlinux-trusted"
	// verifyListKeys lists the live pacman keyring without changing it.
	verifyListKeys = func(ctx context.Context) ([]byte, error) {
		cmd := exec.CommandContext(ctx, "pacman-key", "--list-keys")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			if line := lastLine(stderr.String()); line != "" {
				return out, fmt.Errorf("%s", line)
			}
			return out, err
		}
		return out, nil
	}
	// verifyPace slows simulated and fixture checks in a dry run so the GUI's
	// progress is visible; tests set it to zero.
	verifyPace = 1400 * time.Millisecond
)

// bridgeVerifyEvent streams one check's state.
type bridgeVerifyEvent struct {
	Event    string  `json:"event"`
	ID       string  `json:"id"`
	Label    string  `json:"label"`
	State    string  `json:"state"`
	Detail   string  `json:"detail"`
	Progress float64 `json:"progress"`
}

// verifyResult is one check's outcome in the reply.
type verifyResult struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	State  string `json:"state"`
	Detail string `json:"detail"`
}

// verifyRelease is what the image says it is.
type verifyRelease struct {
	Version  string `json:"version"`
	Codename string `json:"codename"`
	Variant  string `json:"variant"`
	Commit   string `json:"commit"`
	Date     string `json:"date"`
}

// verifyReply is the `verify` op's result.
type verifyReply struct {
	OK          bool           `json:"ok"`
	Cancelled   bool           `json:"cancelled"`
	Results     []verifyResult `json:"results"`
	Fingerprint string         `json:"fingerprint"`
	VerifyURL   string         `json:"verifyUrl"`
	Release     verifyRelease  `json:"release"`
}

const (
	verifyRunning = "running"
	verifyOK      = "ok"
	verifyFailed  = "failed"
	verifySkipped = "skipped"
)

// verifyRuns holds the cancel of each bridge's running verify. The bridge
// struct belongs to bridge.go; a verify is the only state this file keeps.
var (
	verifyMu   sync.Mutex
	verifyRuns = map[*bridge]context.CancelFunc{}
)

// verify starts the checks; the reply arrives when they end, after their events.
func (b *bridge) verify(req bridgeRequest) {
	ctx, cancel := context.WithCancel(context.Background())
	verifyMu.Lock()
	if verifyRuns[b] != nil {
		verifyMu.Unlock()
		cancel()
		b.reply(req.ID, nil, bridgeErr("A check is already running."))
		return
	}
	verifyRuns[b] = cancel
	verifyMu.Unlock()

	env := verifyEnvFor(b.dry)
	b.installs.Add(1)
	go func() {
		defer b.installs.Done()
		res := runVerify(ctx, env, b.emit)
		verifyMu.Lock()
		delete(verifyRuns, b)
		verifyMu.Unlock()
		cancel()
		b.reply(req.ID, res, nil)
	}()
}

// verifyCancel stops a running verify; its reply then reports cancelled.
func (b *bridge) verifyCancel() {
	verifyMu.Lock()
	cancel := verifyRuns[b]
	verifyMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// verifyEnv is where one run looks.
type verifyEnv struct {
	dry         bool
	bootDir     string
	copyToRAM   string
	payloadDir  string // .payload and variant (live); "" in a dry run
	repoRoot    string // the checkout a dry run reads VERSION/CODENAME from
	keyFile     string
	trustedFile string
	xbpsKeys    string
}

func (env verifyEnv) image() string {
	names := []string{"airootfs.sfs", "airootfs.erofs"}
	if env.xbpsKeys != "" {
		names = []string{"squashfs.img"}
	}
	for _, name := range names {
		path := filepath.Join(env.bootDir, name)
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}

func verifyEnvFor(dry bool) verifyEnv {
	env := verifyEnv{
		dry:         dry,
		bootDir:     verifyBootDir,
		copyToRAM:   verifyCopyToRAM,
		payloadDir:  verifyPayloadDir,
		keyFile:     filepath.Join(verifyPayloadDir, "keys", "ryoku-release-key.pub.asc"),
		trustedFile: verifyArchTrusted,
	}
	if isVoidVariant(readTrim(filepath.Join(env.payloadDir, "variant"))) {
		env.bootDir, env.copyToRAM = voidLiveMount+"/LiveOS", ""
		env.xbpsKeys = "/var/db/xbps/keys"
	}
	if dry {
		if dir := os.Getenv("RYOKU_VERIFY_BOOT"); dir != "" {
			env.bootDir = dir
		}
		if root := verifyRepoRoot(); root != "" {
			env.payloadDir, env.repoRoot = "", root
			env.keyFile = filepath.Join(root, "keys", "ryoku-release-key.pub.asc")
		}
	}
	return env
}

// verifyRepoRoot finds the checkout a dry run runs from: $RYOKU_REPO, else the
// first parent of the working directory or the binary that holds the key.
func verifyRepoRoot() string {
	var starts []string
	if root := os.Getenv("RYOKU_REPO"); root != "" {
		starts = append(starts, root)
	}
	if wd, err := os.Getwd(); err == nil {
		starts = append(starts, wd)
	}
	if exe, err := os.Executable(); err == nil {
		starts = append(starts, filepath.Dir(exe))
	}
	for _, dir := range starts {
		for {
			if _, err := os.Stat(filepath.Join(dir, "keys", "ryoku-release-key.pub.asc")); err == nil {
				if _, err := os.Stat(filepath.Join(dir, "VERSION")); err == nil {
					return dir
				}
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return ""
}

// verifyCheck is one check in run order.
type verifyCheck struct {
	id, label string
	run       func(ctx context.Context, env verifyEnv, step func(progress float64, detail string), rel *verifyRelease) (string, string)
}

func verifyChecks() []verifyCheck {
	return []verifyCheck{
		{"media", i18n.T("Installer image"), checkMedia},
		{"signature", i18n.T("Image signature"), checkSignature},
		{"keyring", i18n.T("Package keys"), checkKeyring},
		{"release", i18n.T("Release"), checkRelease},
	}
}

// runVerify runs every check in order, streaming through emit.
func runVerify(ctx context.Context, env verifyEnv, emit func(any)) verifyReply {
	reply := verifyReply{
		OK:          true,
		Fingerprint: formatFingerprint(ryokuReleaseFingerprint),
		VerifyURL:   ryokuVerifyURL,
	}
	for _, c := range verifyChecks() {
		if ctx.Err() != nil {
			reply.Cancelled = true
			reply.OK = false
			detail := i18n.T("Cancelled.")
			emit(bridgeVerifyEvent{"verify", c.id, c.label, verifySkipped, detail, 0})
			reply.Results = append(reply.Results, verifyResult{c.id, c.label, verifySkipped, detail})
			continue
		}
		var last time.Time
		lastP := -1.0
		step := func(p float64, detail string) {
			// a few events a second, and every whole percent at most
			if p < 1 && p-lastP < 0.01 && time.Since(last) < 150*time.Millisecond {
				return
			}
			last, lastP = time.Now(), p
			emit(bridgeVerifyEvent{"verify", c.id, c.label, verifyRunning, detail, clamp01(p)})
		}
		step(0, "")
		state, detail := c.run(ctx, env, step, &reply.Release)
		if ctx.Err() != nil && state != verifyFailed {
			state, detail = verifySkipped, i18n.T("Cancelled.")
			reply.Cancelled = true
		}
		if state != verifyOK && state != verifySkipped {
			state = verifyFailed
		}
		if state == verifyFailed || reply.Cancelled {
			reply.OK = false
		}
		emit(bridgeVerifyEvent{"verify", c.id, c.label, state, detail, 1})
		reply.Results = append(reply.Results, verifyResult{c.id, c.label, state, detail})
	}
	return reply
}

// checkMedia hashes the live image the machine booted.
func checkMedia(ctx context.Context, env verifyEnv, step func(float64, string), _ *verifyRelease) (string, string) {
	image := env.image()
	if image == "" {
		if env.dry {
			return verifySimulatedHash(ctx, step)
		}
		if _, err := os.Stat(env.copyToRAM); err == nil {
			return verifySkipped, i18n.T("The image was copied to memory at boot and the boot medium is no longer mounted.")
		}
		return verifySkipped, i18n.T("Not booted from Ryoku installer media.")
	}
	sum := strings.TrimSuffix(image, filepath.Ext(image)) + ".sha512"
	want, err := readSha512(sum, filepath.Base(image))
	if err != nil {
		return verifyFailed, err.Error()
	}
	got, err := hashFile(ctx, image, step, 0)
	if err != nil {
		if ctx.Err() != nil {
			return verifySkipped, i18n.T("Cancelled.")
		}
		return verifyFailed, i18n.Tf("Could not read the image: %s", err)
	}
	if got != want {
		return verifyFailed, i18n.Tf("The image does not match its checksum (sha512 %s, expected %s). The medium may be damaged: write it again.", got[:16], want[:16])
	}
	prefix := ""
	if env.dry {
		prefix = i18n.T("Dry run: ")
	}
	return verifyOK, prefix + i18n.Tf("sha512 %s matches.", got[:16])
}

// verifySimulatedHash paces the media check over an in-memory fixture: the
// streaming hash runs for real, the medium does not, so the state is skipped.
func verifySimulatedHash(ctx context.Context, step func(float64, string)) (string, string) {
	const size = 8 << 20
	fixture := bytes.Repeat([]byte("ryoku shinkigen dry run fixture\n"), size/32)
	if _, err := hashReader(ctx, bytes.NewReader(fixture), int64(len(fixture)), step, verifyPace); err != nil {
		return verifySkipped, i18n.T("Cancelled.")
	}
	return verifySkipped, i18n.T("Dry run: simulated on a test fixture, no boot medium was read.")
}

// readSha512 reads the sha512sum line for name ("<hex>  <name>").
func readSha512(path, name string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", errors.New(i18n.Tf("The image has no checksum file: %s", err))
	}
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if len(f) == 1 || strings.TrimPrefix(f[1], "*") == name {
			if sum := strings.ToLower(f[0]); len(sum) == 128 && isHex(sum) {
				return sum, nil
			}
		}
	}
	return "", errors.New(i18n.T("The image's checksum file holds no sha512 for it."))
}

// hashFile is the sha512 of a file, reporting progress by bytes read.
func hashFile(ctx context.Context, path string, step func(float64, string), pace time.Duration) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	return hashReader(ctx, f, st.Size(), step, pace)
}

// hashReader streams r into sha512; pace > 0 stretches it to about that long.
func hashReader(ctx context.Context, r io.Reader, size int64, step func(float64, string), pace time.Duration) (string, error) {
	h := sha512.New()
	buf := make([]byte, 1<<20)
	var done int64
	start := time.Now()
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := r.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
			done += int64(n)
			if size > 0 {
				step(float64(done)/float64(size), i18n.Tf("%s of %s", humanBytes(done), humanBytes(size)))
				if pace > 0 {
					if ahead := time.Duration(float64(pace)*float64(done)/float64(size)) - time.Since(start); ahead > 0 {
						select {
						case <-ctx.Done():
						case <-time.After(ahead):
						}
					}
				}
			}
		}
		if err == io.EOF {
			return hex.EncodeToString(h.Sum(nil)), nil
		}
		if err != nil {
			return "", err
		}
	}
}

// checkSignature verifies the live filesystem's detached signature with the payload key.
func checkSignature(ctx context.Context, env verifyEnv, step func(float64, string), _ *verifyRelease) (string, string) {
	image := env.image()
	sig := image + ".sig"
	if _, err := os.Stat(sig); image == "" || err != nil {
		if env.dry {
			if !verifyWait(ctx, step, verifyPace/2) {
				return verifySkipped, i18n.T("Cancelled.")
			}
			return verifySkipped, i18n.T("Dry run: simulated, there is no boot medium to check.")
		}
		if image == "" {
			return verifySkipped, i18n.T("Not booted from Ryoku installer media.")
		}
		return verifySkipped, i18n.T("This image carries no signature of its own; check the ISO's signature on another device.")
	}
	home, cleanup, err := gpgHome()
	if err != nil {
		return verifyFailed, i18n.Tf("Could not prepare gpg: %s", err)
	}
	defer cleanup()
	fpr, err := keyFingerprint(ctx, home, env.keyFile)
	if err != nil {
		return verifyFailed, err.Error()
	}
	if fpr != ryokuReleaseFingerprint {
		return verifyFailed, i18n.Tf("The release key in the image has the wrong fingerprint (%s).", formatFingerprint(fpr))
	}
	if out, err := exec.CommandContext(ctx, "gpg", "--homedir", home, "--batch", "--quiet", "--import", env.keyFile).CombinedOutput(); err != nil {
		return verifyFailed, i18n.Tf("Could not import the release key: %s", def(lastLine(string(out)), err.Error()))
	}
	f, err := os.Open(image)
	if err != nil {
		return verifyFailed, i18n.Tf("Could not read the image: %s", err)
	}
	defer f.Close()
	st, _ := f.Stat()
	cmd := exec.CommandContext(ctx, "gpg", "--homedir", home, "--batch", "--status-fd", "1", "--verify", sig, "-")
	cmd.Stdin = &progressReader{r: f, size: st.Size(), step: step}
	out, _ := cmd.Output() // the status lines decide, not the exit code alone
	if ctx.Err() != nil {
		return verifySkipped, i18n.T("Cancelled.")
	}
	signer := validSigner(string(out))
	switch {
	case signer == ryokuReleaseFingerprint:
		return verifyOK, i18n.Tf("Signed by Ryoku Releases, %s.", formatFingerprint(signer))
	case signer != "":
		return verifyFailed, i18n.Tf("Signed by an unexpected key (%s).", formatFingerprint(signer))
	default:
		return verifyFailed, i18n.T("The image's signature does not verify against the Ryoku release key.")
	}
}

// validSigner is the primary fingerprint of a good signature in gpg's status
// output ("[GNUPG:] VALIDSIG <fpr> ... <primary fpr>"), or "".
func validSigner(status string) string {
	for _, line := range strings.Split(status, "\n") {
		f := strings.Fields(line)
		if len(f) >= 3 && f[0] == "[GNUPG:]" && f[1] == "VALIDSIG" {
			if len(f) >= 12 {
				return strings.ToUpper(f[11])
			}
			return strings.ToUpper(f[2])
		}
	}
	return ""
}

// progressReader reports bytes read through step.
type progressReader struct {
	r    io.Reader
	size int64
	done int64
	step func(float64, string)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.done += int64(n)
	if p.size > 0 {
		p.step(float64(p.done)/float64(p.size), i18n.Tf("%s of %s", humanBytes(p.done), humanBytes(p.size)))
	}
	return n, err
}

// Compare the live XBPS trust store with the exact public keys baked in
// the payload. A matching file name alone does not establish a matching key.
func checkXBPSKeys(env verifyEnv) (string, string) {
	keys, err := filepath.Glob(filepath.Join(env.payloadDir, "void/packages/srcpkgs/ryoku-keyring/files/*.plist"))
	if err != nil || len(keys) == 0 {
		return verifyFailed, i18n.T("This image has no Ryoku XBPS signing keys.")
	}
	for _, path := range keys {
		want, err := os.ReadFile(path)
		if err != nil || len(want) == 0 {
			return verifyFailed, i18n.Tf("Could not read the Ryoku XBPS key %s.", filepath.Base(path))
		}
		got, err := os.ReadFile(filepath.Join(env.xbpsKeys, filepath.Base(path)))
		if err != nil || !bytes.Equal(got, want) {
			return verifyFailed, i18n.Tf("The live XBPS key %s is missing or does not match this image.", filepath.Base(path))
		}
	}
	return verifyOK, i18n.T("The live XBPS keys match this image.")
}

func checkArchKeys(ctx context.Context, env verifyEnv, step func(float64, string)) (string, string) {
	out, err := verifyListKeys(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return verifySkipped, i18n.T("Cancelled.")
		}
		return verifyFailed, i18n.Tf("The pacman keyring is not ready: %s", err)
	}
	have := map[string]bool{}
	for _, fpr := range fingerprintRe.FindAllString(string(out), -1) {
		have[strings.ToUpper(fpr)] = true
	}
	if len(have) == 0 {
		return verifyFailed, i18n.T("The pacman keyring is empty: it has not been populated yet.")
	}
	step(0.4, "")
	masters, err := archMasterKeys(env.trustedFile)
	if err != nil {
		return verifyFailed, err.Error()
	}
	missing := 0
	for _, m := range masters {
		if !have[m] {
			missing++
		}
	}
	if missing > 0 {
		return verifyFailed, i18n.Tf("%d of %d Arch master keys are missing from the pacman keyring.", missing, len(masters))
	}
	return verifyOK, i18n.Tf("Keyring ready, %d of %d Arch master keys.", len(masters), len(masters))
}

func checkKeyring(ctx context.Context, env verifyEnv, step func(float64, string), _ *verifyRelease) (string, string) {
	var state, detail string
	if env.xbpsKeys != "" {
		state, detail = checkXBPSKeys(env)
	} else {
		state, detail = checkArchKeys(ctx, env, step)
	}
	if state != verifyOK {
		return state, detail
	}
	step(0.7, "")
	home, cleanup, err := gpgHome()
	if err != nil {
		return verifyFailed, i18n.Tf("Could not prepare gpg: %s", err)
	}
	defer cleanup()
	fpr, err := keyFingerprint(ctx, home, env.keyFile)
	if err != nil {
		if ctx.Err() != nil {
			return verifySkipped, i18n.T("Cancelled.")
		}
		return verifyFailed, err.Error()
	}
	if fpr != ryokuReleaseFingerprint {
		return verifyFailed, i18n.Tf("The release key in the image has the wrong fingerprint (%s).", formatFingerprint(fpr))
	}
	return verifyOK, detail + " " + i18n.Tf("Release key %s.", formatFingerprint(fpr))
}

var fingerprintRe = regexp.MustCompile(`\b[0-9A-Fa-f]{40}\b`)

// archMasterKeys reads archlinux-trusted: the keys at full trust (4) are the masters.
func archMasterKeys(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New(i18n.Tf("Could not read Arch's master key list: %s", err))
	}
	defer f.Close()
	var keys []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		p := strings.Split(strings.TrimSpace(sc.Text()), ":")
		if len(p) >= 2 && p[1] == "4" && len(p[0]) == 40 && isHex(p[0]) {
			keys = append(keys, strings.ToUpper(p[0]))
		}
	}
	if len(keys) == 0 {
		return nil, errors.New(i18n.T("Arch's master key list is empty."))
	}
	return keys, nil
}

// keyFingerprint reads a key file's primary fingerprint with gpg --show-keys.
func keyFingerprint(ctx context.Context, home, keyFile string) (string, error) {
	if _, err := os.Stat(keyFile); err != nil {
		return "", errors.New(i18n.Tf("The release key is missing from the image: %s", err))
	}
	out, err := exec.CommandContext(ctx, "gpg", "--homedir", home, "--batch", "--with-colons", "--show-keys", keyFile).Output()
	if err != nil {
		return "", errors.New(i18n.Tf("gpg could not read the release key: %s", err))
	}
	inPub := false
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Split(line, ":")
		switch {
		case f[0] == "pub":
			inPub = true
		case f[0] == "sub":
			inPub = false
		case f[0] == "fpr" && inPub && len(f) > 9:
			return strings.ToUpper(f[9]), nil
		}
	}
	return "", errors.New(i18n.T("gpg found no key in the release key file."))
}

// gpgHome is a throwaway GNUPGHOME; cleanup stops its agents and removes it.
func gpgHome() (string, func(), error) {
	dir, err := os.MkdirTemp("", "ryoku-verify-gnupg-")
	if err != nil {
		return "", nil, err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		os.RemoveAll(dir)
		return "", nil, err
	}
	return dir, func() {
		_ = exec.Command("gpgconf", "--homedir", dir, "--kill", "all").Run()
		os.RemoveAll(dir)
	}, nil
}

// checkRelease reports the image's stamp (the checkout's, in a dry run).
func checkRelease(ctx context.Context, env verifyEnv, _ func(float64, string), rel *verifyRelease) (string, string) {
	if env.repoRoot != "" {
		rel.Version = readTrim(filepath.Join(env.repoRoot, "VERSION"))
		rel.Codename = readTrim(filepath.Join(env.repoRoot, "CODENAME"))
		rel.Variant = sysVariant()
		if out, err := exec.CommandContext(ctx, "git", "-C", env.repoRoot, "rev-parse", "HEAD").Output(); err == nil {
			rel.Commit = strings.TrimSpace(string(out))
		}
		if out, err := exec.CommandContext(ctx, "git", "-C", env.repoRoot, "log", "-1", "--pretty=%cI").Output(); err == nil {
			rel.Date = strings.TrimSpace(string(out))
		}
		return verifyOK, i18n.T("Dry run: ") + releaseLine(*rel)
	}
	data, err := os.ReadFile(filepath.Join(env.payloadDir, ".payload"))
	if err != nil {
		return verifySkipped, i18n.T("This image has no release stamp.")
	}
	for _, line := range strings.Split(string(data), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		switch k {
		case "version":
			rel.Version = v
		case "name":
			rel.Codename = v
		case "commit":
			rel.Commit = v
		case "date":
			rel.Date = v
		}
	}
	rel.Variant = def(readTrim(filepath.Join(env.payloadDir, "variant")), "plain")
	return verifyOK, releaseLine(*rel)
}

// releaseLine reads "Ryoku 2.0.0 Hyperion, plain, commit 1a2b3c4d5e6f".
func releaseLine(r verifyRelease) string {
	commit := r.Commit
	if len(commit) > 12 {
		commit = commit[:12]
	}
	return i18n.Tf("Ryoku %s %s, %s, commit %s.", def(r.Version, "?"), def(r.Codename, "?"), def(r.Variant, "?"), def(commit, "?"))
}

// verifyWait paces a simulated check for d, reporting progress; false if cancelled.
func verifyWait(ctx context.Context, step func(float64, string), d time.Duration) bool {
	const ticks = 10
	for i := 1; i <= ticks; i++ {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(d / ticks):
		}
		step(float64(i)/ticks, "")
	}
	return true
}

// formatFingerprint groups a fingerprint in fours: "EB6D 3C0F ... D6E3".
func formatFingerprint(fpr string) string {
	var groups []string
	for i := 0; i < len(fpr); i += 4 {
		groups = append(groups, fpr[i:min(i+4, len(fpr))])
	}
	return strings.Join(groups, " ")
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.2f GiB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.0f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KiB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func readTrim(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

func isHex(s string) bool {
	for _, c := range s {
		if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return false
		}
	}
	return true
}

func clamp01(p float64) float64 {
	return max(0, min(1, p))
}
