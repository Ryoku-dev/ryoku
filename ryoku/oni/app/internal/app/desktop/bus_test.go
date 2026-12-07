package desktop

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/godbus/dbus/v5"
)

// a session bus that knows no service files: asking it for the portal can
// never start the real one, which would open a chooser on the desktop the
// test runs on. It listens on an abstract socket: a socket file in the test's
// temporary directory outgrows the 108 bytes a socket path may hold once a
// long test name meets a long TMPDIR, and the daemon then refuses to start.
const quietBus = `<!DOCTYPE busconfig PUBLIC "-//freedesktop//DTD D-Bus Bus Configuration 1.0//EN"
 "http://www.freedesktop.org/standards/dbus/1.0/busconfig.dtd">
<busconfig>
  <type>session</type>
  <listen>unix:abstract=%NAME%</listen>
  <policy context="default">
    <allow send_destination="*" eavesdrop="true"/>
    <allow eavesdrop="true"/>
    <allow own="*"/>
  </policy>
</busconfig>
`

// The tests never ask the desktop they run on where its windows are.
func TestMain(m *testing.M) {
	seamCommand = "ryoku-is-not-asked-in-tests"
	os.Exit(m.Run())
}

// privateBus starts that bus and points this test at it, so the services it
// fakes are the only ones there.
func privateBus(t *testing.T) *dbus.Conn {
	t.Helper()
	daemon, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("no dbus-daemon on this machine")
	}
	directory := t.TempDir()
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(directory, "bus.conf")
	if err := os.WriteFile(config, []byte(strings.ReplaceAll(quietBus, "%NAME%", "ryoni-test-bus-"+hex.EncodeToString(raw))), 0o600); err != nil {
		t.Fatal(err)
	}
	bus := exec.Command(daemon, "--config-file="+config, "--nofork", "--print-address=1")
	var complaint bytes.Buffer
	bus.Stderr = &complaint
	out, err := bus.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := bus.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = bus.Process.Kill()
		_ = bus.Wait()
	})
	address, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		_ = bus.Wait()
		t.Fatalf("the test bus did not start: %v: %s", err, strings.TrimSpace(complaint.String()))
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", strings.TrimSpace(address))
	service, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = service.Close() })
	return service
}

func own(t *testing.T, service *dbus.Conn, name string) {
	t.Helper()
	reply, err := service.RequestName(name, dbus.NameFlagDoNotQueue)
	if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("could not own %s on the test bus: %v, %v", name, reply, err)
	}
}
