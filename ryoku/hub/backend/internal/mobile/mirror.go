package mobile

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

type mirrorDevice struct {
	Serial string `json:"serial"`
	Model  string `json:"model"`
	State  string `json:"state"`
}

func mirrorTools() (string, string) {
	home, _ := os.UserHomeDir()
	find := func(name string, choices ...string) string {
		for _, candidate := range append([]string{name}, choices...) {
			path, err := exec.LookPath(candidate)
			if err == nil && filepath.IsAbs(path) {
				return path
			}
		}
		return ""
	}
	bundle := filepath.Join(home, ".local", "opt", "scrcpy")
	return find("adb", filepath.Join(home, "Android", "Sdk", "platform-tools", "adb"), filepath.Join(bundle, "adb")),
		find("scrcpy", filepath.Join(bundle, "scrcpy"))
}

func adbList(data string) []mirrorDevice {
	devices := []mirrorDevice{}
	for _, line := range strings.Split(data, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || len(fields[0]) > 255 || strings.HasPrefix(fields[0], "-") {
			continue
		}
		serial, props := fields[0], fields[1:]
		state := props[0]
		if state != "device" && state != "offline" && state != "unauthorized" && state != "no" {
			continue
		}
		device := mirrorDevice{Serial: serial, State: state}
		for _, field := range props[1:] {
			if name, ok := strings.CutPrefix(field, "model:"); ok {
				device.Model = strings.ReplaceAll(name, "_", " ")
			}
		}
		devices = append(devices, device)
	}
	return devices
}

func adbRun(ctx context.Context, adb string, input string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, adb, args...)
	if input != "" {
		cmd.Stdin = strings.NewReader(input + "\n")
	}
	result, err := cmd.Output()
	return strings.TrimSpace(string(result)), err
}

func adbWireless(ctx context.Context, adb, action, address string, in io.Reader) error {
	remote, err := netip.ParseAddrPort(address)
	if err != nil || !remote.Addr().Is4() || !remote.Addr().IsPrivate() || remote.Port() == 0 {
		return errors.New("enter the Wi-Fi IP address and port shown on your phone")
	}
	if action == "pair" {
		scanner := bufio.NewScanner(io.LimitReader(in, 8))
		if !scanner.Scan() || len(scanner.Text()) != 6 || strings.Trim(scanner.Text(), "0123456789") != "" {
			return errors.New("enter the six-digit pairing code from your phone")
		}
		// Android takes the temporary code on stdin. Keep it out of process listings.
		output, err := adbRun(ctx, adb, scanner.Text(), "pair", address)
		if err != nil || !strings.Contains(output, "Successfully paired") {
			return errors.New("pairing failed. Check the pairing port and try a fresh code")
		}
		return nil
	}
	output, err := adbRun(ctx, adb, "", "connect", address)
	if err != nil || !(strings.HasPrefix(output, "connected to ") || strings.HasPrefix(output, "already connected to ")) {
		return errors.New("connection failed. Use the address on the main Wireless debugging screen")
	}
	return nil
}

func startMirror(ctx context.Context, adb, scrcpy string, device mirrorDevice, finished func()) error {
	if scrcpy == "" {
		finished()
		return errors.New("install scrcpy on this computer first")
	}
	if device.Model == "" {
		device.Model = "Android"
	}
	cmd := exec.CommandContext(ctx, scrcpy, "--serial="+device.Serial, "--no-clipboard-autosync", "--window-title=Ryoku · "+device.Model)
	cmd.Env = append(os.Environ(), "ADB="+adb)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		finished()
		return errors.New("could not open scrcpy")
	}
	done := make(chan error, 1)
	go func() { defer finished(); done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			return errors.New("scrcpy could not start. Unlock the phone and check USB or wireless debugging")
		}
	case <-time.After(time.Second):
	}
	return nil
}

// Only local Kit can supply an address, serial number or pairing code.
func (s Service) mirrorCommand(args []string, out io.Writer) error {
	adb, scrcpy := mirrorTools()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	status := struct {
		ADB     bool           `json:"adb"`
		Scrcpy  bool           `json:"scrcpy"`
		Devices []mirrorDevice `json:"devices"`
		Peer    mirrorPeer     `json:"peer"`
	}{ADB: adb != "", Scrcpy: scrcpy != "", Devices: []mirrorDevice{}}
	devices := (len(args) == 1 || len(args) == 2) && args[0] == "devices"
	switch {
	case slices.Equal(args, []string{"status"}) || adb == "" && devices:
	case adb == "":
		return errors.New("install Android platform tools on this computer first")
	case len(args) == 2 && (args[0] == "pair" || args[0] == "connect"):
		if err := adbWireless(ctx, adb, args[0], args[1], os.Stdin); err != nil {
			return err
		}
	case len(args) == 2 && args[0] == "open":
		device, err := connectPhone(ctx, adb, s.mirrorHost(args[1]))
		if err != nil {
			return err
		}
		if err := startMirror(context.Background(), adb, scrcpy, device, func() {}); err != nil {
			return err
		}
	case devices || len(args) == 2 && args[0] == "start":
		var host string
		if args[0] == "devices" && len(args) == 2 {
			host = s.mirrorHost(args[1])
		}
		var err error
		status.Devices, status.Peer, err = discoverAndroid(ctx, adb, host)
		if err != nil {
			return err
		}
		if args[0] == "start" {
			i := slices.IndexFunc(status.Devices, func(d mirrorDevice) bool { return d.Serial == args[1] && d.State == "device" })
			if i < 0 {
				return errors.New("select an authorized Android device first")
			}
			if err := startMirror(context.Background(), adb, scrcpy, status.Devices[i], func() {}); err != nil {
				return err
			}
		}
	default:
		return errors.New("mirror status | devices [ID] | open ID | pair HOST:PORT | connect HOST:PORT | start SERIAL")
	}
	return json.NewEncoder(out).Encode(status)
}
