package main

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"ryoku/oni/app/internal/oni/prompt"
)

// TestMain runs the command itself when the test binary is started as the
// program, with arguments a test run never passes; go test's own all begin
// with -test.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-test.") {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// keeperEnv is the environment Kura's keeper hands the passphrase window
// and nothing more (ryoku/oni/internal/kura/keeper, promptEnv): the window
// must work with exactly this.
func keeperEnv(runtime, home string) []string {
	return []string{"PATH=/usr/bin:/bin", "ONI_PROMPT_FD=3", "XDG_RUNTIME_DIR=" + runtime, "HOME=" + home, "LANG=C.UTF-8"}
}

// TestThePassphraseWindowRunsOnTheKeepersChannelAlone starts the app as the
// keeper does, a cleared environment and the channel as fd 3, and has it
// draw the question it was sent. The window never touches what the main
// window would: no instance lock, no demo, no daemon, no state written.
func TestThePassphraseWindowRunsOnTheKeepersChannelAlone(t *testing.T) {
	root := t.TempDir()
	runtime, home := filepath.Join(root, "run"), filepath.Join(root, "home")
	for _, dir := range []string{runtime, home} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	mine, theirs := os.NewFile(uintptr(fds[0]), "keeper"), os.NewFile(uintptr(fds[1]), "window")
	keeper, err := net.FileConn(mine)
	mine.Close()
	if err != nil {
		t.Fatal(err)
	}
	defer keeper.Close()

	picture := filepath.Join(root, "prompt.png")
	cmd := exec.Command(os.Args[0], "--prompt", "--png", picture)
	cmd.Env = keeperEnv(runtime, home)
	cmd.ExtraFiles = []*os.File{theirs}
	var output strings.Builder
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	theirs.Close()
	request := prompt.Request{
		Kind: prompt.KindUnlock, Title: "Unlock Kura", Requester: "omp", Item: "GITHUB_TOKEN", Attempt: 1,
	}
	_ = keeper.SetDeadline(time.Now().Add(20 * time.Second))
	if err := prompt.NewLink(keeper).WriteRequest(request); err != nil {
		t.Fatalf("the window did not take the question: %v", err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("the passphrase window: %v\n%s", err, output.String())
	}
	if info, err := os.Stat(picture); err != nil || info.Size() == 0 {
		t.Fatalf("the window drew nothing: %v\n%s", err, output.String())
	}
	// the graphics driver may keep its shader cache under ~/.cache; nothing of the app's own is written
	entries, err := os.ReadDir(runtime)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("the passphrase window left %v in the runtime directory", entries)
	}
	for _, left := range []string{".local", ".config"} {
		if _, err := os.Stat(filepath.Join(home, left)); err == nil {
			t.Fatalf("the passphrase window wrote %s in the home", left)
		}
	}
}

// TestThePassphraseWindowRefusesToStartByHand needs the keeper's channel.
func TestThePassphraseWindowRefusesToStartByHand(t *testing.T) {
	root := t.TempDir()
	cmd := exec.Command(os.Args[0], "--prompt")
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + root, "XDG_RUNTIME_DIR=" + root}
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "started by Kura") {
		t.Fatalf("a prompt with no channel: %v\n%s", err, out)
	}
}
