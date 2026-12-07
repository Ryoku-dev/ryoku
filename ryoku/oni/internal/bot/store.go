package bot

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"ryoku/oni/internal/approve"
	"ryoku/oni/internal/harness"
	"ryoku/oni/internal/paths"
	"ryoku/oni/internal/settings"
	"ryoku/oni/wire"
)

// A bot's folder, under the bots folder in Oni's data folder:
//
//	bot.json        the record (Oni's; edits by hand are replaced)
//	SOUL.md         personality; its first paragraph says what it is for
//	MEMORY.md       one dated fact per line, newest first
//	memory/         longer notes the bot keeps
//	skills/         <name>/SKILL.md, loaded into its preamble
//	tasks.json      its tasks
//	schedules.json  its schedules
//	history.json    every change of MEMORY.md
//	runs/<id>/      run.json and report.md of each run; runs/ledger.json
//	work/           its read-write home inside its Shield
//
// A deleted bot moves to .trash/<id>@<unix ms> and is removed once its undo
// window has passed, the next time the store is used.
const (
	fileBot       = "bot.json"
	fileSoul      = "SOUL.md"
	fileMemory    = "MEMORY.md"
	fileTasks     = "tasks.json"
	fileSchedules = "schedules.json"
	fileHistory   = "history.json"
	fileLedger    = "ledger.json"
	fileRun       = "run.json"
	fileReport    = "report.md"
	fileInbox     = "inbox.json"
	dirMemory     = "memory"
	dirSkills     = "skills"
	dirRuns       = "runs"
	dirWork       = "work"
	dirTrash      = ".trash"
)

// UndoWindow is how long a deleted bot can be restored.
const UndoWindow = 10 * time.Minute

// Limits of the text a bot keeps.
const (
	nameRunes   = 80
	soulBytes   = 64 << 10
	memoryBytes = 64 << 10
	factRunes   = 500
	historyKeep = 200
)

// DefaultDir is where bots live.
func DefaultDir() string { return filepath.Join(paths.Data(), "bots") }

func (b *Bots) dir(id string) string     { return filepath.Join(b.root, id) }
func (b *Bots) work(id string) string    { return filepath.Join(b.root, id, dirWork) }
func (b *Bots) file(id, f string) string { return filepath.Join(b.root, id, f) }

// validID is a bot's slug: lower-case letters, digits and dashes.
func validID(id string) bool {
	if id == "" || len(id) > 40 || id[0] == '-' || id[0] == '.' {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}

// slug turns a name into a bot id no other bot has, deleted ones included.
func (b *Bots) slug(name string) string {
	var sb strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			sb.WriteRune(r)
			dash = false
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == ' ' || r == '-' || r == '_' || r == '.':
			if !dash && sb.Len() > 0 {
				sb.WriteByte('-')
				dash = true
			}
		}
		if sb.Len() >= 32 {
			break
		}
	}
	base := strings.Trim(sb.String(), "-")
	if base == "" {
		base = "bot"
	}
	id := base
	for n := 2; b.taken(id); n++ {
		id = base + "-" + itoa(n)
	}
	return id
}

func (b *Bots) taken(id string) bool {
	if _, err := os.Lstat(b.dir(id)); err == nil {
		return true
	}
	return b.trashed(id) != ""
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var d []byte
	for n > 0 {
		d = append([]byte{byte('0' + n%10)}, d...)
		n /= 10
	}
	return string(d)
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// load reads bot id's record.
func (b *Bots) load(id string) (wire.Bot, error) {
	if !validID(id) {
		return wire.Bot{}, wire.NewError(wire.CodeNotFound, "There is no bot with that name.")
	}
	var rec wire.Bot
	if err := settings.ReadFile(b.file(id, fileBot), &rec); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return wire.Bot{}, wire.NewError(wire.CodeNotFound, "There is no bot with that name.")
		}
		return wire.Bot{}, wire.NewError(wire.CodeUnavailable, "Oni could not read the bot "+id+".")
	}
	rec.ID = id
	normalize(&rec)
	return rec, nil
}

// save writes bot rec's record.
func (b *Bots) save(rec wire.Bot) error {
	if err := settings.WriteFile(b.file(rec.ID, fileBot), rec); err != nil {
		return wire.NewError(wire.CodeUnavailable, "Oni could not save the bot "+rec.ID+".")
	}
	return nil
}

// ids lists the live bots.
func (b *Bots) ids() []string {
	entries, err := os.ReadDir(b.root)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && validID(e.Name()) {
			if _, err := os.Stat(b.file(e.Name(), fileBot)); err == nil {
				out = append(out, e.Name())
			}
		}
	}
	return out
}

// normalize fills the defaults a record read from disk may lack.
func normalize(rec *wire.Bot) {
	if rec.Mode == "" {
		rec.Mode = wire.ChatModeAsk
	}
	if rec.Notify == "" {
		rec.Notify = wire.BotNotifyNeeds
	}
	if rec.ApprovalHours <= 0 {
		rec.ApprovalHours = wire.BotApprovalHours
	}
	if rec.Running == 0 {
		rec.Running = 1
	}
	if rec.Budget.WarnPercent == 0 {
		rec.Budget.WarnPercent = wire.BotWarnPercent
	}
	if rec.Tools == nil {
		rec.Tools = map[string]string{}
	}
	for _, c := range approve.Classes {
		if rec.Tools[c] == "" {
			rec.Tools[c] = wire.BotToolAsk
		}
	}
	if rec.Folders == nil {
		rec.Folders = []wire.BotFolder{}
	}
	if rec.Hidden == nil {
		rec.Hidden = []string{}
	}
	if rec.Kura == nil {
		rec.Kura = []wire.BotSecret{}
	}
	if rec.Helpers == nil {
		rec.Helpers = []string{}
	}
	if rec.SkillsOff == nil {
		rec.SkillsOff = []string{}
	}
}

// check refuses a record Oni would not run: every rule of a bot's Shield
// profile, its tools, its Kura items, its helpers and its limits.
func (b *Bots) check(rec *wire.Bot) error {
	rec.Name = strings.Join(strings.Fields(rec.Name), " ")
	if rec.Name == "" || utf8.RuneCountInString(rec.Name) > nameRunes {
		return invalid("A bot's name is one line of at most 80 characters.")
	}
	if strings.TrimSpace(rec.Harness) == "" {
		return invalid("Choose the harness the bot runs on.")
	}
	if _, err := harness.Lookup(rec.Harness); err != nil {
		return harness.AsWire(err)
	}
	switch rec.Mode {
	case wire.ChatModeReadOnly, wire.ChatModeAsk, wire.ChatModeAuto:
	default:
		return invalid("A bot's mode is read-only, ask or auto.")
	}
	switch rec.Notify {
	case wire.BotNotifyAll, wire.BotNotifyNeeds, wire.BotNotifyNone:
	default:
		return invalid("A bot notifies all, needs or none.")
	}
	if rec.ApprovalHours < 1 || rec.ApprovalHours > 24*7 {
		return invalid("A question waits between one hour and a week.")
	}
	if b := rec.Budget; b.MonthTokens < 0 || b.TaskTurns < 0 || b.TaskTurns > 200 || b.TaskMinutes < 0 || b.TaskMinutes > 1440 {
		return invalid("A bot's limits are at most 200 turns and 1440 minutes a task, and none is negative.")
	}
	if w := rec.Budget.WarnPercent; w < 1 || w > 100 {
		return invalid("A bot is told of its spend at 1 to 100 percent of its month.")
	}
	if rec.Running < 1 || rec.Running > wire.BotRunningMax {
		return invalid(fmt.Sprintf("A bot works 1 to %d tasks at once.", wire.BotRunningMax))
	}
	if err := b.checkFolders(rec); err != nil {
		return err
	}
	for class, mode := range rec.Tools {
		if !slices.Contains(approve.Classes, class) {
			return invalid("Oni does not know the tool class " + class + ".")
		}
		if mode != wire.BotToolAsk && mode != wire.BotToolAllow && mode != wire.BotToolOff {
			return invalid("A tool class asks, is allowed or is off.")
		}
	}
	if len(rec.Kura) > wire.BotKuraMax {
		return invalid("A bot may use at most 32 Kura items.")
	}
	for i, k := range rec.Kura {
		k.Item = strings.TrimSpace(k.Item)
		if k.Item == "" || strings.ContainsAny(k.Item, "\r\n") || utf8.RuneCountInString(k.Item) > 200 {
			return invalid("Name each Kura item the bot may use.")
		}
		if k.Kind != "http" && k.Kind != "run" && k.Kind != "fill" {
			return invalid("A Kura item is used for http, run or fill.")
		}
		rec.Kura[i] = k
	}
	q, err := checkQuiet(rec.Quiet)
	if err != nil {
		return err
	}
	rec.Quiet = q
	if len(rec.Helpers) > wire.BotHelpersMax {
		return invalid("A bot has at most 16 helpers.")
	}
	for _, h := range rec.Helpers {
		if h == rec.ID {
			return invalid("A bot cannot be its own helper.")
		}
		if _, err := b.load(h); err != nil {
			return invalid("There is no bot called " + h + " to help.")
		}
	}
	return nil
}

// checkFolders keeps a bot's reach: at most 16 folders it may change and
// 64 hidden paths, each absolute; never the whole disk, the home folder,
// Oni's own folders or a bot's folder.
func (b *Bots) checkFolders(rec *wire.Bot) error {
	home, _ := os.UserHomeDir()
	home = filepath.Clean(home)
	forbidden := []string{b.root, paths.Config(), paths.State(), paths.KuraDir(), paths.ChatFolders()}
	seen := map[string]bool{}
	writable := 0
	for i, f := range rec.Folders {
		p, err := absolute(f.Path, home)
		if err != nil {
			return err
		}
		if p == "/" || p == home {
			return invalid("A bot cannot be given the whole disk or your whole home folder; choose the folders it needs.")
		}
		for _, no := range forbidden {
			if within(p, no) || within(no, p) {
				return invalid(p + " holds Oni's own files or a bot's, which a bot cannot be given.")
			}
		}
		if seen[p] {
			return invalid(p + " is listed twice.")
		}
		seen[p] = true
		if f.Write {
			writable++
		}
		rec.Folders[i].Path = p
	}
	if writable > wire.BotWritableMax {
		return invalid("A bot may change at most 16 folders.")
	}
	if len(rec.Hidden) > wire.BotHiddenMax {
		return invalid("A bot hides at most 64 paths.")
	}
	for i, h := range rec.Hidden {
		p, err := absolute(h, home)
		if err != nil {
			return err
		}
		if p == "/" {
			return invalid("A bot cannot hide the whole disk.")
		}
		rec.Hidden[i] = p
	}
	return nil
}

// absolute reads "~/" as the home folder and refuses anything else that is
// not an absolute path.
func absolute(p, home string) (string, error) {
	if rest, ok := strings.CutPrefix(p, "~/"); ok && home != "" {
		p = filepath.Join(home, rest)
	}
	if !filepath.IsAbs(p) {
		return "", invalid(p + " is not a full path.")
	}
	return filepath.Clean(p), nil
}

// within reports whether path is dir or lies inside it.
func within(path, dir string) bool {
	return path == dir || strings.HasPrefix(path, strings.TrimSuffix(dir, "/")+"/")
}

func invalid(msg string) error { return wire.NewError(wire.CodeInvalid, msg) }

// readText reads one of a bot's text files; a missing one is empty.
func readText(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}

func writeText(path, text string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return wire.NewError(wire.CodeUnavailable, "Oni could not write "+filepath.Base(path)+".")
	}
	tmp := path + ".tmp-" + randomHex(4)
	if err := os.WriteFile(tmp, []byte(text), 0o600); err != nil {
		return wire.NewError(wire.CodeUnavailable, "Oni could not write "+filepath.Base(path)+".")
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return wire.NewError(wire.CodeUnavailable, "Oni could not write "+filepath.Base(path)+".")
	}
	return nil
}

// about is the first paragraph of a soul that is not a heading.
func about(soul string) string {
	for _, para := range strings.Split(strings.ReplaceAll(soul, "\r\n", "\n"), "\n\n") {
		t := strings.TrimSpace(para)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		return oneLine(t, 200)
	}
	return ""
}

func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > n {
		s = string([]rune(s)[:n-1]) + "…"
	}
	return s
}

// trashed is the trash folder of deleted bot id, or "".
func (b *Bots) trashed(id string) string {
	entries, err := os.ReadDir(filepath.Join(b.root, dirTrash))
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if name, _, ok := strings.Cut(e.Name(), "@"); ok && name == id {
			return filepath.Join(b.root, dirTrash, e.Name())
		}
	}
	return ""
}

// deletedAt reads when a trash folder was made from its name.
func deletedAt(dir string) (time.Time, bool) {
	_, stamp, ok := strings.Cut(filepath.Base(dir), "@")
	if !ok {
		return time.Time{}, false
	}
	var ms int64
	for _, r := range stamp {
		if r < '0' || r > '9' {
			return time.Time{}, false
		}
		ms = ms*10 + int64(r-'0')
	}
	return time.UnixMilli(ms), true
}

// purge removes the deleted bots whose undo window has passed.
func (b *Bots) purge(now time.Time) {
	entries, err := os.ReadDir(filepath.Join(b.root, dirTrash))
	if err != nil {
		return
	}
	for _, e := range entries {
		dir := filepath.Join(b.root, dirTrash, e.Name())
		if at, ok := deletedAt(dir); !ok || now.Sub(at) >= UndoWindow {
			_ = os.RemoveAll(dir)
			if id, _, ok := strings.Cut(e.Name(), "@"); ok && validID(id) && !b.taken(id) {
				b.o.Forgotten(id)
			}
		}
	}
}

// copyTree copies the regular files and folders under src into dst,
// leaving out what skip names (by its path under src); it reports what it
// left out.
func copyTree(src, dst string, skip func(rel string, info os.FileInfo) bool, transform func(rel string, data []byte) []byte) ([]string, error) {
	var skipped []string
	err := filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		if rel == "." {
			return os.MkdirAll(dst, 0o700)
		}
		if skip != nil && skip(rel, info) {
			skipped = append(skipped, rel)
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		target := filepath.Join(dst, rel)
		switch {
		case info.IsDir():
			return os.MkdirAll(target, 0o700)
		case info.Mode().IsRegular():
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if transform != nil {
				data = transform(rel, data)
			}
			return os.WriteFile(target, data, 0o600)
		}
		skipped = append(skipped, rel)
		return nil
	})
	return skipped, err
}
