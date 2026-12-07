package doctor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"ryoku-cli/internal/sys"

	i18n "ryoku-i18n"
)

// ---- reconciler: Oni's new layout ------------------------------------------------

// Oni became onid and the ryoni CLI. The desktop's ask history moved out of
// shell.json into Oni's private state, oni.screenAssistant lost its reader,
// the request log must stay private, harness hooks and skills installed by the
// retired ryoku-oni still call it, and a checkout deploy left its binaries in
// ~/.local/bin where nothing replaces them any more. Every step looks before
// it acts, so a converged box costs a few stats and one read of shell.json.

// The ask history limits onid's logbook reads; entries past them are dropped
// rather than shown to it.
const (
	oniHistoryLen   = 20
	oniHistoryBytes = 2000
	// oniRefreshLimit bounds `ryoni harness refresh`, which may first have to
	// start onid through the shell.
	oniRefreshLimit = 30 * time.Second
	// Oni's integration files are small; a bigger one is not Oni's to judge.
	oniIntegrationMax = 1 << 20
)

// oniRetiredBinaries are what the retired ryoku-oni deploy put in
// ~/.local/bin; onid, ryoni, onid-pointer and onid-keyboard replace them.
var oniRetiredBinaries = []string{"ryoku-oni", "ryoku-oni-pointer", "ryoku-oni-keyboard"}

// oniLegacyCalls are the ways an integration written by ryoku-oni names its
// CLI: the skill's command examples and the prompt hook entry. This
// release's files name ryoni, and its skill folder keeps the ryoku-oni name,
// which neither marker matches.
var oniLegacyCalls = [][]byte{[]byte("`ryoku-oni "), []byte(`"ryoku-oni harness-hook`)}

// oniLayoutFindings gathers what each step did, so the doctor reports the
// whole move as one finding.
type oniLayoutFindings struct {
	fixed, would, failed, warned []string
}

func (f *oniLayoutFindings) result() recResult {
	switch {
	case len(f.failed) > 0:
		return failRes("%s", strings.Join(append(append(f.failed, f.warned...), f.fixed...), "; "))
	case len(f.warned) > 0:
		return warnRes("%s", strings.Join(append(f.warned, append(f.fixed, f.would...)...), "; ")).
			withFix(i18n.T("fix or delete %s; the shell re-seeds a missing one"), oniShellPath())
	case len(f.would) > 0:
		return wouldRes("%s", strings.Join(f.would, "; ")).
			withFix(i18n.T("ryoku doctor moves Oni onto its new layout"))
	case len(f.fixed) > 0:
		return fixedRes("%s", strings.Join(f.fixed, "; "))
	}
	return okRes(i18n.T("Oni already uses its new layout"))
}

func oniShellPath() string { return filepath.Join(sys.ConfigHome(), "ryoku", "shell.json") }

func oniStateDir() string {
	return filepath.Join(sys.Xdg("XDG_STATE_HOME", ".local/state"), "ryoku", "oni")
}

func reconcileOniLayout(checkOnly bool) recResult {
	var f oniLayoutFindings
	oni := oniLayoutSettings(checkOnly, &f)
	oniLayoutModes(checkOnly, &f)
	oniLayoutIntegrations(checkOnly, oni, &f)
	oniLayoutResidue(checkOnly, &f)
	return f.result()
}

// oniLayoutSettings moves oni.history into history.json and drops
// the retired oni.screenAssistant and oni.voiceCommand, under the lock the
// shell daemon takes for shell.json.
// It returns the oni object as it stands afterwards, nil when there is none.
func oniLayoutSettings(checkOnly bool, f *oniLayoutFindings) map[string]json.RawMessage {
	path := oniShellPath()
	if !checkOnly {
		if _, err := os.Stat(path); err == nil {
			unlock, err := lockShellSettings(path)
			if err != nil {
				f.failed = append(f.failed, i18n.Tf("could not lock %s: %v", path, err))
				return nil
			}
			defer unlock()
		}
	}
	top, exists, err := readRawStore(path)
	if err != nil {
		f.warned = append(f.warned, i18n.Tf("shell.json does not parse (%v), so Oni's settings stay as they are", err))
		return nil
	}
	if !exists {
		return nil
	}
	var oni map[string]json.RawMessage
	if raw, ok := top["oni"]; !ok || json.Unmarshal(raw, &oni) != nil || oni == nil {
		return nil
	}
	rawHistory, hasHistory := oni["history"]
	_, hasScreen := oni["screenAssistant"]
	_, hasVoice := oni["voiceCommand"]
	if !hasHistory && !hasScreen && !hasVoice {
		return oni
	}
	historyPath := filepath.Join(oniStateDir(), "history.json")
	if checkOnly {
		if hasHistory {
			f.would = append(f.would, i18n.Tf("the Oni ask history in shell.json moves to %s", historyPath))
		}
		if hasScreen {
			f.would = append(f.would, i18n.T("the retired oni.screenAssistant setting is dropped"))
		}
		if hasVoice {
			f.would = append(f.would, i18n.T("the retired oni.voiceCommand setting is dropped"))
		}
		return oni
	}
	var done []string
	if hasHistory {
		moved, err := writeOniHistory(historyPath, oniHistoryEntries(rawHistory))
		if err != nil {
			f.failed = append(f.failed, i18n.Tf("could not move the Oni ask history to %s: %v", historyPath, err))
			return oni
		}
		if moved {
			done = append(done, i18n.Tf("moved the Oni ask history to %s", historyPath))
		} else {
			done = append(done, i18n.T("dropped the Oni ask history from shell.json"))
		}
		delete(oni, "history")
	}
	if hasScreen {
		delete(oni, "screenAssistant")
		done = append(done, i18n.T("dropped the retired oni.screenAssistant setting"))
	}
	if hasVoice {
		delete(oni, "voiceCommand")
		done = append(done, i18n.T("dropped the retired oni.voiceCommand setting"))
	}
	b, err := json.Marshal(oni)
	if err == nil {
		top["oni"] = b
		err = persistShellSettings(path, top)
	}
	if err != nil {
		f.failed = append(f.failed, i18n.Tf("could not write %s: %v", path, err))
		return oni
	}
	f.fixed = append(f.fixed, done...)
	return oni
}

// oniHistoryEntries reads the history the bar kept, newest first, the way
// onid's logbook keeps it: valid UTF-8, trimmed, cut to its byte limit, no
// repeats, at most its length.
func oniHistoryEntries(raw json.RawMessage) []string {
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		return nil
	}
	out := []string{}
	for _, item := range items {
		var s string
		if json.Unmarshal(item, &s) != nil {
			continue
		}
		s = cutOniHistory(strings.TrimSpace(strings.ToValidUTF8(s, "")))
		if s == "" || containsString(out, s) {
			continue
		}
		out = append(out, s)
		if len(out) == oniHistoryLen {
			break
		}
	}
	return out
}

func cutOniHistory(s string) string {
	n := oniHistoryBytes
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// writeOniHistory creates history.json, never over one onid already wrote:
// the finished temporary file is hard-linked into place, which fails when
// the name exists. It reports whether it wrote.
func writeOniHistory(path string, list []string) (bool, error) {
	if len(list) == 0 {
		return false, nil
	}
	if _, err := os.Lstat(path); err == nil {
		return false, nil
	}
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return false, err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return false, err
	}
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return false, err
	}
	tmp, err := os.CreateTemp(dir, ".history.json.tmp-*")
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(append(b, '\n'))
	if err == nil {
		err = tmp.Chmod(0o600)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return false, err
	}
	if err := os.Link(tmp.Name(), path); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// lockShellSettings takes the flock the shell daemon and onid take before
// they rewrite shell.json, so neither loses a write to this one.
func lockShellSettings(path string) (func(), error) {
	file, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR|syscall.O_CLOEXEC, 0o600)
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		file.Close()
		return nil, err
	}
	return func() {
		_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
		_ = file.Close()
	}, nil
}

// persistShellSettings writes shell.json the way the shell daemon does: the
// same indent, shell.json.tmp beside it, then a rename, keeping its mode.
func persistShellSettings(path string, top map[string]json.RawMessage) error {
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	b, err := json.MarshalIndent(top, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), mode); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// oniLayoutModes tightens Oni's state folder and request log, which older
// releases created with the default umask.
func oniLayoutModes(checkOnly bool, f *oniLayoutFindings) {
	dir := oniStateDir()
	tighten := func(path string, want fs.FileMode, isDir bool) {
		info, err := os.Lstat(path)
		if err != nil || info.IsDir() != isDir || (!isDir && !info.Mode().IsRegular()) {
			return
		}
		if info.Mode().Perm()&^want == 0 {
			return
		}
		if checkOnly {
			f.would = append(f.would, i18n.Tf("%s is readable by others and becomes private", path))
			return
		}
		if err := os.Chmod(path, info.Mode().Perm()&want); err != nil {
			f.failed = append(f.failed, i18n.Tf("could not make %s private: %v", path, err))
			return
		}
		f.fixed = append(f.fixed, i18n.Tf("made %s private", path))
	}
	tighten(dir, 0o700, true)
	tighten(filepath.Join(dir, "requests.jsonl"), 0o600, false)
}

// oniLayoutIntegrations asks onid to rewrite harness hooks and skills that
// still call ryoku-oni. Only onid knows each harness's files in full, so
// the doctor looks only far enough to know a refresh is due, and leaves a
// refused refresh to the user.
func oniLayoutIntegrations(checkOnly bool, oni map[string]json.RawMessage, f *oniLayoutFindings) {
	if oni == nil {
		return
	}
	ryoni, err := exec.LookPath("ryoni")
	if err != nil {
		return
	}
	var on bool
	if json.Unmarshal(oni["on"], &on) != nil || !on {
		// The old hooks read oni.on themselves and stay silent; onid can only
		// refresh them once Oni is on.
		return
	}
	var records []oniHarnessRecord
	if json.Unmarshal(oni["harnesses"], &records) != nil {
		return
	}
	stale := false
	home := sys.Home()
	for _, rec := range records {
		if rec.callsRetiredCLI(home) {
			stale = true
			break
		}
	}
	if !stale {
		return
	}
	if checkOnly {
		f.would = append(f.would, i18n.T("installed harness integrations still call ryoku-oni and are refreshed to call ryoni"))
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), oniRefreshLimit)
	defer cancel()
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, ryoni, "harness", "refresh")
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		reason := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(stderr.String()), "ryoni:"))
		if ctx.Err() != nil {
			reason = i18n.T("it did not finish within 30 seconds")
		} else if reason == "" {
			reason = err.Error()
		}
		f.failed = append(f.failed, i18n.Tf("could not refresh the harness integrations so they call ryoni: %s", reason))
		return
	}
	f.fixed = append(f.fixed, i18n.T("refreshed the harness integrations so they call ryoni"))
}

// oniHarnessRecord holds the fields of an oni.harnesses record that place
// its integration files.
type oniHarnessRecord struct {
	ID       string `json:"id"`
	Driver   string `json:"driver"`
	SkillDir string `json:"skillDir"`
	HookFile string `json:"hookFile"`
}

// driver is the record's driver; records written before drivers existed
// take it from the seeded id.
func (r oniHarnessRecord) driver() string {
	if r.Driver != "" {
		return r.Driver
	}
	switch r.ID {
	case "claude", "codex", "omp", "pi", "hermes":
		return r.ID
	}
	return "generic"
}

// callsRetiredCLI reports whether an integration file Oni installed for
// this harness still names ryoku-oni. Skill, hook and plugin files count
// only with Oni's receipt beside them, so a copy the user made is not
// mistaken for Oni's; the prompt hook lives as an entry in the harness's
// own settings, which has no receipt.
func (r oniHarnessRecord) callsRetiredCLI(home string) bool {
	var owned, entries []string
	if r.SkillDir != "" {
		owned = append(owned, filepath.Join(home, r.SkillDir, "ryoku-oni", "SKILL.md"))
	}
	if r.HookFile != "" {
		owned = append(owned, filepath.Join(home, r.HookFile))
	}
	switch r.driver() {
	case "claude":
		dir := r.agentDir(home, ".claude/skills", "CLAUDE_CONFIG_DIR")
		owned = append(owned, filepath.Join(dir, "skills", "ryoku-oni", "SKILL.md"))
		entries = append(entries, filepath.Join(dir, "settings.json"))
	case "codex":
		dir := filepath.Join(home, ".codex")
		if env := strings.TrimSpace(os.Getenv("CODEX_HOME")); env != "" {
			dir = env
		}
		owned = append(owned, filepath.Join(dir, "ryoku-oni", "skill", "SKILL.md"))
		entries = append(entries, filepath.Join(dir, "hooks.json"))
	case "hermes":
		dir := filepath.Join(r.agentDir(home, ".hermes/skills", "HERMES_HOME"), "plugins", "ryoku-oni")
		owned = append(owned, filepath.Join(dir, "skill", "SKILL.md"), filepath.Join(dir, "__init__.py"))
	}
	for _, path := range owned {
		if _, err := os.Lstat(path + ".ryoku-receipt"); err == nil && namesRetiredCLI(path) {
			return true
		}
	}
	for _, path := range entries {
		if namesRetiredCLI(path) {
			return true
		}
	}
	return false
}

// agentDir follows the harness's own folder: the record's skill folder's
// parent, or the harness's environment override, or its default.
func (r oniHarnessRecord) agentDir(home, defaultSkillDir, envVar string) string {
	if r.SkillDir == "" || r.SkillDir == defaultSkillDir {
		if dir := strings.TrimSpace(os.Getenv(envVar)); dir != "" {
			return dir
		}
		return filepath.Join(home, filepath.Dir(defaultSkillDir))
	}
	return filepath.Join(home, filepath.Dir(r.SkillDir))
}

func namesRetiredCLI(path string) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > oniIntegrationMax {
		return false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	for _, call := range oniLegacyCalls {
		if bytes.Contains(b, call) {
			return true
		}
	}
	return false
}

// oniLayoutResidue removes the retired ryoku-oni binaries a checkout deploy
// left in ~/.local/bin, where they would outlive every update.
func oniLayoutResidue(checkOnly bool, f *oniLayoutFindings) {
	bin := filepath.Join(sys.Home(), ".local", "bin")
	for _, name := range oniRetiredBinaries {
		path := filepath.Join(bin, name)
		info, err := os.Lstat(path)
		if err != nil || info.IsDir() {
			continue
		}
		if checkOnly {
			f.would = append(f.would, i18n.Tf("the retired %s is removed", path))
			continue
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			f.failed = append(f.failed, i18n.Tf("could not remove the retired %s: %v", path, err))
			continue
		}
		f.fixed = append(f.fixed, i18n.Tf("removed the retired %s", path))
	}
}
