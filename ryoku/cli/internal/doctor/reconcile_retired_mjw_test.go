package doctor

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

type mjwFixture struct {
	state, data, cache string
	removed, forgotten []string
}

func newMjwFixture(t *testing.T) *mjwFixture {
	t.Helper()
	root := t.TempDir()
	f := &mjwFixture{
		state: filepath.Join(root, "state"),
		data:  filepath.Join(root, "data"),
		cache: filepath.Join(root, "cache"),
	}
	t.Setenv("HOME", root)
	t.Setenv("XDG_STATE_HOME", f.state)
	t.Setenv("XDG_DATA_HOME", f.data)
	t.Setenv("XDG_CACHE_HOME", f.cache)
	oldRemove, oldForget := removeRetiredPlugin, forgetPluginPlacement
	t.Cleanup(func() {
		removeRetiredPlugin, forgetPluginPlacement = oldRemove, oldForget
	})
	removeRetiredPlugin = func(id string) error {
		f.removed = append(f.removed, id)
		if err := os.Remove(f.receipt(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return os.RemoveAll(f.pluginDir(id))
	}
	forgetPluginPlacement = func(id string) error {
		f.forgotten = append(f.forgotten, id)
		return nil
	}
	return f
}

func (f *mjwFixture) receipt(id string) string {
	return filepath.Join(f.state, "ryoku", "store", "plugins", id+".json")
}
func (f *mjwFixture) pluginDir(id string) string {
	return filepath.Join(f.data, "ryoku", "plugins", id)
}
func (f *mjwFixture) stateDir(id string) string {
	return filepath.Join(f.state, "ryoku", "plugins", id)
}
func (f *mjwFixture) cacheDir(id string) string {
	return filepath.Join(f.cache, "ryoku", "plugins", id)
}

// install lays down a widget the way the store leaves it, with state and cache.
func (f *mjwFixture) install(t *testing.T, id string, receipt bool) {
	t.Helper()
	if receipt {
		writeFile(t, f.receipt(id), `{"category":"plugins","id":"`+id+`"}`)
	}
	writeFile(t, filepath.Join(f.pluginDir(id), "manifest.json"), `{}`)
	writeFile(t, filepath.Join(f.stateDir(id), "state.json"), `{}`)
	writeFile(t, filepath.Join(f.cacheDir(id), "cache.bin"), `x`)
}

func TestRetiredMjwQuietWhenAbsent(t *testing.T) {
	f := newMjwFixture(t)
	// A plugin from elsewhere is not the collection's to remove.
	f.install(t, "other-clock", true)
	if r := reconcileRetiredMjw(false); r.status != recOK {
		t.Fatalf("nothing installed = %+v, want ok", r)
	}
	if len(f.removed) != 0 || len(f.forgotten) != 0 || !exists(f.pluginDir("other-clock")) {
		t.Fatalf("removed %v, forgot %v; want nothing touched", f.removed, f.forgotten)
	}
}

func TestRetiredMjwCheckOnlyChangesNothing(t *testing.T) {
	f := newMjwFixture(t)
	f.install(t, "mjw-calc", true)
	f.install(t, "mjw-sticker", false)
	r := reconcileRetiredMjw(true)
	if r.status != recWouldFix || r.remedy != "ryoku doctor" {
		t.Fatalf("check = %+v, want would-fix with ryoku doctor", r)
	}
	if len(f.removed) != 0 || len(f.forgotten) != 0 {
		t.Fatalf("check mode removed %v, forgot %v", f.removed, f.forgotten)
	}
	if !exists(f.pluginDir("mjw-calc")) || !exists(f.stateDir("mjw-sticker")) {
		t.Fatal("check mode removed files")
	}
}

func TestRetiredMjwRemovesEveryInstalledWidget(t *testing.T) {
	f := newMjwFixture(t)
	f.install(t, "mjw-calc", true)
	f.install(t, "mjw-sticker", false) // a tree the store holds no receipt for
	if r := reconcileRetiredMjw(false); r.status != recFixed {
		t.Fatalf("apply = %+v, want fixed", r)
	}
	want := []string{"mjw-calc", "mjw-sticker"}
	if !slices.Equal(f.removed, want) || !slices.Equal(f.forgotten, want) {
		t.Fatalf("removed %v, forgot %v; want %v for both", f.removed, f.forgotten, want)
	}
	for _, id := range want {
		for _, p := range []string{f.receipt(id), f.pluginDir(id), f.stateDir(id), f.cacheDir(id)} {
			if exists(p) {
				t.Fatalf("%s survived the removal", p)
			}
		}
	}
	if r := reconcileRetiredMjw(false); r.status != recOK {
		t.Fatalf("after the removal = %+v, want ok", r)
	}
}

func TestRetiredMjwOneFailureDoesNotStopTheRest(t *testing.T) {
	f := newMjwFixture(t)
	f.install(t, "mjw-calc", true)
	f.install(t, "mjw-sticker", true)
	remove := removeRetiredPlugin
	removeRetiredPlugin = func(id string) error {
		if id == "mjw-calc" {
			f.removed = append(f.removed, id)
			return errors.New("blocked")
		}
		return remove(id)
	}
	r := reconcileRetiredMjw(false)
	if r.status != recWarn {
		t.Fatalf("one failure = %+v, want warn", r)
	}
	if !slices.Equal(f.removed, []string{"mjw-calc", "mjw-sticker"}) || !slices.Equal(f.forgotten, []string{"mjw-sticker"}) {
		t.Fatalf("removed %v, forgot %v; want both tried and only the removed one forgotten", f.removed, f.forgotten)
	}
	if exists(f.pluginDir("mjw-sticker")) || exists(f.stateDir("mjw-sticker")) || exists(f.cacheDir("mjw-sticker")) {
		t.Fatal("the widget after the failure was not removed")
	}
	if !exists(f.pluginDir("mjw-calc")) {
		t.Fatal("the widget that failed lost its tree")
	}
}
