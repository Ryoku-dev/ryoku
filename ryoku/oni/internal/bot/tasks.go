package bot

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"ryoku/oni/internal/settings"
	"ryoku/oni/wire"
)

// Bounds of tasks.
const (
	tasksKeep  = 500
	notesKeep  = 50
	titleRunes = 200
)

var taskStatuses = []string{
	wire.BotTaskReady, wire.BotTaskWorking, wire.BotTaskWaiting, wire.BotTaskNeedsYou,
	wire.BotTaskDone, wire.BotTaskBlocked, wire.BotTaskStopped,
}

// tasks reads bot id's tasks, newest first.
func (b *Bots) tasks(id string) []wire.BotTask {
	var list []wire.BotTask
	if err := settings.ReadFile(b.file(id, fileTasks), &list); err != nil || list == nil {
		return []wire.BotTask{}
	}
	slices.SortFunc(list, func(x, y wire.BotTask) int { return cmp.Or(y.Created.Compare(x.Created), strings.Compare(y.ID, x.ID)) })
	return list
}

func (b *Bots) saveTasks(id string, list []wire.BotTask) error {
	if len(list) > tasksKeep {
		// the oldest finished ones go first
		slices.SortStableFunc(list, func(x, y wire.BotTask) int {
			return cmp.Compare(finished(y.Status), finished(x.Status))
		})
		list = list[:tasksKeep]
	}
	if err := settings.WriteFile(b.file(id, fileTasks), list); err != nil {
		return wire.NewError(wire.CodeUnavailable, "Oni could not save the bot's tasks.")
	}
	return nil
}

func finished(status string) int {
	if status == wire.BotTaskDone || status == wire.BotTaskStopped {
		return 1
	}
	return 0
}

// task finds one of bot id's tasks.
func (b *Bots) task(id, tid string) (wire.BotTask, bool) {
	for _, t := range b.tasks(id) {
		if t.ID == tid {
			return t, true
		}
	}
	return wire.BotTask{}, false
}

// newTask adds a task to bot id; the caller holds b.mu.
func (b *Bots) newTask(id string, t wire.BotTask) (wire.BotTask, error) {
	t.Title = oneLine(t.Title, titleRunes)
	if t.Title == "" {
		return wire.BotTask{}, invalid("Give the task a title.")
	}
	if len(t.Brief) > briefBytes || len(t.DoneMeans) > 2000 {
		return wire.BotTask{}, invalid("A task's brief is at most 16 KiB.")
	}
	list := b.tasks(id)
	n := 0
	for _, x := range list {
		var k int
		if _, err := fmt.Sscanf(x.ID, "t-%d", &k); err == nil && k > n {
			n = k
		}
	}
	now := b.now().UTC()
	t.ID = fmt.Sprintf("t-%d", n+1)
	if t.Status == "" {
		t.Status = wire.BotTaskReady
	}
	t.Version, t.Created, t.Updated = 1, now, now
	list = append(list, t)
	if err := b.saveTasks(id, list); err != nil {
		return wire.BotTask{}, err
	}
	return t, nil
}

// editTask changes one of bot id's tasks under fn; the caller holds b.mu.
// A version other than 0 must match the one stored.
func (b *Bots) editTask(id, tid string, version int, fn func(*wire.BotTask) error) (wire.BotTask, error) {
	list := b.tasks(id)
	i := slices.IndexFunc(list, func(t wire.BotTask) bool { return t.ID == tid })
	if i < 0 {
		return wire.BotTask{}, wire.NewError(wire.CodeNotFound, "That bot has no task "+tid+".")
	}
	if version != 0 && list[i].Version != version {
		return wire.BotTask{}, wire.NewError(wire.CodeBusy, fmt.Sprintf("Task %s changed since you read it (version %d now); read it again.", tid, list[i].Version))
	}
	if err := fn(&list[i]); err != nil {
		return wire.BotTask{}, err
	}
	list[i].Version++
	list[i].Updated = b.now().UTC()
	if len(list[i].Notes) > notesKeep {
		list[i].Notes = list[i].Notes[len(list[i].Notes)-notesKeep:]
	}
	if err := b.saveTasks(id, list); err != nil {
		return wire.BotTask{}, err
	}
	return list[i], nil
}

// setTaskLocked changes a task without a version check, for onid's own
// bookkeeping.
func (b *Bots) setTaskLocked(id, tid string, fn func(*wire.BotTask)) {
	if tid == "" {
		return
	}
	if _, err := b.editTask(id, tid, 0, func(t *wire.BotTask) error { fn(t); return nil }); err != nil {
		b.logf("could not update task %s of %s: %v", tid, id, err)
	}
}

func note(t *wire.BotTask, by, text string, at time.Time) {
	if text = strings.TrimSpace(text); text != "" {
		if utf8.RuneCountInString(text) > 2000 {
			text = string([]rune(text)[:2000])
		}
		t.Notes = append(t.Notes, wire.BotNote{Time: at.UTC(), By: by, Text: text})
	}
}

// AddTask is the person giving bot args.ID a task.
func (b *Bots) AddTask(args wire.BotTaskAddArgs) (wire.BotTask, error) {
	b.mu.Lock()
	if _, err := b.load(args.ID); err != nil {
		b.mu.Unlock()
		return wire.BotTask{}, err
	}
	t, err := b.newTask(args.ID, wire.BotTask{Title: args.Title, Brief: args.Brief, DoneMeans: args.DoneMeans, Origin: wire.BotOriginYou})
	b.mu.Unlock()
	if err == nil {
		b.changed(args.ID)
	}
	return t, err
}

// SetTask is the person changing a task.
func (b *Bots) SetTask(args wire.BotTaskSetArgs, by string) (wire.BotTask, error) {
	b.mu.Lock()
	if _, err := b.load(args.ID); err != nil {
		b.mu.Unlock()
		return wire.BotTask{}, err
	}
	t, err := b.editTask(args.ID, args.Task, args.Version, func(t *wire.BotTask) error {
		if args.Status != nil {
			if !slices.Contains(taskStatuses, *args.Status) {
				return invalid("A task is ready, working, waiting, needs-you, done, blocked or stopped.")
			}
			t.Status = *args.Status
			if t.Status != wire.BotTaskWaiting {
				t.Waiting = nil
			}
		}
		if args.Title != nil {
			if t.Title = oneLine(*args.Title, titleRunes); t.Title == "" {
				return invalid("Give the task a title.")
			}
		}
		if args.Brief != nil {
			t.Brief = *args.Brief
		}
		note(t, by, args.Note, b.now())
		return nil
	})
	b.mu.Unlock()
	if err == nil {
		b.changed(args.ID)
	}
	return t, err
}
