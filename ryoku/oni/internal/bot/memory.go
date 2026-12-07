package bot

import (
	"slices"
	"strings"
	"time"

	"ryoku/oni/internal/redact"
	"ryoku/oni/internal/settings"
	"ryoku/oni/wire"
)

// MEMORY.md is the person's and the bot's: one dated fact per line, newest
// first. The bot changes it through `bot remember` and `bot forget`; a run
// that writes the file itself (a harness the person runs without the
// Shield can) is held to the same rules when its turn ends: a line it
// added is listed as its change, a line it took out is put back, and a
// line that looks like a secret is taken out. Every change but the
// person's own rewrite of the whole file is listed and can be undone once.

// Who changed memory.
const (
	byBot = "bot"
	byYou = "you"
	byOni = "oni"
)

// Kinds of memory change.
const (
	memAdded    = "added"
	memForgot   = "forgot"
	memEdited   = "edited"
	memRestored = "restored"
	memUndone   = "undone"
)

// history is bot id's memory changes, newest first.
func (b *Bots) history(id string) []wire.BotMemoryLog {
	list := b.historyFile(id)
	slices.Reverse(list)
	return list
}

// historyFile is the history as stored, oldest first.
func (b *Bots) historyFile(id string) []wire.BotMemoryLog {
	var list []wire.BotMemoryLog
	if err := settings.ReadFile(b.file(id, fileHistory), &list); err != nil || list == nil {
		return []wire.BotMemoryLog{}
	}
	return list
}

func (b *Bots) saveHistory(id string, list []wire.BotMemoryLog) {
	if len(list) > historyKeep {
		list = list[len(list)-historyKeep:]
	}
	if err := settings.WriteFile(b.file(id, fileHistory), list); err != nil {
		b.logf("could not save the memory history of %s: %v", id, err)
	}
}

// logMemory records one memory change; the caller holds b.mu.
func (b *Bots) logMemory(id string, e wire.BotMemoryLog) wire.BotMemoryLog {
	e.ID = "m-" + randomHex(5)
	e.Time = b.now().UTC()
	e.Undo = e.Raw != "" && e.Kind != memEdited && e.Kind != memUndone
	b.saveHistory(id, append(b.historyFile(id), e))
	return e
}

// writeMemoryLocked writes bot id's memory and tells its live runs, so a
// run is never held to a change that was not its own; the caller holds
// b.mu.
func (b *Bots) writeMemoryLocked(id, text string) error {
	if err := writeText(b.file(id, fileMemory), text); err != nil {
		return err
	}
	for _, l := range b.live {
		if l.file.Bot == id {
			l.memory = text
		}
	}
	return nil
}

// memoryResult is bot id's memory as the ops answer it.
func (b *Bots) memoryResult(id string) wire.BotMemoryResult {
	return wire.BotMemoryResult{Memory: readText(b.file(id, fileMemory)), History: b.history(id)}
}

// remember puts one dated fact at the top of bot id's memory. A fact that
// looks like it holds a secret is refused: memory never keeps one.
func (b *Bots) remember(id, run, fact, by string) error {
	fact = strings.Join(strings.Fields(fact), " ")
	if fact == "" {
		return invalid("Say the fact to remember.")
	}
	if len([]rune(fact)) > factRunes {
		return invalid("A fact is one line of at most 500 characters; longer notes go in memory/<topic>.md.")
	}
	if redact.Text(fact) != fact {
		return wire.NewError(wire.CodeDenied, "That looks like it holds a secret, and memory never keeps one.")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	mem := readText(b.file(id, fileMemory))
	line := "- " + b.now().Format("2006-01-02") + " " + fact
	next := line + "\n" + mem
	if len(next) > memoryBytes {
		return wire.NewError(wire.CodeTooLarge, "MEMORY.md is full; forget an old fact first.")
	}
	if err := b.writeMemoryLocked(id, next); err != nil {
		return err
	}
	b.logMemory(id, wire.BotMemoryLog{Kind: memAdded, By: by, Line: fact, Raw: line, Run: run})
	return nil
}

// forget removes the fact whose words are words: the line that is exactly
// them (after its date) or the only line that holds them.
func (b *Bots) forget(id, run, words, by string) error {
	words = strings.Join(strings.Fields(words), " ")
	if words == "" {
		return invalid("Say the words of the fact to forget.")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	lines := strings.Split(readText(b.file(id, fileMemory)), "\n")
	exact, holds := -1, []int{}
	for i, l := range lines {
		text := factText(l)
		if text == "" {
			continue
		}
		if text == words {
			exact = i
			break
		}
		if strings.Contains(text, words) {
			holds = append(holds, i)
		}
	}
	at := exact
	if at < 0 {
		switch len(holds) {
		case 0:
			return wire.NewError(wire.CodeNotFound, "No fact in memory holds those words.")
		case 1:
			at = holds[0]
		default:
			return invalid("More than one fact holds those words; give the whole fact.")
		}
	}
	raw := strings.TrimSpace(lines[at])
	lines = slices.Delete(lines, at, at+1)
	if err := b.writeMemoryLocked(id, strings.Join(lines, "\n")); err != nil {
		return err
	}
	b.logMemory(id, wire.BotMemoryLog{Kind: memForgot, By: by, Line: factText(raw), Raw: raw, Run: run})
	return nil
}

// MemoryAdd is the person remembering a fact for bot args.ID.
func (b *Bots) MemoryAdd(args wire.BotMemoryArgs) (wire.BotMemoryResult, error) {
	if _, err := b.load(args.ID); err != nil {
		return wire.BotMemoryResult{}, err
	}
	if err := b.remember(args.ID, "", args.Text, byYou); err != nil {
		return wire.BotMemoryResult{}, err
	}
	b.changed(args.ID)
	return b.memoryResult(args.ID), nil
}

// MemoryForget is the person removing a fact of bot args.ID.
func (b *Bots) MemoryForget(args wire.BotMemoryArgs) (wire.BotMemoryResult, error) {
	if _, err := b.load(args.ID); err != nil {
		return wire.BotMemoryResult{}, err
	}
	if err := b.forget(args.ID, "", args.Text, byYou); err != nil {
		return wire.BotMemoryResult{}, err
	}
	b.changed(args.ID)
	return b.memoryResult(args.ID), nil
}

// MemoryUndo undoes one listed change of bot args.ID's memory: a line
// added (or put back) comes out, a line taken out goes back at the top.
// Each change is undone once; the undoing is listed too.
func (b *Bots) MemoryUndo(args wire.BotMemoryUndoArgs) (wire.BotMemoryResult, error) {
	if _, err := b.load(args.ID); err != nil {
		return wire.BotMemoryResult{}, err
	}
	b.mu.Lock()
	list := b.historyFile(args.ID)
	i := slices.IndexFunc(list, func(e wire.BotMemoryLog) bool { return e.ID == args.Entry })
	if i < 0 {
		b.mu.Unlock()
		return wire.BotMemoryResult{}, wire.NewError(wire.CodeNotFound, "There is no such change of the bot's memory.")
	}
	e := list[i]
	if !e.Undo || e.Raw == "" {
		b.mu.Unlock()
		return wire.BotMemoryResult{}, invalid("That change cannot be undone; edit the memory instead.")
	}
	if e.Undone != nil {
		b.mu.Unlock()
		return wire.BotMemoryResult{}, wire.NewError(wire.CodeBusy, "That change was already undone.")
	}
	lines := strings.Split(readText(b.file(args.ID, fileMemory)), "\n")
	switch e.Kind {
	case memAdded, memRestored:
		at := slices.IndexFunc(lines, func(l string) bool { return strings.TrimSpace(l) == e.Raw })
		if at < 0 {
			at = slices.IndexFunc(lines, func(l string) bool { return factText(l) == e.Line })
		}
		if at < 0 {
			b.mu.Unlock()
			return wire.BotMemoryResult{}, wire.NewError(wire.CodeNotFound, "That fact is no longer in memory.")
		}
		lines = slices.Delete(lines, at, at+1)
	case memForgot:
		if !slices.ContainsFunc(lines, func(l string) bool { return strings.TrimSpace(l) == e.Raw }) {
			lines = append([]string{e.Raw}, lines...)
		}
	default:
		b.mu.Unlock()
		return wire.BotMemoryResult{}, invalid("That change cannot be undone; edit the memory instead.")
	}
	text := strings.Join(lines, "\n")
	if len(text) > memoryBytes {
		b.mu.Unlock()
		return wire.BotMemoryResult{}, wire.NewError(wire.CodeTooLarge, "MEMORY.md is full; forget an old fact first.")
	}
	if err := b.writeMemoryLocked(args.ID, text); err != nil {
		b.mu.Unlock()
		return wire.BotMemoryResult{}, err
	}
	now := b.now().UTC()
	list[i].Undone = &now
	b.saveHistory(args.ID, list)
	b.logMemory(args.ID, wire.BotMemoryLog{Kind: memUndone, By: byYou, Line: e.Line, Of: e.ID})
	b.mu.Unlock()
	b.changed(args.ID)
	return b.memoryResult(args.ID), nil
}

// reconcileMemoryLocked holds live run l to the memory rules when its turn
// ends: what the run wrote into MEMORY.md itself is listed as its change,
// a line it took out without `bot forget` is put back, and a line that
// looks like a secret comes out. The caller holds b.mu.
func (b *Bots) reconcileMemoryLocked(l *live) {
	id := l.file.Bot
	cur := readText(b.file(id, fileMemory))
	if cur == l.memory {
		return
	}
	had := memoryLines(l.memory)
	var keep []string
	changed := false
	for _, line := range strings.Split(cur, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || slices.Contains(had, t) {
			keep = append(keep, line)
			continue
		}
		if redact.Text(t) != t {
			changed = true
			b.logMemory(id, wire.BotMemoryLog{Kind: memForgot, By: byOni, Line: "A line that looked like it held a secret", Run: l.file.ID})
			continue
		}
		keep = append(keep, line)
		b.logMemory(id, wire.BotMemoryLog{Kind: memAdded, By: byBot, Line: factText(t), Raw: t, Run: l.file.ID})
	}
	now := memoryLines(strings.Join(keep, "\n"))
	var back []string
	for _, t := range had {
		if !slices.Contains(now, t) {
			back = append(back, t)
			b.logMemory(id, wire.BotMemoryLog{Kind: memRestored, By: byOni, Line: factText(t), Raw: t, Run: l.file.ID})
		}
	}
	if len(back) > 0 {
		keep = append(back, keep...)
		changed = true
	}
	text := strings.Join(keep, "\n")
	if !changed {
		l.memory = cur
		for _, o := range b.live {
			if o.file.Bot == id {
				o.memory = cur
			}
		}
		return
	}
	if err := b.writeMemoryLocked(id, text); err != nil {
		b.logf("could not put back the memory of %s: %v", id, err)
	}
}

// memoryLines are the non-empty lines of a memory, trimmed.
func memoryLines(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// factText is a memory line without its list mark and date.
func factText(line string) string {
	t := strings.TrimSpace(line)
	t = strings.TrimSpace(strings.TrimPrefix(t, "- "))
	if len(t) >= 11 && t[4] == '-' && t[7] == '-' && t[10] == ' ' {
		if _, err := time.Parse("2006-01-02", t[:10]); err == nil {
			t = strings.TrimSpace(t[11:])
		}
	}
	return t
}
