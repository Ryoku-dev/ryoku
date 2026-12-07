package keeper

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"ryoku/oni/wire"
)

func TestMainHardensFirstAndServesUntilItsChannelCloses(t *testing.T) {
	dir := t.TempDir()
	runtime, err := os.MkdirTemp("", "kr")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(runtime) })
	kuraDir := filepath.Join(dir, "data", "ryoku", "oni", "kura")
	if err := os.MkdirAll(kuraDir, 0o700); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(fixture.store)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(kuraDir, "kura.db"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	ours := fileConn(t, fds[0])
	theirs := os.NewFile(uintptr(fds[1]), "keeper channel")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	logged := &recorder{}
	cmd := exec.Command(exe)
	cmd.Env = []string{
		helperRole + "=1",
		"HOME=" + filepath.Join(dir, "home"),
		"XDG_RUNTIME_DIR=" + runtime,
		"XDG_DATA_HOME=" + filepath.Join(dir, "data"),
		"XDG_STATE_HOME=" + filepath.Join(dir, "state"),
		"XDG_CONFIG_HOME=" + filepath.Join(dir, "config"),
	}
	cmd.ExtraFiles = []*os.File{theirs}
	cmd.Stderr = logged
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	theirs.Close()
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		ours.Close()
	})

	wc := wire.NewConn(recConn{Conn: ours})
	_ = wc.SetReadDeadline(time.Now().Add(15 * time.Second))
	var st wire.KuraState
	for {
		m, err := wc.ReadMessage()
		if err != nil {
			t.Fatalf("the keeper sent no state: %v; it logged %s", err, logged)
		}
		if ev, ok := m.(*wire.Event); ok && ev.Event == wire.TopicKura {
			if err := wire.DecodeArgs(ev.Data, &st); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if !st.Exists || !st.Locked || !st.Running {
		t.Fatalf("the keeper came up as %+v", st)
	}

	if _, err := os.ReadFile(fmt.Sprintf("/proc/%d/environ", cmd.Process.Pid)); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("the keeper's environment could be read, so it is dumpable: %v", err)
	}
	for _, name := range []string{"kura-link.sock", "kura-admin.sock"} {
		info, err := os.Stat(filepath.Join(runtime, "onid", name))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Type() != fs.ModeSocket || info.Mode().Perm() != 0o600 {
			t.Fatalf("%s has mode %v", name, info.Mode())
		}
	}

	ours.Close()
	select {
	case err := <-exited:
		if err != nil {
			t.Fatalf("the keeper exited with %v; it logged %s", err, logged)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the keeper outlived its channel")
	}
	for _, name := range []string{"kura-link.sock", "kura-admin.sock"} {
		if _, err := os.Stat(filepath.Join(runtime, "onid", name)); err == nil {
			t.Errorf("%s was left behind", name)
		}
	}
	t.Logf("the keeper logged: %s", logged)
}
