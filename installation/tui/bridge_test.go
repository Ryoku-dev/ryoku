package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"ryoku-i18n"
	wm "ryoku-wm"
)

const bridgeTestDisk = "/dev/ryoku-test-disk"

// bridgeHarness points the bridge at a fake backend script and a fake disk, so
// the RPC loop runs end to end without touching the machine.
type bridgeHarness struct {
	base    model
	envFile string
	logDir  string
}

func newBridgeHarness(t *testing.T, backendBody string) bridgeHarness {
	t.Helper()
	dir := t.TempDir()
	backend := filepath.Join(dir, "ryoku-install")
	script := "#!/bin/sh\n[ \"$1\" = probe ] && exit 0\nenv > \"$BRIDGE_TEST_ENV\"\n" + backendBody
	if err := os.WriteFile(backend, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	h := bridgeHarness{envFile: filepath.Join(dir, "backend.env"), logDir: t.TempDir()}
	t.Setenv("RYOKU_DRYRUN", "1")
	t.Setenv("RYOKU_BACKEND", backend)
	t.Setenv("BRIDGE_TEST_ENV", h.envFile)
	t.Setenv("XDG_RUNTIME_DIR", h.logDir)
	stubGamingProbes(t, true, true)
	oldList, oldBytes, oldParts, oldRoot := bridgeListDisks, bridgeDiskBytes, bridgeLsblkJSON, bridgeIsRoot
	bridgeListDisks = func() []bridgeDisk { return []bridgeDisk{{dev: bridgeTestDisk, model: "Test SSD"}} }
	bridgeDiskBytes = func(string) int64 { return 500_000_000_000 }
	bridgeLsblkJSON = func(string) ([]byte, bool) { return nil, false }
	// Run files (install lock, heartbeat) land in the test's runtime dir, never /run.
	bridgeIsRoot = func() bool { return false }
	t.Cleanup(func() {
		bridgeListDisks, bridgeDiskBytes, bridgeLsblkJSON, bridgeIsRoot = oldList, oldBytes, oldParts, oldRoot
	})
	h.base = newModel()
	// The host's own firmware must not decide the test: these gates have their
	// own tests, and the install path is what is exercised here.
	h.base.hwBIOS, h.base.hwSecureBoot = false, false
	return h
}

// run feeds the requests to one bridge and returns every line it wrote,
// decoded. The bridge returns only after a started install has ended.
func (h bridgeHarness) run(t *testing.T, requests ...any) []map[string]any {
	t.Helper()
	var in bytes.Buffer
	for _, r := range requests {
		line, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		in.Write(append(line, '\n'))
	}
	var out bytes.Buffer
	b := newBridge(&in, &out)
	base := h.base
	b.base = &base
	if code := b.serve(); code != 0 {
		t.Fatalf("bridge exit code %d", code)
	}
	var msgs []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var msg map[string]any
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			t.Fatalf("stdout line is not JSON: %q", line)
		}
		msgs = append(msgs, msg)
	}
	return msgs
}

func (h bridgeHarness) backendEnv(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(h.envFile)
	if err != nil {
		t.Fatalf("backend never ran: %v", err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func bridgeAnswersFor(extra map[string]any) map[string]any {
	answers := map[string]any{
		"lang": "en", "keymap": "us", "locale": "en_US.UTF-8", "timezone": "UTC",
		"disk": bridgeTestDisk, "strategy": "whole", "wipeConfirmed": false,
		"username": "owner", "fullName": "Owner Name", "password": "plain secret 42",
		"hostname": "testbox",
	}
	for k, v := range extra {
		answers[k] = v
	}
	return answers
}

// eventTrail renders the install events compactly, in order, for comparison.
func eventTrail(msgs []map[string]any) []string {
	var trail []string
	for _, msg := range msgs {
		switch msg["event"] {
		case "step":
			trail = append(trail, fmt.Sprintf("step %v %v/%v", msg["id"], msg["index"], msg["count"]))
		case "log":
			trail = append(trail, "log "+msg["line"].(string))
		case "done":
			trail = append(trail, "done")
		case "failed":
			trail = append(trail, fmt.Sprintf("failed %v", msg["stage"]))
		}
	}
	return trail
}

func TestBridgeUmbrielSelection(t *testing.T) {
	h := newBridgeHarness(t, "echo '@@RYOKU_DONE'")
	replies := h.run(t, map[string]any{"id": 1, "op": "facts"})
	raw, _ := json.Marshal(replies[0]["result"])
	var facts bridgeFacts
	if err := json.Unmarshal(raw, &facts); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, option := range facts.Choices["compositor"] {
		if option.ID == wm.ProviderUmbriel {
			found = option.Label == "Umbriel" && option.Scrolling && !option.Default
		}
	}
	if !found {
		t.Fatalf("Umbriel poster missing or incorrect: %+v", facts.Choices["compositor"])
	}
	answers := bridgeAnswersFor(map[string]any{"compositor": wm.ProviderUmbriel})
	msgs := h.run(t, map[string]any{"id": 2, "op": "install", "answers": answers})
	if msgs[0]["ok"] != true {
		t.Fatalf("install reply = %v", msgs[0])
	}
	env := h.backendEnv(t)
	for key, want := range map[string]string{
		"RYOKU_COMPOSITOR":            wm.ProviderUmbriel,
		"RYOKU_COMPOSITOR_CONFIG_DIR": wm.ConfigDir(wm.ProviderUmbriel),
	} {
		if value, _ := envValue(env, key); value != want {
			t.Errorf("%s = %q, want %q", key, value, want)
		}
	}
}

func TestBridgeFactsCarryChoicesComponentsAndDisks(t *testing.T) {
	h := newBridgeHarness(t, "")
	msgs := h.run(t, map[string]any{"id": 1, "op": "facts"})
	if len(msgs) != 1 || msgs[0]["ok"] != true || msgs[0]["id"] != float64(1) {
		t.Fatalf("facts reply = %v", msgs)
	}
	raw, _ := json.Marshal(msgs[0]["result"])
	var facts bridgeFacts
	if err := json.Unmarshal(raw, &facts); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"compositor", "browser", "login-shell", "file-manager"} {
		choices := facts.Choices[kind]
		defaults := 0
		for _, c := range choices {
			if c.Default {
				defaults++
			}
		}
		if len(choices) == 0 || defaults != 1 {
			t.Errorf("%s: %d choices, %d defaults; want some and exactly one default", kind, len(choices), defaults)
		}
	}
	if len(facts.Components) == 0 {
		t.Fatal("no components")
	}
	for _, c := range facts.Components {
		if c.Locked && !c.Default {
			t.Errorf("locked component %s is not on by default", c.ID)
		}
	}
	if len(facts.Disks) != 1 {
		t.Fatalf("disks = %+v", facts.Disks)
	}
	d := facts.Disks[0]
	if d.Dev != bridgeTestDisk || d.SizeLabel != humanSize(500_000_000_000) || d.TooSmall {
		t.Errorf("disk fact = %+v", d)
	}
	if d.Alongside.Possible || d.Alongside.Reason == "" {
		t.Errorf("an empty disk offered alongside: %+v", d.Alongside)
	}
	if d.Parts == nil || len(d.Parts) != 0 {
		t.Errorf("an unreadable disk listed parts %#v, want []", d.Parts)
	}
	if len(facts.Keymaps) == 0 || len(facts.Locales) == 0 || len(facts.Timezones) == 0 || len(facts.Languages) == 0 {
		t.Errorf("empty pickers: %d keymaps, %d locales, %d time zones, %d languages",
			len(facts.Keymaps), len(facts.Locales), len(facts.Timezones), len(facts.Languages))
	}
}

// lsblkSample is `lsblk -J -b -p -o NAME,PARTLABEL,LABEL,FSTYPE,SIZE` of a
// dual-boot disk: sizes as numbers (util-linux 2.37+), one as a string
// (older lsblk), a partition with no label and a LUKS child that is not a
// partition of the disk.
const lsblkSample = `{
   "blockdevices": [
      {"name":"/dev/nvme0n1", "partlabel":null, "label":null, "fstype":null, "size":256060514304,
         "children": [
            {"name":"/dev/nvme0n1p1", "partlabel":"EFI system partition", "label":"SYSTEM", "fstype":"vfat", "size":104857600},
            {"name":"/dev/nvme0n1p2", "partlabel":"Microsoft reserved partition", "label":null, "fstype":null, "size":"16777216"},
            {"name":"/dev/nvme0n1p3", "partlabel":"Basic data partition", "label":"Windows", "fstype":"ntfs", "size":200000000000},
            {"name":"/dev/nvme0n1p4", "partlabel":null, "label":null, "fstype":"crypto_LUKS", "size":55000000000,
               "children": [{"name":"/dev/mapper/root", "partlabel":null, "label":"ryoku", "fstype":"btrfs", "size":54983000000}]}
         ]}
   ]
}`

func TestParseLsblkParts(t *testing.T) {
	got := parseLsblkParts([]byte(lsblkSample))
	want := []bridgePart{
		{"/dev/nvme0n1p1", "SYSTEM", "vfat", 104857600},
		{"/dev/nvme0n1p2", "Microsoft reserved partition", "", 16777216},
		{"/dev/nvme0n1p3", "Windows", "ntfs", 200000000000},
		{"/dev/nvme0n1p4", "", "crypto_LUKS", 55000000000},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("parts\n got %+v\nwant %+v", got, want)
	}
	for _, bad := range []string{"", "lsblk: /dev/x: not a block device", `{"blockdevices":[{"name":"/dev/sda","size":1}]}`} {
		if p := parseLsblkParts([]byte(bad)); p == nil || len(p) != 0 {
			t.Errorf("parseLsblkParts(%q) = %#v, want []", bad, p)
		}
	}
}

func TestParseISO6709(t *testing.T) {
	near := func(a, b float64) bool { return a-b < 1e-6 && b-a < 1e-6 }
	for _, c := range []struct {
		in       string
		lat, lon float64
	}{
		{"+4043-07400", 40 + 43.0/60, -74},
		{"+404251-0740023", 40 + 42.0/60 + 51.0/3600, -(74 + 23.0/3600)},
		{"-3352+15113", -(33 + 52.0/60), 151 + 13.0/60},
		{"+0000+00000", 0, 0},
	} {
		lat, lon, ok := parseISO6709(c.in)
		if !ok || !near(lat, c.lat) || !near(lon, c.lon) {
			t.Errorf("parseISO6709(%q) = %v, %v, %v; want %v, %v", c.in, lat, lon, ok, c.lat, c.lon)
		}
	}
	for _, bad := range []string{"", "+4043", "4043-07400", "+404-07400", "+4043-0740", "+40a3-07400"} {
		if _, _, ok := parseISO6709(bad); ok {
			t.Errorf("parseISO6709(%q) accepted", bad)
		}
	}
}

func TestUTCOffsetLabel(t *testing.T) {
	for secs, want := range map[int]string{
		0: "UTC+0", -5 * 3600: "UTC-5", 5*3600 + 30*60: "UTC+5:30",
		-(9*3600 + 30*60): "UTC-9:30", 5*3600 + 45*60: "UTC+5:45", 14 * 3600: "UTC+14",
	} {
		if got := utcOffsetLabel(secs); got != want {
			t.Errorf("utcOffsetLabel(%d) = %q, want %q", secs, got, want)
		}
	}
}

// TestParseZoneTab keeps only offered zones and reads their offset at the
// given moment, so daylight time shows.
func TestParseZoneTab(t *testing.T) {
	tab := "# comment\n" +
		"US\t+404251-0740023\tAmerica/New_York\tEastern (most areas)\n" +
		"IN\t+2232+08822\tAsia/Kolkata\n" +
		"JP\t+353916+1394441\tAsia/Tokyo\n"
	offered := map[string]bool{"America/New_York": true, "Asia/Kolkata": true}
	winter := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	summer := time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC)
	z := parseZoneTab(tab, offered, winter)
	if len(z) != 2 || z[0].ID != "America/New_York" || z[0].Offset != "UTC-5" || z[1].ID != "Asia/Kolkata" || z[1].Offset != "UTC+5:30" {
		t.Fatalf("winter zones = %+v", z)
	}
	if z[1].Lat < 22.5 || z[1].Lat > 22.6 || z[1].Lon < 88.3 || z[1].Lon > 88.4 {
		t.Errorf("Kolkata at %v, %v", z[1].Lat, z[1].Lon)
	}
	if s := parseZoneTab(tab, offered, summer); s[0].Offset != "UTC-4" {
		t.Errorf("New York in July = %s, want UTC-4", s[0].Offset)
	}
}

func TestBridgeInstallStreamsEventsAndHandsTheBackendTheWizardEnv(t *testing.T) {
	h := newBridgeHarness(t, `echo preparing
for s in partition filesystems mount pacstrap configure bootloader; do
  echo "@@RYOKU_STEP $s"
  echo "working on $s"
done
printf 'progress 1%%\rprogress 100%%\n'
echo "@@RYOKU_DONE"
`)
	components := map[string]any{}
	msgs := h.run(t, map[string]any{"id": 7, "op": "install", "answers": bridgeAnswersFor(map[string]any{"components": components})})
	if msgs[0]["id"] != float64(7) || msgs[0]["ok"] != true {
		t.Fatalf("install reply = %v, want ok first", msgs[0])
	}
	want := []string{"log preparing"}
	for i, s := range []string{"partition", "filesystems", "mount", "pacstrap", "configure", "bootloader"} {
		want = append(want, fmt.Sprintf("step %s %d/6", s, i), "log working on "+s)
	}
	want = append(want, "log progress 100%", "done")
	if got := eventTrail(msgs[1:]); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("events:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	env := h.backendEnv(t)
	for name, wantValue := range map[string]string{
		"RYOKU_DISK": bridgeTestDisk, "RYOKU_DISK_STRATEGY": "whole", "RYOKU_HOSTNAME": "testbox",
		"RYOKU_USERNAME": "owner", "RYOKU_FULLNAME": "Owner Name", "RYOKU_DRYRUN": "1",
		"RYOKU_COMPOSITOR": h.base.picks["compositor"],
	} {
		if got, _ := envValue(env, name); got != wantValue || got == "" {
			t.Errorf("%s = %q, want %q", name, got, wantValue)
		}
	}
	hash, _ := envValue(env, "RYOKU_PASSWORD_HASH")
	if !accountHashValid(hash) || strings.Contains(hash, "plain secret 42") {
		t.Errorf("RYOKU_PASSWORD_HASH = %q, want a sha512-crypt hash", hash)
	}
	if _, ok := envValue(env, "RYOKU_ENCRYPT"); ok {
		t.Error("encryption requested without being asked for")
	}
	if _, ok := envValue(env, "RYOKU_SECUREBOOT"); ok {
		t.Error("Secure Boot keys requested without being asked for")
	}

	log, err := os.ReadFile(filepath.Join(h.logDir, "shinkigen-install.log"))
	if err != nil || !strings.Contains(string(log), "working on pacstrap") {
		t.Fatalf("install log = %q, %v", log, err)
	}
	for _, msg := range msgs {
		line, _ := json.Marshal(msg)
		if strings.Contains(string(line), "plain secret 42") {
			t.Fatalf("the password reached stdout: %s", line)
		}
	}
}

func TestBridgeInstallRefusesMissingDisk(t *testing.T) {
	h := newBridgeHarness(t, "echo should not run\n")
	answers := bridgeAnswersFor(nil)
	delete(answers, "disk")
	msgs := h.run(t, map[string]any{"id": 3, "op": "install", "answers": answers})
	if len(msgs) != 1 || msgs[0]["ok"] != false || msgs[0]["error"] == "" {
		t.Fatalf("reply = %v, want one ok:false with a reason", msgs)
	}
	if _, err := os.Stat(h.envFile); err == nil {
		t.Fatal("the backend ran without a disk")
	}
}

func TestBridgeInstallFailureNamesTheStageAndTheCause(t *testing.T) {
	h := newBridgeHarness(t, `echo "@@RYOKU_STEP partition"
echo "@@RYOKU_STEP filesystems"
echo 'ERROR: an early warning that was not fatal' >&2
echo 'ERROR: mkfs.btrfs could not format /dev/x2' >&2
echo 'ERROR: install failed at stage "filesystems" (exit 1)' >&2
exit 1
`)
	msgs := h.run(t, map[string]any{"id": 1, "op": "install", "answers": bridgeAnswersFor(nil)})
	last := msgs[len(msgs)-1]
	if last["event"] != "failed" || last["stage"] != "filesystems" ||
		!strings.Contains(last["error"].(string), `install failed at stage "filesystems"`) {
		t.Fatalf("last event = %v, want failed at filesystems", last)
	}
	if last["reason"] != "mkfs.btrfs could not format /dev/x2" {
		t.Errorf("reason = %q, want the last die line", last["reason"])
	}
	if got := eventTrail(msgs[1:]); got[0] != "step partition 0/6" || got[1] != "step filesystems 1/6" {
		t.Fatalf("events = %v", got)
	}
	if held, _ := installLockHeld(); held {
		t.Error("the install lock outlived the failed install")
	}
}

// Without a die line (a crash, a kill) the reason repeats the error.
func TestBridgeInstallFailureWithoutCauseRepeatsTheError(t *testing.T) {
	h := newBridgeHarness(t, "echo '@@RYOKU_STEP partition'\nexit 3\n")
	msgs := h.run(t, map[string]any{"id": 1, "op": "install", "answers": bridgeAnswersFor(nil)})
	last := msgs[len(msgs)-1]
	if last["event"] != "failed" || last["reason"] == "" || last["reason"] != last["error"] {
		t.Fatalf("last event = %v, want reason == error", last)
	}
}

// The GUI has no esc key and no 'Erase whole disk' row: every wizard reason
// the bridge passes on must read in the GUI's terms.
func TestBridgeReasonsDropTUIKeyHints(t *testing.T) {
	old := bridgeIsRoot
	t.Cleanup(func() { bridgeIsRoot = old })
	m := model{picks: map[string]string{"disk": "alongside"}, existing: []part{{dev: "root", size: 200}}, diskG: 238}
	for _, root := range []bool{true, false} {
		bridgeIsRoot = func() bool { return root }
		got := layoutReason(m, false)
		if !strings.Contains(got, "GPT") || !strings.Contains(got, "whole disk") ||
			strings.Contains(strings.ToLower(got), "esc") || strings.Contains(got, "Erase whole disk") {
			t.Errorf("root=%v: alongside GPT reason = %q", root, got)
		}
	}
	bridgeIsRoot = func() bool { return false }
	if got := layoutReason(m, true); got != "Run as root to check free space." {
		t.Errorf("unprivileged dry run reason = %q", got)
	}
	m.diskG = 10
	if got := guiText(m.partBlockReason()); got != "Disk is 10G; Ryoku needs at least 32G. Pick another disk." {
		t.Errorf("too-small reason = %q", got)
	}
	if got := guiText("Probe failed. Press esc to go back."); got != "Probe failed." {
		t.Errorf("unknown hint left in place: %q", got)
	}
}

// TestBridgeSocials checks the done page's QR rows over the real RPC loop: each
// link's matrix is square, binary and a QR symbol a phone camera can lock on to
// (the three finder patterns sit in their corners).
func TestBridgeSocials(t *testing.T) {
	var out bytes.Buffer
	newBridge(strings.NewReader(`{"id":7,"op":"socials"}`+"\n"), &out).serve()
	var reply struct {
		OK     bool `json:"ok"`
		Result struct {
			Items []bridgeSocial `json:"items"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &reply); err != nil || !reply.OK {
		t.Fatalf("reply %q: %v", out.String(), err)
	}
	want := []struct{ id, url string }{
		{"discord", "https://discord.gg/8KjBmUEyKA"},
		{"youtube", "https://www.youtube.com/@neur0_map"},
		{"reddit", "https://www.reddit.com/r/RyokuArch"},
		{"x", "https://x.com/neur0map"},
		{"kofi", "https://ko-fi.com/ryokuarch"},
		{"docs", "https://docs.ryoku.dev"},
	}
	if len(reply.Result.Items) != len(want) {
		t.Fatalf("got %d items, want %d", len(reply.Result.Items), len(want))
	}
	for i, it := range reply.Result.Items {
		if it.ID != want[i].id || it.URL != want[i].url || it.Label == "" {
			t.Errorf("item %d: %s %q label %q, want %s %q", i, it.ID, it.URL, it.Label, want[i].id, want[i].url)
		}
		// Versions are 21, 25, 29, ... modules per side.
		if it.Size < 21 || (it.Size-17)%4 != 0 || len(it.Rows) != it.Size {
			t.Fatalf("%s: size %d with %d rows", it.ID, it.Size, len(it.Rows))
		}
		for y, r := range it.Rows {
			if len(r) != it.Size || strings.Trim(r, "01") != "" {
				t.Fatalf("%s: row %d is %q", it.ID, y, r)
			}
		}
		dark := func(x, y int) bool { return it.Rows[y][x] == '1' }
		for _, c := range [][2]int{{0, 0}, {it.Size - 7, 0}, {0, it.Size - 7}} {
			x, y := c[0], c[1]
			// Finder: dark 7x7 ring, light ring inside it, dark 3x3 core,
			// light separator outside.
			if !dark(x, y) || !dark(x+6, y+6) || dark(x+1, y+1) || !dark(x+3, y+3) || !dark(x+2, y+4) {
				t.Errorf("%s: no finder pattern at %d,%d", it.ID, x, y)
			}
		}
		if dark(7, 7) || dark(it.Size-8, 7) || dark(7, it.Size-8) {
			t.Errorf("%s: finder separators are not light", it.ID)
		}
	}
}

// facts runs one facts request and decodes it.
func (h bridgeHarness) facts(t *testing.T) bridgeFacts {
	t.Helper()
	msgs := h.run(t, map[string]any{"id": 1, "op": "facts"})
	if len(msgs) != 1 || msgs[0]["ok"] != true {
		t.Fatalf("facts reply = %v", msgs)
	}
	raw, _ := json.Marshal(msgs[0]["result"])
	var facts bridgeFacts
	if err := json.Unmarshal(raw, &facts); err != nil {
		t.Fatal(err)
	}
	return facts
}

func TestBridgeFactsCarryHardwareProfilesLayoutsAndAck(t *testing.T) {
	h := newBridgeHarness(t, "")
	f := h.facts(t)

	var ids []string
	for _, p := range f.Profiles {
		ids = append(ids, p.ID)
	}
	if strings.Join(ids, ",") == "" || !hasItem(profiles(), f.ProfileGuess) || len(f.Profiles) != len(profiles()) {
		t.Errorf("profiles = %v, guess %q", ids, f.ProfileGuess)
	}
	hw := f.Hardware
	if (hw.Firmware != "uefi" && hw.Firmware != "bios") || hw.GPUs == nil {
		t.Errorf("hardware = %+v", hw)
	}
	for _, g := range hw.GPUs {
		if !strings.Contains(",amd,intel,nvidia,other,", ","+g.Vendor+",") || g.Name == "" {
			t.Errorf("gpu = %+v", g)
		}
	}
	if re, err := regexp.Compile(f.Limits.UsernameRe); err != nil || !re.MatchString("owner") || re.MatchString("Owner") {
		t.Errorf("usernameRe %q: %v", f.Limits.UsernameRe, err)
	}
	if f.InstallRunning || f.InstallLog != "" {
		t.Errorf("installRunning = %v, %q with nothing running", f.InstallRunning, f.InstallLog)
	}

	d := f.Disks[0]
	espDef, swapDef := layoutSizeDefaults(h.base.variant)
	whole, ok := d.Layouts["whole"]
	if !ok || whole.ESP == nil || *whole.ESP != (bridgeRange{1, 4, espDef, 1}) ||
		whole.Swap != (bridgeRange{0, 64, swapDef, 2}) || !whole.Snapshots || !whole.Home || whole.Backups {
		t.Errorf("whole layout = %+v (esp %+v)", whole, whole.ESP)
	}
	if _, ok := d.Layouts["alongside"]; ok {
		t.Error("an empty disk offers an alongside layout")
	}
	if d.Ack.Whole || d.Ack.Alongside {
		t.Errorf("an empty disk asks for an erase ack: %+v", d.Ack)
	}
}

func TestGPUVendor(t *testing.T) {
	for line, want := range map[string]string{
		"00:02.0 VGA compatible controller: Intel Corporation Raptor Lake-P [Iris Xe Graphics] (rev 04)": "intel",
		"01:00.0 3D controller: NVIDIA Corporation AD107M [GeForce RTX 4060 Max-Q / Mobile] (rev a1)":    "nvidia",
		"c4:00.0 VGA compatible controller: Advanced Micro Devices, Inc. [AMD/ATI] Phoenix1 (rev c1)":    "amd",
		"03:00.0 VGA compatible controller: ATI Technologies Inc Radeon HD 4350":                         "amd",
		"00:01.0 VGA compatible controller: Red Hat, Inc. Virtio 1.0 GPU (rev 01)":                       "other",
		"00:02.0 Display controller: Matrox Electronics Systems Ltd. MGA G200eW WPCM450 (rev 0a)":        "other",
	} {
		if got := gpuVendor(line); got != want {
			t.Errorf("gpuVendor(%q) = %q, want %q", line, got, want)
		}
	}
}

func TestGPUName(t *testing.T) {
	for line, want := range map[string]string{
		"01:00.0 3D controller: NVIDIA Corporation AD107M [GeForce RTX 4060 Max-Q / Mobile] (rev a1)":                             "GeForce RTX 4060 Max-Q / Mobile",
		"c4:00.0 VGA compatible controller: Advanced Micro Devices, Inc. [AMD/ATI] Phoenix1 (rev c1)":                             "AMD Phoenix1",
		"03:00.0 VGA compatible controller: Advanced Micro Devices, Inc. [AMD/ATI] Navi 31 [Radeon RX 7900 XT/7900 XTX] (rev c8)": "Radeon RX 7900 XT/7900 XTX",
		"00:01.0 VGA compatible controller: Red Hat, Inc. Virtio 1.0 GPU (rev 01)":                                                "Red Hat, Inc. Virtio 1.0 GPU",
	} {
		if got := gpuName(line); got != want {
			t.Errorf("gpuName(%q) = %q, want %q", line, got, want)
		}
	}
}

func TestBridgeInstallPassesRootAndOtherPeople(t *testing.T) {
	h := newBridgeHarness(t, `cat "$RYOKU_EXTRA_USERS_FILE" > "$BRIDGE_TEST_ENV.users"`+"\necho @@RYOKU_DONE\n")
	answers := bridgeAnswersFor(map[string]any{
		"rootMode": "password", "rootPassword": "root secret 7",
		"people": []map[string]any{
			{"username": "bob", "fullName": " Bob B ", "role": "admin", "password": "bob secret 1"},
			{"username": "kid", "role": "standard", "password": "kid secret 2"},
		},
	})
	msgs := h.run(t, map[string]any{"id": 1, "op": "install", "answers": answers})
	if msgs[0]["ok"] != true || msgs[len(msgs)-1]["event"] != "done" {
		t.Fatalf("install = %v ... %v", msgs[0], msgs[len(msgs)-1])
	}
	env := h.backendEnv(t)
	if mode, _ := envValue(env, "RYOKU_ROOT_MODE"); mode != "password" {
		t.Errorf("RYOKU_ROOT_MODE = %q", mode)
	}
	if hash, _ := envValue(env, "RYOKU_ROOT_PASSWORD_HASH"); !accountHashValid(hash) {
		t.Errorf("RYOKU_ROOT_PASSWORD_HASH = %q", hash)
	}
	data, err := os.ReadFile(h.envFile + ".users")
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(rows) != 2 {
		t.Fatalf("other people = %q", data)
	}
	for i, want := range [][4]string{{"bob", "Bob B", "admin", "devices"}, {"kid", "", "standard", "devices"}} {
		f := strings.Split(rows[i], "\t")
		if len(f) != 6 || [4]string{f[0], f[1], f[2], f[3]} != want || !accountHashValid(f[4]) {
			t.Errorf("row %d = %q, want %v and a hash", i, rows[i], want)
		}
	}
	if path, _ := envValue(env, "RYOKU_EXTRA_USERS_FILE"); path == "" {
		t.Error("no RYOKU_EXTRA_USERS_FILE")
	} else if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the dry run left its accounts file %s behind", path)
	}
	log, _ := os.ReadFile(filepath.Join(h.logDir, "shinkigen-install.log"))
	for _, secret := range []string{"root secret 7", "bob secret 1", "kid secret 2"} {
		for _, msg := range msgs {
			line, _ := json.Marshal(msg)
			if strings.Contains(string(line), secret) {
				t.Fatalf("a password reached stdout: %s", line)
			}
		}
		if strings.Contains(string(log)+string(data), secret) {
			t.Fatalf("a password reached the log or the accounts file")
		}
	}
}

func TestBridgeInstallRefusesBadAccounts(t *testing.T) {
	person := func(name, role, password string) []map[string]any {
		return []map[string]any{{"username": name, "role": role, "password": password}}
	}
	for name, extra := range map[string]map[string]any{
		"unknown root mode":          {"rootMode": "open"},
		"root without a password":    {"rootMode": "password"},
		"person reuses the main one": {"people": person("owner", "standard", "x")},
		"person twice":               {"people": append(person("ann", "admin", "x"), person("ann", "standard", "y")...)},
		"reserved name":              {"people": person("root", "admin", "x")},
		"invalid name":               {"people": person("Bob", "admin", "x")},
		"no role":                    {"people": person("bob", "", "x")},
		"no password":                {"people": person("bob", "standard", "")},
		"colon in a full name":       {"people": []map[string]any{{"username": "bob", "fullName": "a:b", "role": "standard", "password": "x"}}},
		"main full name with colon":  {"fullName": "Owner:x"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newBridgeHarness(t, "echo should not run\n")
			msgs := h.run(t, map[string]any{"id": 2, "op": "install", "answers": bridgeAnswersFor(extra)})
			if len(msgs) != 1 || msgs[0]["ok"] != false || msgs[0]["error"] == "" {
				t.Fatalf("reply = %v, want one ok:false with a reason", msgs)
			}
			if _, err := os.Stat(h.envFile); err == nil {
				t.Fatal("the backend ran")
			}
		})
	}
}

func TestBridgeInstallLayoutClampsLikeTheWizard(t *testing.T) {
	for name, tc := range map[string]struct {
		layout map[string]any
		want   func(m model) map[string]string
	}{
		"omitted keeps the wizard defaults": {nil, func(m model) map[string]string {
			return map[string]string{"RYOKU_ESP_GIB": strconv.Itoa(m.espG), "RYOKU_SWAP_GIB": strconv.Itoa(m.swapG),
				"RYOKU_SUBVOL_SNAPSHOTS": "1", "RYOKU_SUBVOL_HOME": "1", "RYOKU_SUBVOL_BACKUPS": "0"}
		}},
		"out of range clamps": {map[string]any{"espGiB": 9, "swapGiB": 999, "snapshots": false, "home": false, "backups": true},
			func(m model) map[string]string {
				m.setRow("esp", 4)
				return map[string]string{"RYOKU_ESP_GIB": "4", "RYOKU_SWAP_GIB": strconv.Itoa(m.swapCeil()),
					"RYOKU_SUBVOL_SNAPSHOTS": "0", "RYOKU_SUBVOL_HOME": "0", "RYOKU_SUBVOL_BACKUPS": "1"}
			}},
		"below range clamps": {map[string]any{"espGiB": 0, "swapGiB": -4}, func(model) map[string]string {
			return map[string]string{"RYOKU_ESP_GIB": "1", "RYOKU_SWAP_GIB": "0"}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			h := newBridgeHarness(t, "")
			extra := map[string]any{}
			if tc.layout != nil {
				extra["layout"] = tc.layout
			}
			msgs := h.run(t, map[string]any{"id": 1, "op": "install", "answers": bridgeAnswersFor(extra)})
			if msgs[0]["ok"] != true {
				t.Fatalf("install = %v", msgs[0])
			}
			env := h.backendEnv(t)
			for k, v := range tc.want(h.base.withDisk(bridgeTestDisk, "whole")) {
				if got, _ := envValue(env, k); got != v {
					t.Errorf("%s = %q, want %q", k, got, v)
				}
			}
		})
	}
}

func TestBridgeDemoDiskOffersAlongsideBesideWindows(t *testing.T) {
	h := newBridgeHarness(t, "echo @@RYOKU_DONE\n")
	if demoDisks() != nil {
		t.Fatal("the demo disk shows without RYOKU_DRYRUN_DEMO_DISK")
	}
	t.Setenv("RYOKU_DRYRUN_DEMO_DISK", "1")
	list, size := bridgeListDisks, bridgeDiskBytes
	bridgeListDisks = func() []bridgeDisk { return append(list(), demoDisks()...) }
	bridgeDiskBytes = func(dev string) int64 {
		if dev == demoDiskDev {
			return diskBytes(dev)
		}
		return size(dev)
	}
	t.Cleanup(func() { bridgeListDisks, bridgeDiskBytes = list, size })

	f := h.facts(t)
	if len(f.Disks) != 2 || f.Disks[1].Dev != demoDiskDev {
		t.Fatalf("disks = %+v", f.Disks)
	}
	d := f.Disks[1]
	if d.Model != "Demo drive" || d.SizeBytes != demoDiskBytes || len(d.Parts) != 4 ||
		d.Parts[2].Label != "Windows" || d.Parts[2].FSType != "ntfs" || len(d.Existing) != 4 {
		t.Errorf("demo disk = %+v", d)
	}
	along, ok := d.Layouts["alongside"]
	if !d.Alongside.Possible || !ok || along.ESP != nil || d.Alongside.FreeBytes < 150<<30 {
		t.Fatalf("alongside = %+v, layout %+v", d.Alongside, along)
	}
	if !d.Ack.Whole || d.Ack.Alongside {
		t.Errorf("ack = %+v, want whole only", d.Ack)
	}

	msgs := h.run(t,
		map[string]any{"id": 1, "op": "install", "answers": bridgeAnswersFor(map[string]any{"disk": demoDiskDev, "strategy": "whole"})},
		map[string]any{"id": 2, "op": "install", "answers": bridgeAnswersFor(map[string]any{"disk": demoDiskDev, "strategy": "alongside"})})
	if msgs[0]["ok"] != false || !strings.Contains(msgs[0]["error"].(string), "erased") {
		t.Errorf("whole without the ack = %v", msgs[0])
	}
	if msgs[1]["ok"] != true || msgs[len(msgs)-1]["event"] != "done" {
		t.Fatalf("alongside = %v ... %v", msgs[1], msgs[len(msgs)-1])
	}
	env := h.backendEnv(t)
	if got, _ := envValue(env, "RYOKU_DISK"); got != demoDiskDev {
		t.Errorf("RYOKU_DISK = %q", got)
	}
	if got, _ := envValue(env, "RYOKU_DISK_STRATEGY"); got != "alongside" {
		t.Errorf("RYOKU_DISK_STRATEGY = %q", got)
	}
}

func TestBridgeInstallLockRefusesASecondInstall(t *testing.T) {
	h := newBridgeHarness(t, "echo should not run\n")
	lock, err := takeInstallLock("/var/log/ryoku-install.log")
	if err != nil {
		t.Fatal(err)
	}
	f := h.facts(t)
	if !f.InstallRunning || f.InstallLog != "/var/log/ryoku-install.log" {
		t.Errorf("facts installRunning = %v, log %q", f.InstallRunning, f.InstallLog)
	}
	msgs := h.run(t, map[string]any{"id": 1, "op": "install", "answers": bridgeAnswersFor(nil)})
	if len(msgs) != 1 || msgs[0]["ok"] != false || msgs[0]["error"] != "An install is already running." {
		t.Fatalf("reply = %v", msgs)
	}
	if _, err := os.Stat(h.envFile); err == nil {
		t.Fatal("a second backend ran beside the first")
	}
	lock.Close()
	if held, _ := installLockHeld(); held {
		t.Error("the lock is still held after it closed")
	}
}

// Disk and Wi-Fi probes may last longer than the session watchdog. A
// heartbeat from a responsive GUI must get through while a probe is busy.
func TestBridgeHeartbeatDuringProbe(t *testing.T) {
	h := newBridgeHarness(t, "")
	started, release := make(chan struct{}), make(chan struct{})
	probeNetworkOnline = func() bool {
		close(started)
		<-release
		return false
	}
	in, write := io.Pipe()
	b := newBridge(in, io.Discard)
	b.base = &h.base
	done := make(chan struct{})
	go func() { b.serve(); close(done) }()
	defer func() {
		close(release)
		write.Close()
		<-done
	}()
	if _, err := fmt.Fprintln(write, `{"id":1,"op":"facts"}`); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("probe did not start")
	}
	go fmt.Fprintln(write, `{"id":2,"op":"heartbeat"}`)
	for end := time.Now().Add(time.Second); time.Now().Before(end); {
		if _, err := os.Stat(filepath.Join(h.logDir, "shinkigen.alive")); err == nil {
			return
		}
		time.Sleep(time.Millisecond * 10)
	}
	t.Fatal("no heartbeat reached the watchdog")
}

func TestBridgeHeartbeatTouchesTheAliveFile(t *testing.T) {
	h := newBridgeHarness(t, "")
	path := filepath.Join(h.logDir, "shinkigen.alive")
	msgs := h.run(t, map[string]any{"id": 1, "op": "heartbeat"})
	info, err := os.Stat(path)
	if msgs[0]["ok"] != true || err != nil {
		t.Fatalf("first beat = %v, %v", msgs[0], err)
	}
	stale := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, stale, stale); err != nil {
		t.Fatal(err)
	}
	h.run(t, map[string]any{"id": 2, "op": "heartbeat"})
	if info, err = os.Stat(path); err != nil || time.Since(info.ModTime()) > time.Minute {
		t.Errorf("the beat did not refresh the file: %v, %v", info.ModTime(), err)
	}
}

// TestBridgeHelperProcess is no test of its own: the killed-bridge test runs
// the test binary through it as a separate bridge process it can kill.
func TestBridgeHelperProcess(t *testing.T) {
	if os.Getenv("BRIDGE_HELPER") != "1" {
		t.Skip("runs only as the killed-bridge test's helper process")
	}
	h := newBridgeHarness(t, "")
	os.Setenv("XDG_RUNTIME_DIR", os.Getenv("BRIDGE_HELPER_RUNTIME"))
	os.Setenv("RYOKU_BACKEND", os.Getenv("BRIDGE_HELPER_BACKEND"))
	b := newBridge(os.Stdin, os.Stdout)
	base := h.base
	b.base = &base
	b.serve()
	os.Exit(0)
}

// The GUI's watchdog kills the bridge with the GUI; the backend runs on in its
// own process group. It must keep the install lock and its log, so a second
// bridge reports the install and refuses another one until it ends.
func TestBridgeInstallOutlivesAKilledBridge(t *testing.T) {
	h := newBridgeHarness(t, "echo @@RYOKU_DONE\n")
	dir := t.TempDir()
	started, release := filepath.Join(dir, "started"), filepath.Join(dir, "release")
	backend := filepath.Join(dir, "slow-backend")
	script := "#!/bin/sh\n[ \"$1\" = probe ] && exit 0\necho '@@RYOKU_STEP partition'\n: > " + started +
		"\nwhile [ ! -e " + release + " ]; do sleep 0.05; done\necho 'still writing after the bridge died'\necho '@@RYOKU_DONE'\n"
	if err := os.WriteFile(backend, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.WriteFile(release, nil, 0o644) }) // never leave the backend waiting

	helper := exec.Command(os.Args[0], "-test.run=^TestBridgeHelperProcess$")
	helper.Env = append(os.Environ(), "BRIDGE_HELPER=1", "BRIDGE_HELPER_RUNTIME="+h.logDir, "BRIDGE_HELPER_BACKEND="+backend)
	stdin, err := helper.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := helper.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := helper.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = helper.Process.Kill(); _ = helper.Wait() })
	req, _ := json.Marshal(map[string]any{"id": 1, "op": "install", "answers": bridgeAnswersFor(nil)})
	if _, err := stdin.Write(append(req, '\n')); err != nil {
		t.Fatal(err)
	}
	reply, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil || !strings.Contains(reply, `"ok":true`) {
		t.Fatalf("helper bridge install reply = %q, %v", reply, err)
	}
	waitFor := func(what string, cond func() bool) {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); !cond(); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for %s", what)
			}
		}
	}
	waitFor("the backend to start", func() bool { _, err := os.Stat(started); return err == nil })

	_ = helper.Process.Kill()
	_ = helper.Wait()

	logPath := filepath.Join(h.logDir, "shinkigen-install.log")
	if f := h.facts(t); !f.InstallRunning || f.InstallLog != logPath {
		t.Fatalf("after the bridge died: installRunning %v, installLog %q", f.InstallRunning, f.InstallLog)
	}
	msgs := h.run(t, map[string]any{"id": 2, "op": "install", "answers": bridgeAnswersFor(nil)})
	if len(msgs) != 1 || msgs[0]["error"] != "An install is already running." {
		t.Fatalf("second install = %v", msgs)
	}
	if _, err := os.Stat(h.envFile); err == nil {
		t.Fatal("a second backend ran beside the first")
	}

	if err := os.WriteFile(release, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	waitFor("the backend to exit", func() bool { held, _ := installLockHeld(); return !held })
	waitFor("the backend's last line", func() bool {
		log, _ := os.ReadFile(logPath)
		return strings.Contains(string(log), "@@RYOKU_DONE")
	})
	if log, _ := os.ReadFile(logPath); !strings.Contains(string(log), "still writing after the bridge died") {
		t.Errorf("the backend lost its output with the bridge: %q", log)
	}
	msgs = h.run(t, map[string]any{"id": 3, "op": "install", "answers": bridgeAnswersFor(nil)})
	if msgs[0]["ok"] != true || msgs[len(msgs)-1]["event"] != "done" {
		t.Fatalf("install after the first ended = %v ... %v", msgs[0], msgs[len(msgs)-1])
	}
}

// A lock held only by something that inherited it from a finished backend (a
// daemon the install left behind) is stale: the next install takes over.
func TestInstallLockHeldOnlyByAStrayIsStale(t *testing.T) {
	newBridgeHarness(t, "")
	lock, err := takeInstallLock("/var/log/ryoku-install.log")
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	gone := exec.Command("true")
	if err := gone.Run(); err != nil {
		t.Fatal(err)
	}
	lock.record("/var/log/ryoku-install.log", gone.Process.Pid) // a backend that already exited
	if held, _ := installLockHeld(); held {
		t.Error("a lock whose backend exited reads as a running install")
	}
	next, err := takeInstallLock("/run/user/x/shinkigen-install.log")
	if err != nil {
		t.Fatalf("the stale lock blocked the next install: %v", err)
	}
	next.Close()
}

// lsblkUSBFirst is `lsblk -dpno NAME,SIZE,MODEL,TRAN,ROTA,TYPE,RM -P` on a
// laptop with a USB SSD plugged in: the UAS enclosure reports RM=0 and lsblk
// lists it before the internal NVMe.
const lsblkUSBFirst = `NAME="/dev/sda" SIZE="931.5G" MODEL="CT1000P310SSD8" TRAN="usb" ROTA="0" TYPE="disk" RM="0"
NAME="/dev/sdb" SIZE="14.9G" MODEL="Flash Disk" TRAN="usb" ROTA="0" TYPE="disk" RM="1"
NAME="/dev/sr0" SIZE="1024M" MODEL="DVD RW" TRAN="sata" ROTA="0" TYPE="rom" RM="1"
NAME="/dev/zram0" SIZE="4G" MODEL="" TRAN="" ROTA="0" TYPE="disk" RM="0"
NAME="/dev/mmcblk0" SIZE="59.5G" MODEL="" TRAN="mmc" ROTA="0" TYPE="disk" RM="1"
NAME="/dev/nvme0n1" SIZE="238.5G" MODEL="WDC PC SN530 SDBPNPZ-256G-1002" TRAN="nvme" ROTA="0" TYPE="disk" RM="0"
NAME="/dev/sdc" SIZE="465.8G" MODEL="ST500LM030" TRAN="sata" ROTA="1" TYPE="disk" RM="0"`

func TestInstallableDisksPutInternalFirst(t *testing.T) {
	disks := orderInstallableDisks(parseLsblkPairs(lsblkUSBFirst), "")
	var got []string
	for _, d := range disks {
		got = append(got, fmt.Sprintf("%s %s %v", d.dev, d.tran, d.external()))
	}
	want := []string{
		"/dev/nvme0n1 nvme false", "/dev/sdc sata false",
		"/dev/sda usb true", "/dev/sdb usb true", "/dev/mmcblk0 mmc true",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("disks:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestDiskGuessNeverPicksAnExternalDisk(t *testing.T) {
	for name, tc := range map[string]struct {
		disks []bridgeDiskFact
		want  string
	}{
		"internal after usb":     {[]bridgeDiskFact{{Dev: "/dev/sda", External: true}, {Dev: "/dev/nvme0n1"}}, "/dev/nvme0n1"},
		"small internal skipped": {[]bridgeDiskFact{{Dev: "/dev/mmcblk0", TooSmall: true}, {Dev: "/dev/sda", External: true}, {Dev: "/dev/sdc"}}, "/dev/sdc"},
		"only external":          {[]bridgeDiskFact{{Dev: "/dev/sda", External: true}}, ""},
		"only a small internal":  {[]bridgeDiskFact{{Dev: "/dev/mmcblk0", TooSmall: true}, {Dev: "/dev/sda", External: true}}, ""},
	} {
		if got := diskGuess(tc.disks); got != tc.want {
			t.Errorf("%s: diskGuess = %q, want %q", name, got, tc.want)
		}
	}
}

func TestBridgeFactsMarkUSBDisksExternal(t *testing.T) {
	h := newBridgeHarness(t, "")
	bridgeListDisks = func() []bridgeDisk {
		return orderInstallableDisks(parseLsblkPairs(`NAME="/dev/sda" SIZE="931.5G" MODEL="CT1000P310SSD8" TRAN="usb" ROTA="0" TYPE="disk" RM="0"
NAME="/dev/nvme0n1" SIZE="476.9G" MODEL="Samsung SSD 980" TRAN="nvme" ROTA="0" TYPE="disk" RM="0"`), "")
	}
	f := h.facts(t)
	if len(f.Disks) != 2 || f.Disks[0].Dev != "/dev/nvme0n1" || f.Disks[0].Bus != "nvme" || f.Disks[0].External ||
		f.Disks[1].Dev != "/dev/sda" || f.Disks[1].Bus != "usb" || !f.Disks[1].External || f.Disks[1].Removable {
		t.Fatalf("disks = %+v", f.Disks)
	}
	if f.DiskGuess != "/dev/nvme0n1" {
		t.Errorf("diskGuess = %q, want the internal NVMe", f.DiskGuess)
	}
}

// A facts refresh during this bridge's own install must not report another
// install running: the GUI would leave its progress for the attach view.
func TestBridgeFactsDoNotCountTheirOwnInstall(t *testing.T) {
	h := newBridgeHarness(t, "while [ ! -e \"$BRIDGE_TEST_ENV.release\" ]; do sleep 0.02; done\necho @@RYOKU_DONE\n")
	release := h.envFile + ".release"
	t.Cleanup(func() { _ = os.WriteFile(release, nil, 0o644) })
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	b := newBridge(inR, outW)
	base := h.base
	b.base = &base
	served := make(chan int, 1)
	go func() { served <- b.serve(); outW.Close() }()
	out := bufio.NewReader(outR)
	send := func(req map[string]any) {
		line, _ := json.Marshal(req)
		if _, err := inW.Write(append(line, '\n')); err != nil {
			t.Fatal(err)
		}
	}
	replyTo := func(id float64) map[string]any {
		t.Helper()
		for {
			line, err := out.ReadString('\n')
			if err != nil {
				t.Fatalf("no reply %v: %v", id, err)
			}
			var msg map[string]any
			if json.Unmarshal([]byte(line), &msg) == nil && msg["id"] == id {
				return msg
			}
		}
	}
	send(map[string]any{"id": 1, "op": "install", "answers": bridgeAnswersFor(nil)})
	if r := replyTo(1); r["ok"] != true {
		t.Fatalf("install = %v", r)
	}
	if held, _ := installLockHeld(); !held {
		t.Fatal("the running install does not hold the lock")
	}
	send(map[string]any{"id": 2, "op": "facts"})
	r := replyTo(2)
	if facts, _ := r["result"].(map[string]any); facts["installRunning"] != false || facts["installLog"] != "" {
		t.Errorf("facts during our own install: installRunning %v, installLog %v", facts["installRunning"], facts["installLog"])
	}
	if err := os.WriteFile(release, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	inW.Close()
	go func() { _, _ = io.Copy(io.Discard, out) }()
	if code := <-served; code != 0 {
		t.Fatalf("bridge exit code %d", code)
	}
}

// pacmanSample is real pacman output with stdout on a file (the backend's
// install log): `pacman -Sy filesystem iana-etc tzdata` into a scratch root.
const pacmanSample = `:: Synchronizing package databases...
 cachyos-v3 downloading...
 core downloading...
 extra downloading...
 multilib downloading...
 warpdotdev downloading...
resolving dependencies...
looking for conflicting packages...

Packages (3) filesystem-2025.10.12-1  iana-etc-20260617-1  tzdata-2026f-1

Total Download Size:   0.71 MiB
Total Installed Size:  5.70 MiB

:: Proceed with installation? [Y/n] 
:: Retrieving packages...
 iana-etc-20260617-1-any downloading...
 tzdata-2026f-1-x86_64 downloading...
 filesystem-2025.10.12-1-any downloading...
checking keyring...
checking package integrity...
loading package files...
checking for file conflicts...
checking available disk space...
:: Processing package changes...
installing iana-etc...
installing filesystem...
installing tzdata...
Optional dependencies for tzdata
    bash: for tzselect
    glibc: for zdump, zic`

// fakeClock steps one second a call, so the throttle never hides an event.
func fakeClock(step time.Duration) func() time.Time {
	t := time.Unix(1_800_000_000, 0)
	return func() time.Time { t = t.Add(step); return t }
}

func feedProgress(p *progressTracker, out string) []bridgeProgressEvent {
	var evs []bridgeProgressEvent
	for _, line := range strings.Split(out, "\n") {
		if ev, ok := p.line(line); ok {
			evs = append(evs, ev)
		}
	}
	return evs
}

func assertRising(t *testing.T, evs []bridgeProgressEvent, step string) {
	t.Helper()
	last := 0.0
	for _, ev := range evs {
		if ev.Event != "progress" || ev.Step != step || ev.Fraction <= last || ev.Fraction >= 1 {
			t.Fatalf("event %+v after %v (all: %+v)", ev, last, evs)
		}
		last = ev.Fraction
	}
}

// bigTransaction is the sample's shape for n packages with two hooks.
func bigTransaction(n int) string {
	var b strings.Builder
	b.WriteString(":: Synchronizing package databases...\n core downloading...\nresolving dependencies...\n\n")
	fmt.Fprintf(&b, "Packages (%d) pkg-1-1\n\nTotal Download Size:   500.00 MiB\n:: Retrieving packages...\n", n)
	for i := range n {
		fmt.Fprintf(&b, " pkg%d-1-1-x86_64 downloading...\n", i)
	}
	b.WriteString("checking keyring...\nchecking package integrity...\n:: Processing package changes...\n")
	for i := range n {
		fmt.Fprintf(&b, "installing pkg%d...\n", i)
	}
	b.WriteString(":: Running post-transaction hooks...\n(1/2) Arming ConditionNeedsUpdate...\n(2/2) Updating linux initcpios...\n")
	return b.String()
}

func TestProgressFromRecordedPacmanOutput(t *testing.T) {
	p := newProgressTracker(fakeClock(time.Second))
	if evs := feedProgress(p, pacmanSample); len(evs) != 0 {
		t.Fatalf("progress outside a step: %+v", evs)
	}
	p.start("pacstrap")
	evs := feedProgress(p, pacmanSample)
	// 3 downloads + 3 installs; the database downloads come before the list.
	if len(evs) != 6 {
		t.Fatalf("events = %+v", evs)
	}
	assertRising(t, evs, "pacstrap")
	if share := 3.0 / 33; evs[5].Fraction < share*0.89 || evs[5].Fraction > share {
		t.Errorf("a 3-package transaction ends at %v, want about %v", evs[5].Fraction, share*0.9)
	}
}

func TestProgressAcrossALongStep(t *testing.T) {
	p := newProgressTracker(fakeClock(time.Second))
	p.start("configure")
	lines := strings.Split(bigTransaction(200), "\n")
	share := 200.0 / 230
	near := func(what string, got, want float64) {
		t.Helper()
		if got < want-0.003 || got > want+0.003 {
			t.Errorf("%s: fraction %v, want %v", what, got, want)
		}
	}
	var evs []bridgeProgressEvent
	feed := func(upTo string) {
		for len(lines) > 0 {
			line := lines[0]
			lines = lines[1:]
			if ev, ok := p.line(line); ok {
				evs = append(evs, ev)
			}
			if line == upTo {
				return
			}
		}
	}
	feed(" pkg99-1-1-x86_64 downloading...")
	near("half fetched", p.frac, share*0.35*0.5)
	feed("installing pkg199...")
	near("all unpacked", p.frac, share*0.9)
	feed("")
	near("after the hooks", p.frac, share)
	assertRising(t, evs, "configure")
	if last := evs[len(evs)-1].Fraction; last < share-0.003 {
		t.Errorf("last event %v lags the fraction %v", last, share)
	}
	// A follow-up transaction in the same step only moves the bar forward.
	more := feedProgress(p, bigTransaction(20))
	assertRising(t, append(evs[len(evs)-1:], more...), "configure")

	p.start("bootloader")
	if evs := feedProgress(p, "installing late...\n"); len(evs) != 0 {
		t.Errorf("a line before any package list moved the bar: %+v", evs)
	}
}

func TestProgressReadsCountedLinesAndThrottles(t *testing.T) {
	p := newProgressTracker(fakeClock(time.Second))
	p.start("pacstrap")
	evs := feedProgress(p, "(1/4) checking keys in keyring\n(1/4) installing a\n(2/4) installing b\n(4/4) upgrading d\n")
	assertRising(t, evs, "pacstrap")
	if len(evs) != 3 || evs[2].Fraction < 0.9*4/34-0.002 {
		t.Errorf("counted events = %+v", evs)
	}

	p = newProgressTracker(fakeClock(50 * time.Millisecond)) // 20 lines a second
	p.start("pacstrap")
	evs = feedProgress(p, bigTransaction(400))
	seconds := float64(2*400+8) * 0.05
	if max := int(seconds*5) + 1; len(evs) > max || len(evs) < max/2 {
		t.Errorf("%d events over %.0fs, want at most %d", len(evs), seconds, max)
	}
	assertRising(t, evs, "pacstrap")
}

func TestBridgeInstallStreamsStepProgress(t *testing.T) {
	sample := filepath.Join(t.TempDir(), "pacman.out")
	if err := os.WriteFile(sample, []byte(bigTransaction(30)), 0o644); err != nil {
		t.Fatal(err)
	}
	h := newBridgeHarness(t, "echo '@@RYOKU_STEP pacstrap'\ncat "+sample+"\necho '@@RYOKU_STEP configure'\necho @@RYOKU_DONE\n")
	old := progressClock
	progressClock = fakeClock(time.Second)
	t.Cleanup(func() { progressClock = old })
	msgs := h.run(t, map[string]any{"id": 1, "op": "install", "answers": bridgeAnswersFor(nil)})
	var evs []bridgeProgressEvent
	for _, m := range msgs {
		if m["event"] == "progress" {
			evs = append(evs, bridgeProgressEvent{"progress", m["step"].(string), m["fraction"].(float64)})
		}
	}
	if len(evs) < 30 {
		t.Fatalf("progress events = %+v", evs)
	}
	assertRising(t, evs, "pacstrap")
	if msgs[len(msgs)-1]["event"] != "done" {
		t.Fatalf("last = %v", msgs[len(msgs)-1])
	}
}

// pacman in the backend speaks English for the progress parser, whatever the
// session locale; the backend's own messages follow RYOKU_LANG.
func TestBackendEnvironKeepsPacmanEnglish(t *testing.T) {
	t.Setenv("LANG", "fr_FR.UTF-8")
	t.Setenv("LC_ALL", "de_DE.UTF-8")
	t.Setenv("LC_MESSAGES", "de_DE.UTF-8")
	t.Setenv("LC_CTYPE", "de_DE.UTF-8")
	env := map[string]string{}
	for _, kv := range backendEnviron([]string{"RYOKU_LANG=de", "RYOKU_DISK=/dev/x"}) {
		k, v, _ := strings.Cut(kv, "=")
		env[k] = v // the last one wins, as exec keeps it
	}
	for k, want := range map[string]string{
		"LC_MESSAGES": "C", "LANG": "de_DE.UTF-8", "LC_CTYPE": "de_DE.UTF-8", "RYOKU_LANG": "de", "RYOKU_DISK": "/dev/x",
	} {
		if env[k] != want {
			t.Errorf("%s = %q, want %q", k, env[k], want)
		}
	}
	if v, ok := env["LC_ALL"]; ok {
		t.Errorf("LC_ALL=%q would outrank LC_MESSAGES", v)
	}
}

func TestBridgeInstallRunsTheBackendWithEnglishMessages(t *testing.T) {
	t.Setenv("LC_ALL", "es_ES.UTF-8")
	lang := i18n.Lang()
	t.Cleanup(func() { i18n.Use(lang) }) // the install's lang.set is process-wide
	h := newBridgeHarness(t, "echo @@RYOKU_DONE\n")
	msgs := h.run(t, map[string]any{"id": 1, "op": "install", "answers": bridgeAnswersFor(map[string]any{"lang": "es"})})
	if msgs[0]["ok"] != true {
		t.Fatalf("install = %v", msgs[0])
	}
	env := h.backendEnv(t)
	if got, _ := envValue(env, "LC_MESSAGES"); got != "C" {
		t.Errorf("LC_MESSAGES = %q", got)
	}
	if got, ok := envValue(env, "LC_ALL"); ok {
		t.Errorf("LC_ALL = %q reached the backend", got)
	}
	if got, _ := envValue(env, "RYOKU_LANG"); got != "es" {
		t.Errorf("RYOKU_LANG = %q, want the GUI's language", got)
	}
}
