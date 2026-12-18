package securitykey

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadAuthFileMergesUserEntries(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("USER", "nero")
	path := authFilePath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	raw := "# keep\nnero:cred-a\nother:else\nnero:cred-b:cred-a\n"
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	a, err := loadAuthFile()
	if err != nil {
		t.Fatal(err)
	}
	if len(a.creds) != 2 || a.creds[0] != "cred-a" || a.creds[1] != "cred-b" {
		t.Fatalf("unexpected creds: %#v", a.creds)
	}
	if err := writeAuthFile(a); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if !strings.Contains(text, "nero:cred-a:cred-b\n") {
		t.Fatalf("rewritten authfile missing merged user line: %q", text)
	}
	if !strings.Contains(text, "other:else\n") {
		t.Fatalf("rewritten authfile dropped other user: %q", text)
	}
	if strings.Count(text, "nero:") != 1 {
		t.Fatalf("rewritten authfile must keep one user line: %q", text)
	}
}

func TestRemoveCredentialByID(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("USER", "nero")
	if err := writeAuthFile(authFile{creds: []string{"cred-a", "cred-b", "cred-c"}}); err != nil {
		t.Fatal(err)
	}
	left, err := removeCredential("2")
	if err != nil {
		t.Fatal(err)
	}
	if left != 2 {
		t.Fatalf("remaining creds = %d, want 2", left)
	}
	a, err := loadAuthFile()
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(a.creds, ",")
	if got != "cred-a,cred-c" {
		t.Fatalf("creds after remove = %q", got)
	}
}

func TestParseProbeOutputIgnoresHeaderAndNoDevice(t *testing.T) {
	if name, _, ok := parseProbeOutput("PATH         MANUFACTURER PRODUCT               COMPATIBLE RK CLIENTPIN UP UV ALWAYSUV\nNo FIDO2 devices found.\n"); ok || name != "" {
		t.Fatalf("header-only probe must report no device, got ok=%v name=%q", ok, name)
	}
	name, caps, ok := parseProbeOutput("PATH         MANUFACTURER PRODUCT               COMPATIBLE RK CLIENTPIN UP UV ALWAYSUV\n/dev/hidraw0 Yubico       YubiKey 5 NFC         ✓          ✓  ✓         ✓  ✗  ✓\n")
	if !ok || name == "" {
		t.Fatalf("device row must be detected, got ok=%v name=%q", ok, name)
	}
	if !caps.Compatible || !caps.ResidentKey || !caps.ClientPIN || !caps.UserPresence || caps.UserVerification || !caps.AlwaysUV {
		t.Fatalf("unexpected parsed capabilities: %#v", caps)
	}
}

func TestEnrollmentArgsUsePINForAlwaysUVKeys(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	args := strings.Join(enrollmentArgs("pam://ryoku", Capabilities{ClientPIN: true, AlwaysUV: true}), " ")
	if !strings.Contains(args, "-N") {
		t.Fatalf("AlwaysUV/CLIENTPIN enrollment must request PIN verification: %q", args)
	}
	if strings.Contains(args, "-V") {
		t.Fatalf("built-in UV must only be requested when the policy asks for it: %q", args)
	}
}

func TestFakeFIDOStatusAndEnroll(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("USER", "nero")
	t.Setenv("RYOKU_FAKE_FIDO", "1")
	st := gatherStatus()
	if !st.Supported || !st.DevicePresent || st.DeviceName == "" {
		t.Fatalf("fake FIDO status missing device: %#v", st)
	}
	if err := runEnroll(nil); err != nil {
		t.Fatalf("fake enroll: %v", err)
	}
	st = gatherStatus()
	if !st.Enrolled || st.Credentials != 1 {
		t.Fatalf("fake enroll did not persist credential: %#v", st)
	}
}

func TestPolicyPathUsesCallingUserUnderSudo(t *testing.T) {
	rootHome := t.TempDir()
	userCfg := filepath.Join(t.TempDir(), ".config")
	t.Setenv("HOME", rootHome)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("SUDO_UID", "1234")
	prev := lookupUserConfigHome
	lookupUserConfigHome = func(uid string) (string, bool) {
		if uid == "1234" {
			return userCfg, true
		}
		return "", false
	}
	defer func() { lookupUserConfigHome = prev }()
	if got := actorConfigHome(); got != userCfg {
		t.Fatalf("actorConfigHome = %q, want %q", got, userCfg)
	}
}

func TestPolicyDrivesPamLine(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	if err := writePolicy(policy{Mode: ModeMFA, TouchRequired: true, PinVerification: true, UserVerification: true}); err != nil {
		t.Fatal(err)
	}
	line := pamLine()
	if !strings.Contains(line, "auth required pam_u2f.so") {
		t.Fatalf("pam line must switch to required for MFA: %q", line)
	}
	if strings.Contains(line, "authfile=%h/.config/Yubico/u2f_keys") {
		t.Fatalf("pam line must not use %%h authfile expansion: %q", line)
	}
	if !strings.Contains(line, "userpresence=1") {
		t.Fatalf("pam line missing userpresence: %q", line)
	}
	if !strings.Contains(line, "pinverification=1") {
		t.Fatalf("pam line missing pinverification: %q", line)
	}
	if !strings.Contains(line, "userverification=1") {
		t.Fatalf("pam line missing userverification: %q", line)
	}
}

func TestStatusJSONReflectsPamAndCredentials(t *testing.T) {
	cfg := t.TempDir()
	pamRoot := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("USER", "nero")
	t.Setenv("RYOKU_SECURITY_KEY_PAM_ROOT", pamRoot)
	for _, name := range []string{"sudo", "polkit-1", "sddm"} {
		if err := os.WriteFile(filepath.Join(pamRoot, name), []byte("auth include system-auth\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeAuthFile(authFile{creds: []string{"cred-a", "cred-b"}}); err != nil {
		t.Fatal(err)
	}
	if err := applyPAMFile(filepath.Join(pamRoot, "sudo"), true); err != nil {
		t.Fatal(err)
	}
	if err := applyPAMFile(filepath.Join(pamRoot, "polkit-1"), true); err != nil {
		t.Fatal(err)
	}
	if err := writePolicy(policy{Mode: ModeMFA, TouchRequired: true, PinVerification: true, UserVerification: false}); err != nil {
		t.Fatal(err)
	}
	st := gatherStatus()
	if !st.Enrolled || st.Credentials != 2 || !st.Sudo || !st.Polkit || st.Login {
		t.Fatalf("unexpected status: %#v", st)
	}
	if st.LockSupported || st.Lock {
		t.Fatalf("lockscreen must be unavailable in first version: %#v", st)
	}
	if st.AuthMode != ModeMFA || !st.TouchRequired || !st.PinVerification || st.UserVerification {
		t.Fatalf("unexpected policy in status: %#v", st)
	}
	if len(st.CredentialIDs) != 2 || st.CredentialIDs[0].ID != "1" {
		t.Fatalf("unexpected credential ids: %#v", st.CredentialIDs)
	}
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "\"credentials\":2") {
		t.Fatalf("json missing credential count: %s", raw)
	}
}

func TestSetPolicyRewritesEnabledTargets(t *testing.T) {
	cfg := t.TempDir()
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("RYOKU_SECURITY_KEY_PAM_ROOT", root)
	t.Setenv("USER", "nero")
	if err := writeAuthFile(authFile{creds: []string{"cred-a"}}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"sudo", "polkit-1", "sddm"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("auth include system-auth\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := applyPAMFile(filepath.Join(root, "sudo"), true); err != nil {
		t.Fatal(err)
	}
	if err := runSet([]string{"mode", "mfa"}); err != nil {
		t.Fatalf("set mode: %v", err)
	}
	if err := runSet([]string{"touch-required", "on"}); err != nil {
		t.Fatalf("set touch-required: %v", err)
	}
	if err := runSet([]string{"pin-verification", "on"}); err != nil {
		t.Fatalf("set pin-verification: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "sudo"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, "auth required pam_u2f.so") || !strings.Contains(text, "userpresence=1") || !strings.Contains(text, "pinverification=1") || !strings.Contains(text, "userverification=0") {
		t.Fatalf("enabled PAM target not rewritten with policy: %q", text)
	}
}

func TestRunApplyPAMUsesFixtureRoot(t *testing.T) {
	root := t.TempDir()
	t.Setenv("RYOKU_SECURITY_KEY_PAM_ROOT", root)
	path := filepath.Join(root, "sudo")
	if err := os.WriteFile(path, []byte("auth include system-auth\naccount include system-auth\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runApplyPAM([]string{"sudo", "on"}); err != nil {
		t.Fatalf("apply-pam on: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "pam_u2f.so") {
		t.Fatalf("pam file missing pam_u2f line: %q", string(raw))
	}
	if err := runApplyPAM([]string{"sudo", "off"}); err != nil {
		t.Fatalf("apply-pam off: %v", err)
	}
	raw, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "pam_u2f.so") {
		t.Fatalf("pam file still has pam_u2f line: %q", string(raw))
	}
}

// Safety: in the default policy the key is only ever a "sufficient" factor, so a
// missing or failed key falls through to the password and never locks anyone
// out; disabling strips the line and restores the file byte-for-byte.
func TestDefaultModeKeepsPasswordFallback(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if p := readPolicy(); p.Mode != ModeEither {
		t.Fatalf("default mode must be %q, got %q", ModeEither, p.Mode)
	}
	line := pamLine()
	if !strings.Contains(line, "auth sufficient pam_u2f.so") {
		t.Fatalf("default pam line must be sufficient (password fallback): %q", line)
	}
	if strings.Contains(line, "required") {
		t.Fatalf("default pam line must not be required: %q", line)
	}

	orig := "#%PAM-1.0\nauth       include   system-auth\naccount    include   system-auth\n"
	on := applyPAMText(orig, true)
	if !strings.HasPrefix(on, "auth sufficient pam_u2f.so") {
		t.Fatalf("enabling must prepend the sufficient line: %q", on)
	}
	if !strings.Contains(on, "auth       include   system-auth") {
		t.Fatalf("enabling must keep the original password stack: %q", on)
	}
	if off := applyPAMText(on, false); off != orig {
		t.Fatalf("disabling must restore the original file:\n got %q\nwant %q", off, orig)
	}
}

// #1163: a YubiKey 5 has a PIN but no built-in verifier; pamu2fcfg -V fails on it.
func TestEnrollmentUsesPINWhenKeyLacksBuiltInUV(t *testing.T) {
	cfg, pamd := t.TempDir(), t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("RYOKU_SECURITY_KEY_PAM_ROOT", pamd)
	p := defaultPolicy()
	p.UserVerification = true
	if err := writePolicy(p); err != nil {
		t.Fatal(err)
	}
	sudo := filepath.Join(pamd, "sudo")
	if err := os.WriteFile(sudo, []byte(pamLine()+"\nauth include system-auth\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	yubikey := Capabilities{Compatible: true, ResidentKey: true, ClientPIN: true, UserPresence: true}
	args := strings.Join(enrollmentArgs("pam://ryoku", yubikey), " ")
	if strings.Contains(args, "-V") || !strings.Contains(args, "-N") {
		t.Fatalf("a key without built-in UV must enroll with its PIN, got %q", args)
	}
	adoptPolicyFor(yubikey)
	if got := readPolicy(); got.UserVerification || !got.PinVerification {
		t.Fatalf("policy must switch to PIN verification, got %#v", got)
	}
	if line := pamLine(); !strings.Contains(line, "userverification=0") || !strings.Contains(line, "pinverification=1") {
		t.Fatalf("PAM line must stop asking for built-in UV: %q", line)
	}
	if raw, _ := os.ReadFile(sudo); !strings.Contains(string(raw), "userverification=0") {
		t.Fatalf("enabled PAM targets must be rewritten: %q", raw)
	}
	bio := Capabilities{Compatible: true, ClientPIN: true, UserPresence: true, UserVerification: true}
	p.UserVerification = true
	if err := writePolicy(p); err != nil {
		t.Fatal(err)
	}
	if args := strings.Join(enrollmentArgs("pam://ryoku", bio), " "); !strings.Contains(args, "-V") {
		t.Fatalf("a key with built-in UV keeps -V, got %q", args)
	}
}
