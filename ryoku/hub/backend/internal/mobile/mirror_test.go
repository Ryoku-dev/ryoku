package mobile

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAndroidDeviceList(t *testing.T) {
	list := adbList("List of devices attached\nABC123    device usb:2-2 model:Pixel_7 transport_id:2\n192.168.1.8:34045\tunauthorized\nfoo._adb-tls-connect._tcp.    offline\n--bad device\n")
	if len(list) != 3 || list[0].Model != "Pixel 7" || list[1].State != "unauthorized" || list[2].Serial != "foo._adb-tls-connect._tcp." {
		t.Fatalf("devices %#v", list)
	}
}

func TestMirrorAuthorization(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("PATH", dir)
	write := func(name, script string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	adb := write("Android/Sdk/platform-tools/adb", `
case "$1" in
  devices) echo 'test-unit   device model:Lab_Phone'; echo 'other    unauthorized';;
  pair) test "$#" = 2 && read code && test "${#code}" = 6 && echo 'Successfully paired to device';;
  connect) echo 'failed to connect to device';;
esac`)
	write(".local/opt/scrcpy/scrcpy", `
test "$1" = "--serial=test-unit" && test "$2" = "--no-clipboard-autosync" && test "$ADB" = "$HOME/Android/Sdk/platform-tools/adb" && echo started > "$HOME/launched"
`)
	for _, serial := range []string{"other", "new", "-e", ""} {
		if err := mirrorCommand([]string{"start", serial}, &bytes.Buffer{}); err == nil {
			t.Fatalf("accepted %q", serial)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "launched")); !os.IsNotExist(err) {
		t.Fatal("launched without approval")
	}
	if err := mirrorCommand([]string{"start", "test-unit"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "launched")); err != nil {
		t.Fatal(err)
	}
	const address = "192.168.0.1:31337"
	if err := adbWireless(adb, "pair", address, strings.NewReader("005123\n")); err != nil {
		t.Fatal(err)
	}
	if err := adbWireless(adb, "connect", address, strings.NewReader("")); err == nil {
		t.Fatal("missed ADB failure reported with exit 0")
	}
	for _, address := range []string{"host:1234", "192.168.1.1:0", "8.8.8.8:1234", "127.0.0.1:1000"} {
		if err := adbWireless(adb, "pair", address, strings.NewReader("101010\n")); err == nil {
			t.Fatalf("accepted %q", address)
		}
	}
	if err := adbWireless(adb, "pair", address, strings.NewReader("X21230\n")); err == nil {
		t.Fatal("accepted malformed code")
	}
}
