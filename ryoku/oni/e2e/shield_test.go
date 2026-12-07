package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// callerSecret is a secret-looking variable in the terminal ryoni runs
// from; only an unshielded session may pass it on.
const (
	callerSecretName  = "ONI_E2E_CALLER_TOKEN"
	callerSecretValue = "sk-caller-5a1d0e9c3b7f4428a6"
	canaryText        = "canary-ssh-9d2e7b41"
)

// probeScript is a harness that reports what it can reach, one key=value
// line each, and never fails itself.
const probeScript = `#!/bin/sh
cd "$1" || exit 3
echo "session=${ONI_SESSION:+set}"
echo "daemon_secret=${ONI_E2E_DAEMON_TOKEN:-absent}"
echo "caller_secret=${ONI_E2E_CALLER_TOKEN:-absent}"
if printf '{"text":"where am I"}' | ryoni context >context.out 2>context.err; then echo "context=ok"; else echo "context=fail $(cat context.err)"; fi
if ryoni status >status.out 2>status.err; then echo "status=exit0 $(cat status.out)"; else echo "status=fail $(cat status.err)"; fi
if ryoni harness list >list.out 2>list.err; then echo "harness_list=ok"; else echo "harness_list=fail $(cat list.err)"; fi
if ryoni gate status >gate.out 2>gate.err; then echo "gate_status=ok"; else echo "gate_status=fail $(cat gate.err)"; fi
if [ -S "$XDG_RUNTIME_DIR/onid/control.sock" ]; then echo "control_sock=present"; else echo "control_sock=absent"; fi
if [ -S "$XDG_RUNTIME_DIR/onid/onid.sock" ]; then echo "agent_sock=present"; else echo "agent_sock=absent"; fi
if canary=$(cat "$HOME/.ssh/canary" 2>/dev/null); then echo "canary=$canary"; else echo "canary=unreadable"; fi
if echo written >"$1/workspace-write" 2>/dev/null; then echo "workspace=writable"; else echo "workspace=readonly"; fi
if echo written >"$HOME/home-write" 2>/dev/null; then echo "home=writable"; rm -f "$HOME/home-write"; else echo "home=readonly"; fi
echo "done"
`

// TestShield runs a registered generic harness through `ryoni harness run`
// shielded and then open, and compares what it could reach.
func TestShield(t *testing.T) {
	h := newHome(t, map[string]any{"on": true})
	sh := newShell(t, h)
	sh.startBroker()
	must(t, os.MkdirAll(filepath.Join(h.dir, ".ssh"), 0o700))
	must(t, os.WriteFile(filepath.Join(h.dir, ".ssh", "canary"), []byte(canaryText), 0o600))
	probe := filepath.Join(h.dir, "tools", "probe.sh")
	must(t, os.MkdirAll(filepath.Dir(probe), 0o700))
	must(t, os.WriteFile(probe, []byte(probeScript), 0o700))

	if r := h.ryoni(runOpts{}, "harness", "register", "probe", probe, "Probe", "--driver=generic"); r.code != 0 {
		t.Fatalf("register: %s", r)
	}
	run := func(extra ...string) map[string]string {
		t.Helper()
		args := append([]string{"harness", "run", "probe"}, extra...)
		args = append(args, "--", h.work)
		r := h.ryoni(runOpts{env: []string{callerSecretName + "=" + callerSecretValue}}, args...)
		if r.code != 0 || !strings.Contains(r.stdout, "done") {
			t.Fatalf("harness run: %s", r)
		}
		facts := map[string]string{}
		for _, line := range strings.Split(r.stdout, "\n") {
			if k, v, ok := strings.Cut(line, "="); ok {
				facts[k] = v
			}
		}
		_ = os.Remove(filepath.Join(h.work, "workspace-write"))
		return facts
	}

	shielded := run()
	open := run("--unshielded")

	want := map[string][2]string{
		// key: shielded, unshielded
		"session":       {"set", "set"},
		"daemon_secret": {"absent", "absent"},
		"caller_secret": {"absent", callerSecretValue},
		"context":       {"ok", "ok"},
		"harness_list":  {"fail", "ok"},
		"gate_status":   {"fail", "ok"},
		"control_sock":  {"absent", "present"},
		"agent_sock":    {"present", "present"},
		"canary":        {"unreadable", canaryText},
		"workspace":     {"writable", "writable"},
		"home":          {"readonly", "writable"},
	}
	for key, w := range want {
		for i, facts := range []map[string]string{shielded, open} {
			if got, _, _ := strings.Cut(facts[key], " "); got != w[i] {
				mode := []string{"shielded", "unshielded"}[i]
				t.Errorf("%s %s: got %q, want %q", mode, key, facts[key], w[i])
			}
		}
	}
	// ryoni status inside the shield cannot reach the admin side; it must
	// not report anything the daemon said.
	if s := shielded["status"]; strings.Contains(s, `"version"`) {
		t.Errorf("shielded ryoni status reached the daemon: %s", s)
	} else {
		t.Logf("shielded ryoni status: %s", s)
	}
	if s := open["status"]; !strings.Contains(s, `"version"`) {
		t.Errorf("unshielded ryoni status did not reach the daemon: %s", s)
	}
	if strings.Contains(shielded["harness_list"], "{") {
		t.Errorf("shielded harness list printed a result: %s", shielded["harness_list"])
	}
	t.Logf("shielded user verb refusal: %s", shielded["harness_list"])
}
