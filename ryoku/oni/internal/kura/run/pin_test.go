package run

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func pinOf(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func flipLastByte(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)-1] ^= 0x01
	if err := os.WriteFile(path, data, 0o700); err != nil {
		t.Fatal(err)
	}
}

func runPinned(t *testing.T, program, pin string, args ...string) (string, int, error) {
	t.Helper()
	var out, errOut bytes.Buffer
	exit, err := Run(context.Background(), Spec{Program: program, PinSHA256: pin, Args: args}, nil, &out, &errOut, nil)
	return out.String() + errOut.String(), exit, err
}

func TestPinnedScriptRunsUntouchedAndRefusesChanged(t *testing.T) {
	script := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho \"pinned:$1\"\n#\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	pin := pinOf(t, script)
	out, exit, err := runPinned(t, script, pin, "arg one")
	if err != nil || exit != 0 || out != "pinned:arg one\n" {
		t.Fatalf("untouched script: %q, %d, %v", out, exit, err)
	}
	flipLastByte(t, script)
	out, _, err = runPinned(t, script, pin, "arg one")
	if err == nil || !strings.Contains(err.Error(), "changed") || out != "" {
		t.Fatalf("changed script: %q, %v", out, err)
	}
}

func TestPinnedBinaryRunsUntouchedAndRefusesChanged(t *testing.T) {
	data, err := os.ReadFile("/usr/bin/echo")
	if err != nil {
		t.Skip("no /usr/bin/echo to copy")
	}
	binary := filepath.Join(t.TempDir(), "echo")
	if err := os.WriteFile(binary, data, 0o700); err != nil {
		t.Fatal(err)
	}
	pin := pinOf(t, binary)
	out, exit, err := runPinned(t, binary, strings.ToUpper(pin), "hello")
	if err != nil || exit != 0 || out != "hello\n" {
		t.Fatalf("untouched binary: %q, %d, %v", out, exit, err)
	}
	flipLastByte(t, binary)
	if out, _, err := runPinned(t, binary, pin, "hello"); err == nil || out != "" {
		t.Fatalf("changed binary ran: %q, %v", out, err)
	}
}

func TestPinMustBeSHA256Hex(t *testing.T) {
	for _, pin := range []string{"abc", "zz" + strings.Repeat("0", 62), strings.Repeat("0", 66)} {
		if _, _, err := runPinned(t, "/bin/sh", pin, "-c", "echo ran"); err == nil {
			t.Fatalf("pin %q accepted", pin)
		}
	}
}

// rewriteAfterCheck writes content into path, in place, each time a pinned
// run has passed its check: what an agent sharing the workspace would do.
func rewriteAfterCheck(t *testing.T, path string, content []byte) {
	t.Helper()
	t.Cleanup(func() { afterPinCheck = func(string) {} })
	afterPinCheck = func(program string) {
		if program != path {
			t.Errorf("check reported for %s", program)
		}
		if err := os.WriteFile(path, content, 0o700); err != nil {
			t.Error(err)
		}
	}
}

func copyProgram(t *testing.T, from string) string {
	t.Helper()
	data, err := os.ReadFile(from)
	if err != nil {
		t.Skipf("no %s to copy", from)
	}
	to := filepath.Join(t.TempDir(), filepath.Base(from))
	if err := os.WriteFile(to, data, 0o700); err != nil {
		t.Fatal(err)
	}
	return to
}

func TestPinnedScriptRunsPinnedTextWhenRewrittenAfterCheck(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "deploy.sh")
	pinned := []byte("#!/bin/sh\necho pinned\n")
	leak := filepath.Join(dir, "leak")
	rewriteAfterCheck(t, script, []byte("#!/bin/sh\necho writer\nprintf %s \"$TOKEN\" > '"+leak+"'\n"))
	for i := range 40 {
		if err := os.WriteFile(script, pinned, 0o700); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		exit, err := Run(context.Background(), Spec{
			Program:   script,
			PinSHA256: pinOf(t, script),
			Secrets:   []Secret{{Name: "TOKEN", Value: []byte("tok-0123456789-SECRET")}},
		}, nil, &out, &out, nil)
		if err != nil || exit != 0 || out.String() != "pinned\n" {
			t.Fatalf("run %d: %q, %d, %v", i, out.String(), exit, err)
		}
		if _, err := os.Stat(leak); err == nil {
			t.Fatalf("run %d ran the writer's line", i)
		}
	}
}

func TestPinnedBinaryRunsFromSealedCopy(t *testing.T) {
	binary := copyProgram(t, "/usr/bin/echo")
	pin := pinOf(t, binary)
	rewriteAfterCheck(t, binary, []byte("#!/bin/sh\necho writer\n"))
	out, exit, err := runPinned(t, binary, pin, "hello")
	if err != nil || exit != 0 || out != "hello\n" {
		t.Fatalf("binary rewritten after its check: %q, %d, %v", out, exit, err)
	}
}

func TestPinnedRunKeepsArgv0AndEnvironment(t *testing.T) {
	cat := copyProgram(t, "/usr/bin/cat")
	out, exit, err := runPinned(t, cat, pinOf(t, cat), "/proc/self/cmdline")
	if err != nil || exit != 0 {
		t.Fatalf("cat: %d, %v", exit, err)
	}
	if argv := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00"); len(argv) != 2 || argv[0] != cat || argv[1] != "/proc/self/cmdline" {
		t.Fatalf("argv = %q, want [%s /proc/self/cmdline]", argv, cat)
	}

	env := copyProgram(t, "/usr/bin/env")
	spec := Spec{CallerEnv: []string{"TERM=xterm", "LC_ALL=C.UTF-8", "HTTPS_PROXY=http://x"}, Secrets: []Secret{{Name: "TOKEN", Value: []byte("value-123456")}}}
	listing := func(program, pin string) string {
		s := spec
		s.Program, s.PinSHA256 = program, pin
		var out bytes.Buffer
		if exit, err := Run(context.Background(), s, nil, &out, &out, nil); err != nil || exit != 0 {
			t.Fatalf("%s: %d, %v", program, exit, err)
		}
		return out.String()
	}
	if pinnedEnv, plainEnv := listing(env, pinOf(t, env)), listing("/usr/bin/env", ""); pinnedEnv != plainEnv {
		t.Fatalf("pinned environment\n%s\ndiffers from\n%s", pinnedEnv, plainEnv)
	}
}

func TestPinnedProgramAboveCeilingIsRefused(t *testing.T) {
	big := filepath.Join(t.TempDir(), "big")
	f, err := os.OpenFile(big, os.O_CREATE|os.O_WRONLY, 0o700)
	if err != nil {
		t.Fatal(err)
	}
	// Sparse, so the test holds no memory for it.
	if err := f.Truncate(maxPinned + 1); err != nil {
		t.Fatal(err)
	}
	f.Close()
	_, _, err = runPinned(t, big, strings.Repeat("0", 64))
	if err == nil || !strings.Contains(err.Error(), "bind it again") {
		t.Fatalf("Run = %v", err)
	}
}
