package main

import (
	"bytes"
	"context"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// repoReleaseKey is the checked-in release key the dry run and the ISO payload use.
func repoReleaseKey(t *testing.T) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("..", "..", "keys", "ryoku-release-key.pub.asc"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Skipf("release key not in this checkout: %v", err)
	}
	return p
}

func needGPG(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("gpg"); err != nil {
		t.Skip("gpg not installed")
	}
}

// bootFixture writes an airootfs image and its sha512 file as mkarchiso does.
func bootFixture(t *testing.T, data []byte, sum string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "airootfs.sfs"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "airootfs.sha512"), []byte(sum+"  airootfs.sfs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func fixtureData() ([]byte, string) {
	data := bytes.Repeat([]byte("0123456789abcdef"), (3<<20)/16)
	s := sha512.Sum512(data)
	return data, hex.EncodeToString(s[:])
}

func noStep(float64, string) {}

func TestVerifyMedia(t *testing.T) {
	data, sum := fixtureData()
	t.Run("match", func(t *testing.T) {
		var last float64
		state, detail := checkMedia(context.Background(), verifyEnv{bootDir: bootFixture(t, data, sum)}, func(p float64, _ string) { last = p }, nil)
		if state != verifyOK || !strings.Contains(detail, sum[:16]) {
			t.Fatalf("state %q detail %q, want ok naming the sum", state, detail)
		}
		if last != 1 {
			t.Errorf("last progress %v, want 1 after reading every byte", last)
		}
	})
	t.Run("mismatch", func(t *testing.T) {
		bad := strings.Repeat("0", 128)
		state, detail := checkMedia(context.Background(), verifyEnv{bootDir: bootFixture(t, data, bad)}, noStep, nil)
		if state != verifyFailed {
			t.Fatalf("state %q detail %q, want failed", state, detail)
		}
	})
	t.Run("no medium", func(t *testing.T) {
		env := verifyEnv{bootDir: filepath.Join(t.TempDir(), "missing"), copyToRAM: filepath.Join(t.TempDir(), "missing")}
		if state, _ := checkMedia(context.Background(), env, noStep, nil); state != verifySkipped {
			t.Fatalf("state %q, want skipped without a boot medium", state)
		}
	})
	t.Run("dry run never reports ok without a medium", func(t *testing.T) {
		old := verifyPace
		verifyPace = 0
		defer func() { verifyPace = old }()
		env := verifyEnv{dry: true, bootDir: filepath.Join(t.TempDir(), "missing")}
		if state, _ := checkMedia(context.Background(), env, noStep, nil); state != verifySkipped {
			t.Fatalf("state %q, want skipped for a simulated check", state)
		}
	})
}

func TestVerifyKeyring(t *testing.T) {
	needGPG(t)
	key := repoReleaseKey(t)
	masters := []string{strings.Repeat("A", 40), strings.Repeat("B", 40)}
	trusted := filepath.Join(t.TempDir(), "archlinux-trusted")
	body := masters[0] + ":4:\n" + masters[1] + ":4:\n" + strings.Repeat("C", 40) + ":3:\n"
	if err := os.WriteFile(trusted, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	old := verifyListKeys
	defer func() { verifyListKeys = old }()
	list := func(fprs ...string) func(context.Context) ([]byte, error) {
		return func(context.Context) ([]byte, error) {
			var b strings.Builder
			for _, f := range fprs {
				b.WriteString("pub   rsa4096 2011-08-12 [SC]\n      " + f + "\nuid   [ full ] Someone\n\n")
			}
			return []byte(b.String()), nil
		}
	}
	env := verifyEnv{keyFile: key, trustedFile: trusted}

	verifyListKeys = list(masters...)
	if state, detail := checkKeyring(context.Background(), env, noStep, nil); state != verifyOK || !strings.Contains(detail, formatFingerprint(ryokuReleaseFingerprint)) {
		t.Fatalf("state %q detail %q, want ok naming the release fingerprint", state, detail)
	}
	verifyListKeys = list(masters[0])
	if state, _ := checkKeyring(context.Background(), env, noStep, nil); state != verifyFailed {
		t.Fatalf("state %q, want failed with a master key missing", state)
	}
	verifyListKeys = func(context.Context) ([]byte, error) { return nil, errors.New("keyring not initialised") }
	if state, _ := checkKeyring(context.Background(), env, noStep, nil); state != verifyFailed {
		t.Fatalf("state %q, want failed when pacman-key cannot list", state)
	}
}

func TestVerifyVoidMediaAndKeys(t *testing.T) {
	needGPG(t)
	payload := t.TempDir()
	old := verifyPayloadDir
	verifyPayloadDir = payload
	t.Cleanup(func() { verifyPayloadDir = old })
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(payload, "variant"), []byte("void\n"))
	write(filepath.Join(payload, ".payload"), []byte("version=2.0.0\nname=Hyperion\n"))
	env := verifyEnvFor(false)
	if env.bootDir != "/run/initramfs/live/LiveOS" || env.xbpsKeys != "/var/db/xbps/keys" {
		t.Fatalf("Void verification paths: %+v", env)
	}
	env.bootDir, env.xbpsKeys, env.keyFile = t.TempDir(), t.TempDir(), repoReleaseKey(t)
	data, sum := fixtureData()
	image := filepath.Join(env.bootDir, "squashfs.img")
	write(image, data)
	write(filepath.Join(env.bootDir, "squashfs.sha512"), []byte(sum+"  squashfs.img\n"))
	write(filepath.Join(payload, "void/packages/srcpkgs/ryoku-keyring/files/sample.plist"), []byte("expected key"))
	key := filepath.Join(env.xbpsKeys, "sample.plist")
	write(key, []byte("expected key"))
	ctx := context.Background()
	reply := runVerify(ctx, env, func(any) {})
	if !reply.OK || reply.Release.Variant != variantVoid || reply.Results[0].State != verifyOK ||
		reply.Results[1].State != verifySkipped || !strings.Contains(reply.Results[1].Detail, "no signature") ||
		reply.Results[2].State != verifyOK || !strings.Contains(reply.Results[2].Detail, "XBPS") {
		t.Fatalf("unexpected Void result: %+v", reply)
	}
	write(image, []byte("damaged"))
	if state, _ := checkMedia(ctx, env, noStep, nil); state != verifyFailed {
		t.Fatalf("accepted damaged Void image: %s", state)
	}
	write(key, []byte("wrong key"))
	if state, _ := checkKeyring(ctx, env, noStep, nil); state != verifyFailed {
		t.Fatalf("accepted wrong Void key: %s", state)
	}
}

func TestVerifySignature(t *testing.T) {
	needGPG(t)
	key := repoReleaseKey(t)
	data, sum := fixtureData()
	dir := bootFixture(t, data, sum)

	if state, _ := checkSignature(context.Background(), verifyEnv{bootDir: dir, keyFile: key}, noStep, nil); state != verifySkipped {
		t.Fatalf("state %q, want skipped for an image without a signature", state)
	}

	// a valid signature by a key that is not the Ryoku release key must fail
	home, cleanup, err := gpgHome()
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	gpg := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("gpg", append([]string{"--homedir", home, "--batch", "--passphrase", "", "--pinentry-mode", "loopback"}, args...)...).CombinedOutput(); err != nil {
			t.Skipf("gpg %v: %v: %s", args, err, out)
		}
	}
	gpg("--quick-gen-key", "Stranger <stranger@example.invalid>", "ed25519", "sign", "never")
	gpg("--detach-sign", "--output", filepath.Join(dir, "airootfs.sfs.sig"), filepath.Join(dir, "airootfs.sfs"))
	state, detail := checkSignature(context.Background(), verifyEnv{bootDir: dir, keyFile: key}, noStep, nil)
	if state != verifyFailed {
		t.Fatalf("state %q detail %q, want failed for a signature by another key", state, detail)
	}
}

func TestValidSigner(t *testing.T) {
	status := "[GNUPG:] NEWSIG\n[GNUPG:] VALIDSIG 1111111111111111111111111111111111111111 2026-01-01 1767225600 0 4 0 22 10 00 " + ryokuReleaseFingerprint + "\n"
	if got := validSigner(status); got != ryokuReleaseFingerprint {
		t.Errorf("validSigner = %q, want the primary key fingerprint", got)
	}
	if got := validSigner("[GNUPG:] ERRSIG 847B274F025DD6E3 22 10 00 1767225600 9 -\n[GNUPG:] NO_PUBKEY 847B274F025DD6E3\n"); got != "" {
		t.Errorf("validSigner on a failed verify = %q, want empty", got)
	}
}

func TestVerifyRelease(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, ".payload"), []byte("commit=0123456789abcdef0123\ndate=2026-12-01T10:00:00Z\nversion=2.0.0\nname=Hyperion\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "variant"), []byte("cachyos\n"), 0o644)
	var rel verifyRelease
	state, detail := checkRelease(context.Background(), verifyEnv{payloadDir: dir}, noStep, &rel)
	want := verifyRelease{Version: "2.0.0", Codename: "Hyperion", Variant: "cachyos", Commit: "0123456789abcdef0123", Date: "2026-12-01T10:00:00Z"}
	if state != verifyOK || rel != want || !strings.Contains(detail, "0123456789ab") {
		t.Fatalf("state %q detail %q release %+v, want ok %+v", state, detail, rel, want)
	}
	if state, _ := checkRelease(context.Background(), verifyEnv{payloadDir: t.TempDir()}, noStep, &rel); state != verifySkipped {
		t.Fatalf("state %q, want skipped without a stamp", state)
	}
}

func TestVerifyCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var events []bridgeVerifyEvent
	reply := runVerify(ctx, verifyEnv{}, func(v any) { events = append(events, v.(bridgeVerifyEvent)) })
	if !reply.Cancelled || reply.OK {
		t.Fatalf("reply ok=%v cancelled=%v, want not ok and cancelled", reply.OK, reply.Cancelled)
	}
	for _, r := range reply.Results {
		if r.State != verifySkipped {
			t.Errorf("%s state %q after cancel, want skipped", r.ID, r.State)
		}
	}
	if len(reply.Results) != 4 || len(events) != 4 {
		t.Errorf("%d results, %d events, want one of each per check", len(reply.Results), len(events))
	}
}

// TestBridgeVerifyStream drives the op end to end: events per check, then one
// reply carrying the summary the Check chapter renders.
func TestBridgeVerifyStream(t *testing.T) {
	data, sum := fixtureData()
	oldBoot, oldPayload, oldList, oldTrusted := verifyBootDir, verifyPayloadDir, verifyListKeys, verifyArchTrusted
	defer func() {
		verifyBootDir, verifyPayloadDir, verifyListKeys, verifyArchTrusted = oldBoot, oldPayload, oldList, oldTrusted
	}()
	verifyBootDir = bootFixture(t, data, sum)
	verifyPayloadDir = t.TempDir()
	verifyArchTrusted = filepath.Join(t.TempDir(), "missing")
	verifyListKeys = func(context.Context) ([]byte, error) { return nil, errors.New("not initialised") }

	var out bytes.Buffer
	b := newBridge(strings.NewReader(""), &out)
	b.dry = false
	b.handle(bridgeRequest{ID: json.RawMessage(`7`), Op: "verify"})
	b.installs.Wait()

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	var reply struct {
		ID     int         `json:"id"`
		OK     bool        `json:"ok"`
		Result verifyReply `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &reply); err != nil || reply.ID != 7 || !reply.OK {
		t.Fatalf("last line %q is not the verify reply (%v)", lines[len(lines)-1], err)
	}
	states := map[string]string{}
	for _, r := range reply.Result.Results {
		states[r.ID] = r.State
	}
	want := map[string]string{"media": verifyOK, "signature": verifySkipped, "keyring": verifyFailed, "release": verifySkipped}
	for id, s := range want {
		if states[id] != s {
			t.Errorf("%s = %q, want %q", id, states[id], s)
		}
	}
	if reply.Result.OK || reply.Result.Fingerprint != "EB6D 3C0F 55A7 B3CA BA6B 2838 847B 274F 025D D6E3" || reply.Result.VerifyURL == "" {
		t.Errorf("summary %+v, want not ok (keyring failed) with the grouped fingerprint and a URL", reply.Result)
	}
	var running int
	for _, l := range lines[:len(lines)-1] {
		var ev bridgeVerifyEvent
		if err := json.Unmarshal([]byte(l), &ev); err != nil || ev.Event != "verify" {
			t.Fatalf("line %q is not a verify event", l)
		}
		if ev.State == verifyRunning {
			running++
		}
	}
	if running < 4 {
		t.Errorf("%d running events, want at least one per check", running)
	}
}
