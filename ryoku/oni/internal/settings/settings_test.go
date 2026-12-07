package settings

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"ryoku/oni/internal/paths"
)

func isolate(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	path := paths.ShellJSON()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func load(t *testing.T, path string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v map[string]any
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("shell.json does not parse after a write: %v\n%s", err, b)
	}
	return v
}

// shellWrite does what the shell daemon does for one of its own keys: its
// own lock file handle, a read, a change, a .tmp file and a rename.
func shellWrite(path string, change func(map[string]any)) error {
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	full := map[string]any{}
	if b, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(b, &full); err != nil {
			return err
		}
	}
	change(full)
	b, err := json.MarshalIndent(full, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

func TestDefaultsFillWhatTheFileLeavesOut(t *testing.T) {
	path := isolate(t)
	got, err := Read()
	if err != nil || !reflect.DeepEqual(got, Defaults()) {
		t.Fatalf("missing file: %+v, %v", got, err)
	}
	if Enabled() {
		t.Fatal("Oni is on with no settings file")
	}
	want := Defaults()
	if want.On || want.FullAccess || !want.VoiceCommand || !want.Shield || !want.LogText || want.Gate.On || want.Gate.Port != 4102 {
		t.Fatalf("defaults differ from the contract: %+v", want)
	}

	write(t, path, `{"oni":{"on":true,"voiceCommand":"yes","shield":null,"model":"m","gate":{"on":true,"port":99999},"harnesses":[{"id":"omp","b":1, "a":2}]}}`)
	got, err = Read()
	if err != nil {
		t.Fatal(err)
	}
	want.On, want.Model, want.Gate.On = true, "m", true
	want.Harnesses = json.RawMessage(`[{"a":2,"b":1,"id":"omp"}]`)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Read = %+v\nwant  %+v", got, want)
	}
	if !Enabled() {
		t.Fatal("oni.on is true but Enabled says off")
	}

	write(t, path, `{"oni":`)
	if got, err := Read(); err == nil || !reflect.DeepEqual(got, Defaults()) {
		t.Fatalf("unparseable file: %+v, %v", got, err)
	}
}

func TestConcurrentWritersLoseNothing(t *testing.T) {
	path := isolate(t)
	write(t, path, `{"bar":{"style":"orpheus"}}`)
	const patches, shellWrites = 24, 24
	var wg sync.WaitGroup
	errs := make(chan error, patches+shellWrites)
	for i := range patches {
		wg.Go(func() { errs <- Patch(fmt.Sprintf("items.k%d", i), i) })
	}
	for range shellWrites {
		wg.Go(func() {
			errs <- shellWrite(path, func(full map[string]any) {
				n, _ := full["count"].(float64)
				full["count"] = n + 1
			})
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	full := load(t, path)
	if full["count"] != json.Number(fmt.Sprint(shellWrites)) {
		t.Fatalf("the shell's count is %v after %d increments", full["count"], shellWrites)
	}
	items := full["oni"].(map[string]any)["items"].(map[string]any)
	for i := range patches {
		if items[fmt.Sprintf("k%d", i)] != json.Number(fmt.Sprint(i)) {
			t.Fatalf("patch %d was lost: %v", i, items)
		}
	}
	if full["bar"].(map[string]any)["style"] != "orpheus" {
		t.Fatalf("an unrelated key changed: %v", full["bar"])
	}
}

func TestAnUnparseableFileIsNeverOverwritten(t *testing.T) {
	path := isolate(t)
	broken := `{"bar": {"style": "orpheus",}`
	write(t, path, broken)
	err := Patch("on", true)
	if err == nil || !strings.Contains(err.Error(), "not valid JSON") {
		t.Fatalf("Patch on a broken file: %v", err)
	}
	if err := Remove("on"); err == nil {
		t.Fatal("Remove on a broken file succeeded")
	}
	b, _ := os.ReadFile(path)
	if string(b) != broken {
		t.Fatalf("the broken file was rewritten:\n%s", b)
	}
}

func TestOtherKeysKeepTheirMeaning(t *testing.T) {
	path := isolate(t)
	original := `{
	"bar": {"x": [1, 2.5, {"big": 12345678901234567890, "deep": {"s": "<&>"}}], "empty": {}},
	"oni": {"gate": {"port": 5000, "extra": [true, null]}, "custom": "kept"},
	"z": null
}`
	write(t, path, original)
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	before := load(t, path)
	if err := Patch("gate.on", true); err != nil {
		t.Fatal(err)
	}
	after := load(t, path)
	gate := before["oni"].(map[string]any)["gate"].(map[string]any)
	gate["on"] = true
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("the file's meaning changed beyond oni.gate.on:\nwant %v\ngot  %v", before, after)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode after a patch: %v, %v", info.Mode(), err)
	}
	if got, _ := Read(); !got.Gate.On || got.Gate.Port != 5000 {
		t.Fatalf("Read after the patch: %+v", got.Gate)
	}

	if err := Remove("custom"); err != nil {
		t.Fatal(err)
	}
	delete(before["oni"].(map[string]any), "custom")
	if after := load(t, path); !reflect.DeepEqual(before, after) {
		t.Fatalf("Remove changed more than its key: %v", after)
	}
	if err := Remove("missing.deeper"); err != nil {
		t.Fatalf("removing a missing key: %v", err)
	}
	if err := Patch("custom.deeper", 1); err != nil {
		t.Fatal(err)
	}
	if err := Patch("custom.deeper.leaf", 1); err == nil {
		t.Fatal("a patch descended through a number")
	}
}

func TestANewFileIsWorldReadable(t *testing.T) {
	path := isolate(t)
	old := syscall.Umask(0o077)
	t.Cleanup(func() { syscall.Umask(old) })
	if err := Patch("on", true); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("a new shell.json has mode %v, %v", info.Mode(), err)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("the temporary file was left behind: %v", err)
	}
}

func TestWatchSendsOnlyOniChanges(t *testing.T) {
	path := isolate(t)
	write(t, path, `{"bar":1}`)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, err := Watch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	next := func() Oni {
		t.Helper()
		select {
		case v, ok := <-ch:
			if !ok {
				t.Fatal("the watch closed")
			}
			return v
		case <-time.After(5 * time.Second):
			t.Fatal("no change arrived")
		}
		return Oni{}
	}
	if err := Patch("on", true); err != nil {
		t.Fatal(err)
	}
	if got := next(); !got.On {
		t.Fatalf("first change: %+v", got)
	}
	if err := shellWrite(path, func(full map[string]any) { full["bar"] = 2 }); err != nil {
		t.Fatal(err)
	}
	write(t, path, `{"bar":3,"oni":{"on":true}}`)
	if err := Patch("model", "picked"); err != nil {
		t.Fatal(err)
	}
	if got := next(); got.Model != "picked" || !got.On {
		t.Fatalf("a change to another key was sent: %+v", got)
	}
	cancel()
	select {
	case _, ok := <-ch:
		if ok {
			t.Fatal("a value arrived after cancel")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the watch did not close after cancel")
	}
}

func TestWatchClosesWhenTheDirectoryGoes(t *testing.T) {
	path := isolate(t)
	ch, err := Watch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatal("the watch stayed open after its directory was removed")
	}
}

func TestOwnFilesAreWrittenPrivatelyAndWhole(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "ryoku", "oni", "gate.json")
	type gate struct {
		Port   int      `json:"port"`
		Hashes []string `json:"hashes"`
	}
	var missing gate
	if err := ReadFile(path, &missing); !os.IsNotExist(err) {
		t.Fatalf("missing file: %v", err)
	}
	want := gate{Port: 4102, Hashes: []string{"a", "b"}}
	if err := WriteFile(path, want); err != nil {
		t.Fatal(err)
	}
	var got gate
	if err := ReadFile(path, &got); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip: %+v, %v", got, err)
	}
	for p, mode := range map[string]os.FileMode{path: 0o600, filepath.Dir(path): 0o700} {
		info, err := os.Stat(p)
		if err != nil || info.Mode().Perm() != mode {
			t.Fatalf("%s mode %v, want %04o", p, info.Mode(), mode)
		}
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatalf("temporary files were left: %v", entries)
	}
	write(t, path, "{")
	if err := ReadFile(path, &got); err == nil {
		t.Fatal("a broken file was read without an error")
	}
}

func TestFixedNamesRefuseSymbolicLinks(t *testing.T) {
	for _, suffix := range []string{".lock", ".tmp"} {
		for _, dangling := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s dangling=%v", suffix, dangling), func(t *testing.T) {
				path := isolate(t)
				original := `{"bar":1}`
				write(t, path, original)
				outside := filepath.Join(t.TempDir(), "outside")
				if !dangling {
					write(t, outside, "keep")
				}
				if err := os.Symlink(outside, path+suffix); err != nil {
					t.Fatal(err)
				}
				err := Patch("on", true)
				if err == nil || !strings.Contains(err.Error(), "symbolic link") {
					t.Fatalf("Patch through a planted %s link: %v", suffix, err)
				}
				b, err := os.ReadFile(outside)
				switch {
				case dangling && !os.IsNotExist(err):
					t.Fatalf("the link's missing target was created: %q, %v", b, err)
				case !dangling && string(b) != "keep":
					t.Fatalf("the link's target was changed: %q, %v", b, err)
				}
				if b, _ := os.ReadFile(path); string(b) != original {
					t.Fatalf("shell.json changed: %q", b)
				}
			})
		}
	}
}

func TestALeftoverTempFileIsReplacedNotWrittenThrough(t *testing.T) {
	path := isolate(t)
	outside := filepath.Join(t.TempDir(), "outside")
	write(t, outside, "keep")
	if err := os.Link(outside, path+".tmp"); err != nil {
		t.Fatal(err)
	}
	if err := Patch("on", true); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(outside); string(b) != "keep" {
		t.Fatalf("a hard-linked leftover was written through: %q", b)
	}
}

func TestTheConfigDirectoryIsCreatedPrivate(t *testing.T) {
	old := syscall.Umask(0o022)
	t.Cleanup(func() { syscall.Umask(old) })
	root := t.TempDir()
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	if err := Patch("on", true); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(paths.ShellJSON())
	if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("a new config directory: %v, %v", info, err)
	}

	path := isolate(t)
	if err := Patch("on", true); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Dir(path)); err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("an existing config directory's mode changed: %v, %v", info, err)
	}
}

func TestOwnFilesRefuseASymlinkedDirectory(t *testing.T) {
	old := syscall.Umask(0o022)
	t.Cleanup(func() { syscall.Umask(old) })
	root := t.TempDir()
	outside := filepath.Join(root, "outside")
	if err := os.Mkdir(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "oni")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	err := WriteFile(filepath.Join(link, "gate.json"), map[string]int{"port": 1})
	if err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("WriteFile through a linked directory: %v", err)
	}
	info, err := os.Stat(outside)
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("the linked directory's mode changed: %v, %v", info, err)
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("files were written through the link: %v", entries)
	}
}

func TestChatAndBrowserSettings(t *testing.T) {
	path := isolate(t)
	d := Defaults()
	if d.Browser || !d.Chat.History || d.Chat.IdleStopMinutes != DefaultChatIdleStop {
		t.Fatalf("defaults %+v", d)
	}
	write(t, path, `{"oni":{"browser":true,"chat":{"history":false,"idleStopMinutes":0}}}`)
	got, err := Read()
	if err != nil || !got.Browser || got.Chat.History || got.Chat.IdleStopMinutes != 0 {
		t.Fatalf("read %+v %v", got, err)
	}
	for _, bad := range []string{`-3`, `99999`, `"5"`} {
		write(t, path, `{"oni":{"chat":{"idleStopMinutes":`+bad+`}}}`)
		if got, _ := Read(); got.Chat.IdleStopMinutes != DefaultChatIdleStop {
			t.Fatalf("idle %s read as %d", bad, got.Chat.IdleStopMinutes)
		}
	}
	if err := Patch("chat.idleStopMinutes", 30); err != nil {
		t.Fatal(err)
	}
	if got, _ := Read(); got.Chat.IdleStopMinutes != 30 || !got.Chat.History {
		t.Fatalf("after patch %+v", got.Chat)
	}
}
