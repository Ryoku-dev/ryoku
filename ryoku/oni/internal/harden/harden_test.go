package harden

import (
	"encoding/json"
	"os"
	"os/exec"
	"testing"

	"golang.org/x/sys/unix"
)

const helperEnv = "ONI_HARDEN_TEST_CHILD"

type observed struct {
	Report   Report
	Dumpable int
	NoNew    int
	CoreCur  uint64
	CoreMax  uint64
	Env      []string
}

// TestMain runs the hardening in a child, because it cannot be undone and
// would change the test process itself.
func TestMain(m *testing.M) {
	if os.Getenv(helperEnv) != "" {
		var o observed
		o.Report = Keeper()
		CleanEnv("ONI_KEEP_ME", "ONI_ABSENT")
		o.Dumpable, _ = unix.PrctlRetInt(unix.PR_GET_DUMPABLE, 0, 0, 0, 0)
		o.NoNew, _ = unix.PrctlRetInt(unix.PR_GET_NO_NEW_PRIVS, 0, 0, 0, 0)
		var core unix.Rlimit
		_ = unix.Getrlimit(unix.RLIMIT_CORE, &core)
		o.CoreCur, o.CoreMax = core.Cur, core.Max
		o.Env = os.Environ()
		if err := json.NewEncoder(os.Stdout).Encode(o); err != nil {
			os.Exit(2)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestKeeperHardensAndCleansTheProcess(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), helperEnv+"=1", "ONI_KEEP_ME=kept value", "ONI_DROP_ME=secret", "LD_PRELOAD=/nowhere.so")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("helper: %v", err)
	}
	var o observed
	if err := json.Unmarshal(out, &o); err != nil {
		t.Fatalf("helper output %q: %v", out, err)
	}
	if o.Dumpable != 0 || !o.Report.NotDumpable {
		t.Errorf("dumpable is %d, report %v", o.Dumpable, o.Report.NotDumpable)
	}
	if o.NoNew != 1 || !o.Report.NoNewPrivs {
		t.Errorf("no_new_privs is %d, report %v", o.NoNew, o.Report.NoNewPrivs)
	}
	if o.CoreCur != 0 || o.CoreMax != 0 || !o.Report.NoCoreDumps {
		t.Errorf("core limit %d/%d, report %v", o.CoreCur, o.CoreMax, o.Report.NoCoreDumps)
	}
	if !o.Report.MemoryLocked && len(o.Report.Notes) == 0 {
		t.Error("memory is not locked and the report gives no reason")
	}
	if len(o.Env) != 1 || o.Env[0] != "ONI_KEEP_ME=kept value" {
		t.Errorf("environment after CleanEnv: %q", o.Env)
	}
}

func TestZeroClearsEveryByte(t *testing.T) {
	b := []byte("passphrase")
	Zero(b[:4])
	if string(b) != "\x00\x00\x00\x00phrase" {
		t.Fatalf("Zero left %q", b)
	}
}
