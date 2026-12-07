package demo

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"ryoku/oni/wire"
)

// The rest of the bot ops as onid answers them: templates, a bot's memory
// with its changes that can be undone, its skills, its Kura grants, a
// webhook schedule's secret, stopping a run, and dreams. The demo keeps all
// of it in memory.

// memoryLine is one fact of MEMORY.md as onid writes it, "- YYYY-MM-DD fact";
// seed facts start with how many days ago they were learned.
func memoryLine(now time.Time, seed string) string {
	days, fact, ok := strings.Cut(seed, " ")
	n, err := strconv.Atoi(days)
	if !ok || err != nil {
		return "- " + now.Format("2006-01-02") + " " + seed
	}
	return "- " + now.AddDate(0, 0, -n).Format("2006-01-02") + " " + fact
}

// factOf is a memory line's words without its dash and date.
func factOf(line string) string {
	t := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "- "))
	if len(t) >= 11 && t[4] == '-' && t[7] == '-' && t[10] == ' ' {
		if _, err := time.Parse("2006-01-02", t[:10]); err == nil {
			return strings.TrimSpace(t[11:])
		}
	}
	return t
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func hookURL(hook string) string {
	if hook == "" {
		return ""
	}
	return fmt.Sprintf("http://127.0.0.1:%d/hook/%s", wire.BotHookPort, hook)
}

// validEvent checks what starts an event schedule as onid does.
func validEvent(e *wire.BotEvent) error {
	if e == nil {
		return invalid("An event schedule needs what starts it.")
	}
	ons := map[string][]string{
		wire.BotEventWebhook: {""},
		wire.BotEventBattery: {wire.BotOnPlugged, wire.BotOnUnplugged, wire.BotOnLow},
		wire.BotEventNetwork: {wire.BotOnOnline, wire.BotOnOffline},
		wire.BotEventUSB:     {wire.BotOnAdded, wire.BotOnRemoved},
		wire.BotEventSession: {wire.BotOnLocked, wire.BotOnUnlocked, wire.BotOnLogin},
	}
	allowed, ok := ons[e.Source]
	if !ok {
		return invalid("An event schedule listens to a webhook, the battery, the network, USB or the session.")
	}
	if e.Source != wire.BotEventWebhook && !slices.Contains(allowed, e.On) {
		return invalid("Say which change of the %s starts it.", e.Source)
	}
	if e.Source == wire.BotEventWebhook {
		e.On = ""
	}
	return nil
}

// eventSentenceOf says what starts an event schedule.
func eventSentenceOf(e *wire.BotEvent) string {
	if e == nil {
		return ""
	}
	switch e.Source {
	case wire.BotEventWebhook:
		return "When its webhook is called"
	case wire.BotEventBattery:
		if e.On == wire.BotOnLow {
			return fmt.Sprintf("When the battery falls under %d%%", cmp.Or(e.Below, wire.BotLowDefault))
		}
		return "When the charger is " + e.On
	case wire.BotEventNetwork:
		return "When this computer goes " + e.On
	case wire.BotEventUSB:
		return "When a USB device is " + e.On
	case wire.BotEventSession:
		if e.On == wire.BotOnLogin {
			return "When you log in"
		}
		return "When the screen is " + e.On
	}
	return ""
}

// withHook gives a webhook schedule its hook and a secret when it has none;
// the secret is in the answer this once and never kept.
func withHook(s wire.BotSchedule, old *wire.BotSchedule) wire.BotSchedule {
	e := s.When.Event
	if s.When.Kind != wire.BotWhenEvent || e == nil || e.Source != wire.BotEventWebhook {
		return s
	}
	e.Secret = ""
	if old != nil && old.When.Event != nil && old.When.Event.Hook != "" {
		e.Hook, e.SecretHash = old.When.Event.Hook, old.When.Event.SecretHash
	}
	if e.Hook == "" {
		e.Hook = "h-" + randomHex(8)
		e.Secret = randomHex(24)
		e.SecretHash = "sha256:" + randomHex(8)
	}
	e.URL = hookURL(e.Hook)
	return s
}

// botTemplates are the bots the demo offers to start from, in onid's words.
func botTemplates() wire.BotTemplatesResult {
	cronOf := func(title, cron, brief, report string) wire.BotSchedule {
		s := wire.BotSchedule{Title: title, Brief: brief, When: wire.BotWhen{Kind: wire.BotWhenCron, Cron: cron},
			Missed: wire.BotMissedOnce, Overlap: wire.BotOverlapSkip, RunsIn: wire.BotRunsInNew, Report: report}
		s.Sentence = sentenceOf(s.When)
		return s
	}
	tools := func(off ...string) map[string]string {
		out := map[string]string{}
		for _, class := range []string{wire.ClassApps, wire.ClassBrowser, wire.ClassChat, wire.ClassExec, wire.ClassInput, wire.ClassScreenshot} {
			out[class] = wire.BotToolAsk
			if slices.Contains(off, class) {
				out[class] = wire.BotToolOff
			}
		}
		return out
	}
	list := []wire.BotTemplate{
		{ID: "system-caretaker", Name: "System caretaker", Mode: wire.ChatModeReadOnly,
			About: "Looks after this computer every morning: disk space, updates waiting, services that failed. Says nothing when all is well.",
			Tools: tools(wire.ClassApps, wire.ClassInput, wire.ClassScreenshot, wire.ClassBrowser),
			Schedules: []wire.BotSchedule{cronOf("Morning check", "0 9 * * *",
				"Check how full each disk is, whether system updates are waiting, and whether any service failed since yesterday. Report only what needs the person.", wire.BotReportChanged)}},
		{ID: "morning-brief", Name: "Morning brief", Mode: wire.ChatModeAsk,
			About: "Writes a short brief each weekday morning from the sources you give it.",
			Tools: tools(wire.ClassApps, wire.ClassInput, wire.ClassScreenshot),
			Schedules: []wire.BotSchedule{cronOf("Weekday brief", "30 8 * * 1-5",
				"Read the sources in your memory and write today's brief: what is new since yesterday, five points at most, each with its source.", wire.BotReportInbox)},
			Needs: "Tell it the sites or feeds to read, in its memory."},
		{ID: "repo-caretaker", Name: "Repo caretaker", Mode: wire.ChatModeAsk,
			About: "Watches a project: its checks, its open pull requests and what changed. Speaks up only when something needs you.",
			Tools: tools(wire.ClassApps, wire.ClassInput, wire.ClassScreenshot),
			Schedules: []wire.BotSchedule{cronOf("Project watch", "0 9-18 * * 1-5",
				"Look at the project: did its checks fail, did a pull request change, is a branch behind? Report only what changed since your last report.", wire.BotReportChanged)},
			Needs: "Give it the project's folder."},
		{ID: "look-around", Name: "Look around", Mode: wire.ChatModeReadOnly,
			About: "Once a week, looks at what it may read and suggests three things it could do for you.",
			Tools: tools(wire.ClassApps, wire.ClassBrowser, wire.ClassChat, wire.ClassExec, wire.ClassInput, wire.ClassScreenshot),
			Schedules: []wire.BotSchedule{cronOf("Weekly look", "0 10 * * 1",
				"Look at the folders you may read and your memory, and suggest three things you could do for the person.", wire.BotReportInbox)}},
		{ID: "memory-upkeep", Name: "Memory upkeep", Mode: wire.ChatModeReadOnly,
			About: "Tidies a memory each night: merges facts that say the same, drops ones that are no longer true. Every change can be undone.",
			Tools: tools(wire.ClassApps, wire.ClassBrowser, wire.ClassChat, wire.ClassExec, wire.ClassInput, wire.ClassScreenshot),
			Schedules: []wire.BotSchedule{cronOf("Nightly tidy", "30 3 * * *",
				"Read your memory. Forget facts that are duplicates or plainly out of date, and remember merged ones in their place.", wire.BotReportChanged)}},
	}
	for i := range list {
		list[i].Soul = list[i].About + "\n"
	}
	return wire.BotTemplatesResult{Templates: list}
}

// logMemory lists a change of a bot's memory, newest first.
func (d *Daemon) logMemory(bot *demoBot, e wire.BotMemoryLog) {
	e.ID, e.Time = d.id("mem"), d.now()
	e.Undo = e.Raw != "" && (e.Kind == "added" || e.Kind == "forgot" || e.Kind == "restored")
	bot.history = append([]wire.BotMemoryLog{e}, bot.history...)
	bot.rec.Updated = d.now()
}

func memoryResult(bot *demoBot) wire.BotMemoryResult {
	return wire.BotMemoryResult{Memory: bot.memory, History: slices.Clone(bot.history)}
}

// skillsOf keeps a bot's record of the skills it has off in step with its list.
func skillsOf(bot *demoBot) {
	off := []string{}
	for _, s := range bot.skills {
		if !s.Enabled {
			off = append(off, s.Name)
		}
	}
	bot.rec.SkillsOff = off
}

// seedDream is a manager bot with a dream that waits on the person: it
// hired a helper of its own and one it was given, and presents what it
// built.
func (d *Daemon) seedDream(b *botBook, now time.Time) {
	folder := filepath.Join(workHome, "Dreams", "site-in-japanese")
	tools := map[string]string{
		wire.ClassExec: wire.BotToolAllow, wire.ClassBrowser: wire.BotToolAllow, wire.ClassChat: wire.BotToolAsk,
		wire.ClassApps: wire.BotToolOff, wire.ClassInput: wire.BotToolOff, wire.ClassScreenshot: wire.BotToolOff,
	}
	manager := &demoBot{rec: wire.Bot{
		ID: "site-dream", Name: "Site in Japanese", Harness: "omp", Mode: wire.ChatModeAuto, Avatar: "dream", Manager: true,
		Folders: []wire.BotFolder{{Path: folder, Write: true}}, Hidden: []string{}, Tools: tools, Kura: []wire.BotSecret{},
		Notify: wire.BotNotifyAll, Budget: wire.BotBudget{MonthTokens: 3_000_000}, Helpers: []string{"research-desk"},
		ApprovalHours: wire.BotApprovalHours, Home: "chat-bot-site-dream", SkillsOff: []string{},
		Created: now.Add(-3 * 24 * time.Hour), Updated: now.Add(-40 * time.Minute),
	}, soul: "Runs the dream: the Ryoku site, in Japanese, with the same look.\n\nYou are the manager. You hire the helpers the work needs, check what they did, test it, and present it.",
		memory: memoryLine(now, "2 The person wants the kanji headings kept as they are"), monthBase: 820_000}
	translator := &demoBot{rec: wire.Bot{
		ID: "translator", Name: "Translator", Harness: "omp", Mode: wire.ChatModeAuto, Avatar: "notes", HiredBy: "site-dream",
		Folders: []wire.BotFolder{{Path: folder, Write: true}}, Hidden: []string{}, Tools: tools, Kura: []wire.BotSecret{},
		Notify: wire.BotNotifyNone, Helpers: []string{}, ApprovalHours: wire.BotApprovalHours, Home: "chat-bot-translator", SkillsOff: []string{},
		Created: now.Add(-3 * 24 * time.Hour), Updated: now.Add(-3 * time.Hour),
	}, soul: "Translates the site's pages into natural Japanese for the dream it was hired for.", monthBase: 410_000}
	presented := now.Add(-40 * time.Minute)
	manager.tasks = []wire.BotTask{{
		ID: "task-dream", Title: "Site in Japanese", Kind: "dream", Status: wire.BotTaskNeedsYou, Origin: wire.BotOriginDream, Version: 6,
		Brief:   "The Ryoku site, in Japanese, with the same look; every page, the docs too.",
		Created: now.Add(-3 * 24 * time.Hour), Updated: presented,
		Runs: []string{"run-dream"},
		Dream: &wire.BotDream{
			Statement: "The Ryoku site, in Japanese, with the same look; every page, the docs too.",
			Brief:     "Agreed in the interview: Japanese only for now, the kanji headings stay, docs translated after the main pages.",
			Phase:     wire.BotDreamPresenting, Folder: folder, Rounds: 2, Started: now.Add(-3 * 24 * time.Hour),
			Summary: "Built the Japanese site and the docs; ready for you to look at.",
			Hires: []wire.BotHire{
				{Bot: "research-desk", Name: "Research desk", Title: "Terms", Why: "To check how other Japanese Linux sites name the same things.", Hired: now.Add(-70 * time.Hour), Released: &presented},
				{Bot: "translator", Name: "Translator", Title: "Pages and docs", Why: "The pages need a translator who keeps the voice.", New: true, Hired: now.Add(-68 * time.Hour)},
			},
			Presentation: &wire.BotPresentation{
				Title: "ryoku.dev in Japanese", At: presented,
				Body:  "Every page of the site and the docs is in Japanese under /ja, with a switch in the header. The kanji headings are unchanged. Two pages read stiffly to me; they are marked in the notes.",
				Tests: "Built the site and walked every /ja page: no broken link, no English left outside code.",
				Files: []string{filepath.Join(folder, "site", "ja"), filepath.Join(folder, "NOTES.md")},
			},
		},
		Notes: []wire.BotNote{{Time: presented, By: "Site in Japanese", Text: "Presented round 2."}},
	}}
	b.bots = append(b.bots, manager, translator)
	// a presentation parks the dream's run on the person, as onid does
	approval, expires := "b0d7e3a5c9f14b2e8a6c0d4f1b3e5a79", now.Add(23*time.Hour)
	b.runs = append(b.runs, wire.BotRun{ID: "run-dream", Bot: "site-dream", Trigger: wire.BotTriggerDream, Task: "task-dream", Status: wire.BotRunParked,
		Started: now.Add(-3 * time.Hour), Duration: (3*time.Hour - 40*time.Minute).Milliseconds(), Turns: 64, Tokens: 212_000, Chat: "chat-run-dream",
		Approval: approval, Expires: &expires,
		Report: &wire.BotReport{Title: "ryoku.dev in Japanese", Body: "Presented the Japanese site for your answer."}})
	d.pending = append(d.pending, wire.Approval{
		ID: approval, Kind: "bot", Title: "Site in Japanese presents: ryoku.dev in Japanese",
		Subject: "Every page of the site and the docs is in Japanese under /ja, with a switch in the header.", Risk: "normal", Detail: []string{},
		Options: []string{wire.VerdictChoice + "1", wire.VerdictChoice + "2", wire.VerdictDeny}, Choices: []string{"Accept it", "Send notes"},
		Requester: wire.Requester{Bot: "site-dream", Harness: "omp"}, Created: ms(presented), Expires: ms(expires),
	})
	slices.SortStableFunc(b.runs, func(x, y wire.BotRun) int { return y.Started.Compare(x.Started) })
}

func init() {
	quick(wire.OpBotTemplates, func(c *call) (any, error) {
		if _, err := args[wire.Empty](c); err != nil {
			return nil, err
		}
		return botTemplates(), nil
	})
	quick(wire.OpBotMemoryAdd, func(c *call) (any, error) {
		a, err := args[wire.BotMemoryArgs](c)
		if err != nil {
			return nil, err
		}
		bot, err := c.d.bots().live(a.ID)
		if err != nil {
			return nil, err
		}
		fact := strings.Join(strings.Fields(a.Text), " ")
		if fact == "" {
			return nil, invalid("Say the fact to remember.")
		}
		if len([]rune(fact)) > 500 {
			return nil, invalid("A fact is one line of at most 500 characters; longer notes go in memory/<topic>.md.")
		}
		line := "- " + c.d.now().Format("2006-01-02") + " " + fact
		bot.memory = strings.TrimRight(line+"\n"+bot.memory, "\n")
		c.d.logMemory(bot, wire.BotMemoryLog{Kind: "added", By: "you", Line: fact, Raw: line})
		c.d.changedBots(bot.rec.ID)
		return memoryResult(bot), nil
	})
	quick(wire.OpBotMemoryForget, func(c *call) (any, error) {
		a, err := args[wire.BotMemoryArgs](c)
		if err != nil {
			return nil, err
		}
		bot, err := c.d.bots().live(a.ID)
		if err != nil {
			return nil, err
		}
		words := strings.Join(strings.Fields(a.Text), " ")
		if words == "" {
			return nil, invalid("Say the words of the fact to forget.")
		}
		lines := strings.Split(bot.memory, "\n")
		at, holds := -1, []int{}
		for i, l := range lines {
			text := factOf(l)
			if text == "" {
				continue
			}
			if text == words {
				at = i
				break
			}
			if strings.Contains(text, words) {
				holds = append(holds, i)
			}
		}
		if at < 0 {
			switch len(holds) {
			case 0:
				return nil, notFound("No fact in memory holds those words.")
			case 1:
				at = holds[0]
			default:
				return nil, invalid("More than one fact holds those words; give the whole fact.")
			}
		}
		raw := strings.TrimSpace(lines[at])
		bot.memory = strings.Join(slices.Delete(lines, at, at+1), "\n")
		c.d.logMemory(bot, wire.BotMemoryLog{Kind: "forgot", By: "you", Line: factOf(raw), Raw: raw})
		c.d.changedBots(bot.rec.ID)
		return memoryResult(bot), nil
	})
	quick(wire.OpBotMemoryUndo, func(c *call) (any, error) {
		a, err := args[wire.BotMemoryUndoArgs](c)
		if err != nil {
			return nil, err
		}
		bot, err := c.d.bots().live(a.ID)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(bot.history, func(e wire.BotMemoryLog) bool { return e.ID == a.Entry })
		if i < 0 {
			return nil, notFound("There is no such change of the bot's memory.")
		}
		e := bot.history[i]
		if !e.Undo || e.Raw == "" {
			return nil, invalid("That change cannot be undone; edit the memory instead.")
		}
		if e.Undone != nil {
			return nil, wire.NewError(wire.CodeBusy, "That change was already undone.")
		}
		lines := strings.Split(bot.memory, "\n")
		switch e.Kind {
		case "added", "restored":
			at := slices.IndexFunc(lines, func(l string) bool { return strings.TrimSpace(l) == e.Raw })
			if at < 0 {
				at = slices.IndexFunc(lines, func(l string) bool { return factOf(l) == e.Line })
			}
			if at < 0 {
				return nil, notFound("That fact is no longer in memory.")
			}
			lines = slices.Delete(lines, at, at+1)
		case "forgot":
			if !slices.ContainsFunc(lines, func(l string) bool { return strings.TrimSpace(l) == e.Raw }) {
				lines = append([]string{e.Raw}, lines...)
			}
		}
		bot.memory = strings.Trim(strings.Join(lines, "\n"), "\n")
		now := c.d.now()
		bot.history[i].Undone = &now
		c.d.logMemory(bot, wire.BotMemoryLog{Kind: "undone", By: "you", Line: e.Line, Of: e.ID})
		c.d.changedBots(bot.rec.ID)
		return memoryResult(bot), nil
	})
	quick(wire.OpBotSkillList, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		bot, err := c.d.bots().live(a.ID)
		if err != nil {
			return nil, err
		}
		return wire.BotSkillListResult{Skills: append([]wire.BotSkill{}, bot.skills...)}, nil
	})
	quick(wire.OpBotSkillSet, func(c *call) (any, error) {
		a, err := args[wire.BotSkillSetArgs](c)
		if err != nil {
			return nil, err
		}
		bot, err := c.d.bots().live(a.ID)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(bot.skills, func(s wire.BotSkill) bool { return s.Name == a.Name })
		if i < 0 {
			return nil, notFound("%s has no skill %q.", bot.rec.Name, a.Name)
		}
		bot.skills[i].Enabled = a.Enabled
		skillsOf(bot)
		bot.rec.Updated = c.d.now()
		c.d.changedBots(bot.rec.ID)
		return bot.skills[i], nil
	})
	quick(wire.OpBotSkillAdd, func(c *call) (any, error) {
		a, err := args[wire.BotSkillAddArgs](c)
		if err != nil {
			return nil, err
		}
		bot, err := c.d.bots().live(a.ID)
		if err != nil {
			return nil, err
		}
		if !filepath.IsAbs(a.Dir) {
			return nil, invalid("Add a skill from a full path.")
		}
		name := strings.TrimSpace(cmp.Or(a.Name, filepath.Base(a.Dir)))
		if name == "" || name == "/" || name == "." {
			return nil, invalid("A skill needs a name.")
		}
		if slices.ContainsFunc(bot.skills, func(s wire.BotSkill) bool { return s.Name == name }) {
			return nil, invalid("%s already has a skill called %s.", bot.rec.Name, name)
		}
		if len(bot.skills) >= wire.BotSkillsMax {
			return nil, invalid("A bot holds at most %d skills.", wire.BotSkillsMax)
		}
		skill := wire.BotSkill{Name: name, About: "Copied from " + a.Dir + ".", Enabled: true, Bytes: 1_024}
		bot.skills = append(bot.skills, skill)
		skillsOf(bot)
		bot.rec.Updated = c.d.now()
		c.d.changedBots(bot.rec.ID)
		return skill, nil
	})
	quick(wire.OpBotSkillRemove, func(c *call) (any, error) {
		a, err := args[wire.BotSkillRef](c)
		if err != nil {
			return nil, err
		}
		bot, err := c.d.bots().live(a.ID)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(bot.skills, func(s wire.BotSkill) bool { return s.Name == a.Name })
		if i < 0 {
			return nil, notFound("%s has no skill %q.", bot.rec.Name, a.Name)
		}
		bot.skills = slices.Delete(bot.skills, i, i+1)
		skillsOf(bot)
		bot.rec.Updated = c.d.now()
		c.d.changedBots(bot.rec.ID)
		return wire.Empty{}, nil
	})
	quick(wire.OpBotGrants, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		if _, err := c.d.bots().live(a.ID); err != nil {
			return nil, err
		}
		out := wire.BotGrantsResult{Locked: c.d.kura.locked, Grants: []wire.KuraGrant{}}
		for _, g := range c.d.kura.grants {
			if g.Requester == "bot:"+a.ID {
				out.Grants = append(out.Grants, g)
			}
		}
		return out, nil
	})
	quick(wire.OpBotGrantRevoke, func(c *call) (any, error) {
		a, err := args[wire.BotGrantRef](c)
		if err != nil {
			return nil, err
		}
		bot, err := c.d.bots().live(a.ID)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(c.d.kura.grants, func(g wire.KuraGrant) bool { return g.ID == a.Grant && g.Requester == "bot:"+a.ID })
		if i < 0 {
			return nil, notFound("That bot holds no such grant.")
		}
		c.d.kura.grants = slices.Delete(slices.Clone(c.d.kura.grants), i, i+1)
		bot.rec.Updated = c.d.now()
		c.d.changedBots(bot.rec.ID)
		return wire.Empty{}, nil
	})
	kuraOp(wire.OpKuraGrantAdd, func(c *call) (any, error) {
		a, err := args[wire.KuraGrantAddArgs](c)
		if err != nil {
			return nil, err
		}
		d := c.d
		if err := c.open(); err != nil {
			return nil, err
		}
		bot, ok := strings.CutPrefix(a.Requester, "bot:")
		if !ok || bot == "" {
			return nil, invalid("A grant made ahead is for a bot.")
		}
		if _, err := d.bots().live(bot); err != nil {
			return nil, err
		}
		if a.Kind != "http" && a.Kind != "run" {
			return nil, invalid("A grant made ahead is for web requests or a program; a fill is approved for its window.")
		}
		var item *wire.Item
		for i := range d.kura.items {
			if d.kura.items[i].ID == a.Item || d.kura.items[i].Name == a.Item {
				item = &d.kura.items[i].Item
			}
		}
		if item == nil {
			return nil, notFound("Kura holds no item %q.", a.Item)
		}
		var targets []string
		for _, bind := range item.Bindings {
			switch {
			case a.Kind == "http" && bind.Kind == "host":
				targets = append(targets, bind.Host)
			case a.Kind == "run" && bind.Kind == "program":
				targets = append(targets, bind.Program)
			}
		}
		if a.Target != "" {
			if !slices.Contains(targets, a.Target) {
				return nil, invalid("%s is not bound to %s.", item.Name, a.Target)
			}
			targets = []string{a.Target}
		}
		if len(targets) == 0 {
			return nil, invalid("%s has no binding for that use; bind it in Kura first.", item.Name)
		}
		out := wire.KuraGrantsResult{Grants: []wire.KuraGrant{}}
		for _, target := range targets {
			g := wire.KuraGrant{ID: d.id("grant"), Item: item.Name, Kind: a.Kind, Target: target, Scope: "always", Requester: a.Requester, Created: ms(d.now()), Expires: a.Expires}
			d.kura.grants = append(d.kura.grants, g)
			out.Grants = append(out.Grants, g)
		}
		d.note("change", "", "grant added")
		d.changedBots(bot)
		return out, nil
	})
	quick(wire.OpBotScheduleSecret, func(c *call) (any, error) {
		a, err := args[wire.BotScheduleRef](c)
		if err != nil {
			return nil, err
		}
		bot, err := c.d.bots().live(a.ID)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(bot.schedules, func(s wire.BotSchedule) bool { return s.ID == a.Schedule })
		if i < 0 {
			return nil, notFound("That bot has no such schedule.")
		}
		e := bot.schedules[i].When.Event
		if bot.schedules[i].When.Kind != wire.BotWhenEvent || e == nil || e.Source != wire.BotEventWebhook {
			return nil, invalid("Only a webhook schedule has a secret.")
		}
		if e.Hook == "" {
			e.Hook = "h-" + randomHex(8)
		}
		secret := randomHex(24)
		e.SecretHash, e.URL, e.Secret = "sha256:"+randomHex(8), hookURL(e.Hook), ""
		c.d.changedBots(bot.rec.ID)
		return wire.BotHookSecret{URL: hookURL(e.Hook), Header: wire.BotHookHeader, Secret: secret}, nil
	})
	quick(wire.OpBotRunStop, func(c *call) (any, error) {
		a, err := args[wire.BotRunRef](c)
		if err != nil {
			return nil, err
		}
		d, b := c.d, c.d.bots()
		i := slices.IndexFunc(b.runs, func(r wire.BotRun) bool { return r.ID == a.Run && r.Bot == a.ID })
		if i < 0 {
			return nil, notFound("That bot has no such run.")
		}
		r := &b.runs[i]
		if r.Status != wire.BotRunRunning && r.Status != wire.BotRunParked {
			return *r, wire.NewError(wire.CodeBusy, "That run is not going; it ended "+r.Status+".")
		}
		if r.Approval != "" {
			d.pending = slices.DeleteFunc(d.pending, func(p wire.Approval) bool { return p.ID == r.Approval })
		}
		now := d.now()
		r.Status, r.Reason, r.Ended, r.Approval, r.Expires = wire.BotRunStopped, "You stopped it.", now, "", nil
		r.Duration = now.Sub(r.Started).Milliseconds()
		if bot := b.bot(a.ID); bot != nil {
			for j := range bot.tasks {
				t := &bot.tasks[j]
				if t.ID == r.Task && t.Status != wire.BotTaskDone {
					t.Status, t.Version, t.Updated = wire.BotTaskReady, t.Version+1, now
				}
			}
		}
		d.changedBots(a.ID)
		return *r, nil
	})
	quick(wire.OpBotDreamCreate, func(c *call) (any, error) {
		a, err := args[wire.BotDreamCreateArgs](c)
		if err != nil {
			return nil, err
		}
		d, b := c.d, c.d.bots()
		statement := strings.TrimSpace(a.Statement)
		if statement == "" {
			return nil, invalid("Say what you dream of first.")
		}
		if a.MonthTokens < 0 {
			return nil, invalid("A dream's budget is not negative.")
		}
		name := cmp.Or(strings.TrimSpace(a.Name), statement)
		if r := []rune(name); len(r) > 40 {
			name = strings.TrimSpace(string(r[:40]))
		}
		folder := strings.TrimSpace(a.Folder)
		if folder == "" {
			folder = filepath.Join(workHome, "Dreams", slug(name))
		}
		var manager *demoBot
		if a.Bot != "" {
			if manager, err = b.live(a.Bot); err != nil {
				return nil, err
			}
			if manager.rec.HiredBy != "" {
				return nil, invalid("%s was hired for a dream; a hired bot does not run one.", manager.rec.Name)
			}
		} else {
			if manager, err = d.newBot(b, wire.BotCreateArgs{Name: name, Harness: a.Harness, Model: a.Model, Mode: wire.ChatModeAuto, Avatar: "dream",
				Soul: "Runs the dream: " + statement + "\n\nYou are the manager. You hire the helpers the work needs, check what they did, test it, and present it."}); err != nil {
				return nil, err
			}
			manager.rec.Notify = wire.BotNotifyAll
		}
		manager.rec.Manager = true
		if !slices.ContainsFunc(manager.rec.Folders, func(f wire.BotFolder) bool { return f.Path == folder }) {
			manager.rec.Folders = append(manager.rec.Folders, wire.BotFolder{Path: folder, Write: true})
		}
		if a.MonthTokens > 0 {
			manager.rec.Budget.MonthTokens = a.MonthTokens
		}
		now := d.now()
		task := wire.BotTask{ID: d.id("task"), Title: name, Brief: statement, Kind: "dream", Status: wire.BotTaskWorking, Origin: wire.BotOriginDream,
			Version: 1, Created: now, Updated: now,
			Dream: &wire.BotDream{Statement: statement, Phase: wire.BotDreamInterviewing, Folder: folder, Hires: []wire.BotHire{}, Started: now}}
		run := wire.BotRun{ID: d.id("run"), Bot: manager.rec.ID, Trigger: wire.BotTriggerDream, Task: task.ID, Status: wire.BotRunRunning, Started: now, Chat: d.id("chat-run")}
		task.Runs = []string{run.ID}
		manager.tasks = append(manager.tasks, task)
		manager.rec.Updated = now
		b.runs = append([]wire.BotRun{run}, b.runs...)
		d.changedBots(manager.rec.ID)
		return wire.BotDreamResult{Bot: manager.rec, Task: task, Run: run}, nil
	})
	quick(wire.OpBotDreamAnswer, func(c *call) (any, error) {
		a, err := args[wire.BotDreamAnswerArgs](c)
		if err != nil {
			return nil, err
		}
		if a.Verdict != wire.BotDreamAccepted && a.Verdict != wire.BotDreamNotes {
			return nil, invalid("Accept the dream or send notes.")
		}
		d, b := c.d, c.d.bots()
		bot, err := b.live(a.ID)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(bot.tasks, func(t wire.BotTask) bool { return t.ID == a.Task && t.Kind == "dream" && t.Dream != nil })
		if i < 0 {
			return nil, notFound("That bot has no such dream.")
		}
		t := &bot.tasks[i]
		p := t.Dream.Presentation
		if p == nil || p.Verdict != "" || t.Dream.Done != nil {
			return nil, invalid("This dream has nothing waiting for your answer.")
		}
		now := d.now()
		p.Verdict, p.Note = a.Verdict, strings.TrimSpace(a.Note)
		// the presentation's card is answered here, so it leaves the Inbox
		// and the run it parked goes on or ends
		var parked *wire.BotRun
		for i := range b.runs {
			if r := &b.runs[i]; r.Bot == bot.rec.ID && r.Task == t.ID && r.Status == wire.BotRunParked {
				parked = r
				d.pending = slices.DeleteFunc(d.pending, func(p wire.Approval) bool { return p.ID == r.Approval })
				r.Approval, r.Expires = "", nil
			}
		}
		if a.Verdict == wire.BotDreamAccepted {
			if parked != nil {
				parked.Status, parked.Ended = wire.BotRunDone, now
			}
			t.Dream.Phase, t.Dream.Done, t.Status = wire.BotDreamDone, &now, wire.BotTaskDone
			t.Notes = append(t.Notes, wire.BotNote{Time: now, By: "you", Text: "Accepted " + p.Title})
			for h := range t.Dream.Hires {
				if t.Dream.Hires[h].Released == nil {
					t.Dream.Hires[h].Released = &now
				}
			}
		} else {
			t.Dream.Phase, t.Status = wire.BotDreamBuilding, wire.BotTaskWorking
			t.Dream.Rounds++
			t.Notes = append(t.Notes, wire.BotNote{Time: now, By: "you", Text: strings.TrimSpace("Sent notes. " + p.Note)})
			if parked != nil {
				parked.Status = wire.BotRunRunning
				d.finishRun(parked.ID)
				t.Version++
				t.Updated = now
				d.changedBots(bot.rec.ID)
				return *t, nil
			}
			run := wire.BotRun{ID: d.id("run"), Bot: bot.rec.ID, Trigger: wire.BotTriggerDream, Task: t.ID, Status: wire.BotRunRunning, Started: now, Chat: d.id("chat-run")}
			t.Runs = append(t.Runs, run.ID)
			b.runs = append([]wire.BotRun{run}, b.runs...)
			d.finishRun(run.ID)
		}
		t.Version++
		t.Updated = now
		d.changedBots(bot.rec.ID)
		return *t, nil
	})
	quick(wire.OpBotDreamResume, func(c *call) (any, error) {
		a, err := args[wire.BotTaskRef](c)
		if err != nil {
			return nil, err
		}
		d, b := c.d, c.d.bots()
		bot, err := b.live(a.ID)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(bot.tasks, func(t wire.BotTask) bool { return t.ID == a.Task && t.Kind == "dream" && t.Dream != nil })
		if i < 0 {
			return nil, notFound("That bot has no such dream.")
		}
		t := &bot.tasks[i]
		if t.Dream.Done != nil {
			return nil, invalid("This dream is done.")
		}
		if bot.rec.Paused {
			return nil, wire.NewError(wire.CodeBusy, bot.rec.Name+" is paused; resume it first.")
		}
		if slices.ContainsFunc(b.runs, func(r wire.BotRun) bool {
			return r.Bot == bot.rec.ID && r.Task == t.ID && (r.Status == wire.BotRunRunning || r.Status == wire.BotRunParked)
		}) {
			return nil, wire.NewError(wire.CodeBusy, "The dream's run is still going.")
		}
		now := d.now()
		run := wire.BotRun{ID: d.id("run"), Bot: bot.rec.ID, Trigger: wire.BotTriggerDream, Task: t.ID, Status: wire.BotRunRunning, Started: now, Chat: d.id("chat-run")}
		t.Runs = append(t.Runs, run.ID)
		t.Status, t.Version, t.Updated = wire.BotTaskWorking, t.Version+1, now
		b.runs = append([]wire.BotRun{run}, b.runs...)
		d.finishRun(run.ID)
		d.changedBots(bot.rec.ID)
		return run, nil
	})
}

// botSpend is this month's tokens of a bot by schedule and by task, from
// its runs this month; month is the whole, which also counts what the bot
// used before the runs the demo lists.
func (d *Daemon) botSpend(b *botBook, bot *demoBot, month int64) wire.BotSpend {
	now := d.now()
	spend := wire.BotSpend{
		Month: now.Format("2006-01"), Tokens: month, Cap: bot.rec.Budget.MonthTokens, WarnPercent: bot.rec.Budget.WarnPercent,
		Schedules: []wire.BotNamedSpend{}, Tasks: []wire.BotNamedSpend{},
	}
	if spend.WarnPercent == 0 {
		spend.WarnPercent = wire.BotWarnPercent
	}
	add := func(list *[]wire.BotNamedSpend, id, name string, tokens int64) {
		if id == "" {
			return
		}
		i := slices.IndexFunc(*list, func(n wire.BotNamedSpend) bool { return n.ID == id })
		if i < 0 {
			*list = append(*list, wire.BotNamedSpend{ID: id, Name: name})
			i = len(*list) - 1
		}
		(*list)[i].Tokens += tokens
		(*list)[i].Runs++
	}
	y, m, _ := now.Date()
	for _, r := range b.runs {
		if ry, rm, _ := r.Started.Date(); r.Bot != bot.rec.ID || ry != y || rm != m {
			continue
		}
		for _, s := range bot.schedules {
			if s.ID == r.Schedule {
				add(&spend.Schedules, s.ID, s.Title, r.Tokens)
			}
		}
		for _, t := range bot.tasks {
			if t.ID == r.Task {
				add(&spend.Tasks, t.ID, t.Title, r.Tokens)
			}
		}
	}
	most := func(x, y wire.BotNamedSpend) int { return int(y.Tokens - x.Tokens) }
	slices.SortStableFunc(spend.Schedules, most)
	slices.SortStableFunc(spend.Tasks, most)
	return spend
}

// botSteps are what a bot lacks to work, most blocking first, at most
// three: the person sees one line and the one action that gives it.
func (d *Daemon) botSteps(b *botBook, bot *demoBot, detail wire.BotDetail) []wire.BotStep {
	steps := []wire.BotStep{}
	add := func(kind, subject, line, action string) {
		steps = append(steps, wire.BotStep{Key: kind + ":" + subject, Kind: kind, Line: line, Action: action, Subject: subject})
	}
	rec := bot.rec
	if rec.Paused {
		add(wire.BotStepPaused, "", "It is paused: its schedules do not start runs.", "Resume")
	}
	if rec.Harness == "" {
		add(wire.BotStepHarness, "", "It has no harness to work with.", "Choose a harness")
	}
	if spend := detail.Spend; spend.Cap > 0 && spend.Tokens >= spend.Cap {
		add(wire.BotStepBudget, "", "It used this month's tokens and waits for the next month.", "Raise the cap")
	}
	if len(rec.Folders) == 0 {
		add(wire.BotStepFolder, "", "It has no folder to work in.", "Add a folder")
	}
	for _, secret := range rec.Kura {
		granted := slices.ContainsFunc(d.kura.grants, func(g wire.KuraGrant) bool {
			return g.Requester == "bot:"+rec.ID && g.Item == secret.Item
		})
		if !granted {
			add(wire.BotStepKura, secret.Item, secret.Item+" asks you each time it is used.", "Allow it")
		}
	}
	if !slices.ContainsFunc(bot.schedules, func(s wire.BotSchedule) bool { return s.Enabled }) {
		add(wire.BotStepSchedule, "", "Nothing starts it on its own.", "Add a schedule")
	}
	if !slices.ContainsFunc(b.runs, func(r wire.BotRun) bool { return r.Bot == rec.ID }) {
		add(wire.BotStepFirst, "", "It has not run yet.", "Run it now")
	}
	return steps[:min(len(steps), 3)]
}

func init() {
	quick(wire.OpBotTaskClear, func(c *call) (any, error) {
		a, err := args[wire.IDArgs](c)
		if err != nil {
			return nil, err
		}
		bot, err := c.d.bots().live(a.ID)
		if err != nil {
			return nil, err
		}
		before := len(bot.tasks)
		bot.tasks = slices.DeleteFunc(slices.Clone(bot.tasks), func(t wire.BotTask) bool {
			return t.Status == wire.BotTaskDone || t.Status == wire.BotTaskStopped
		})
		removed := before - len(bot.tasks)
		if removed > 0 {
			c.d.changedBots(a.ID)
		}
		return wire.BotTaskClearResult{Removed: removed}, nil
	})
}

// validBotSettings checks a full replace of what every bot shares.
func validBotSettings(s wire.BotSettings) error {
	switch {
	case s.MaxRunning < 1 || s.MaxRunning > wire.BotMaxRunningMax:
		return invalid("Bots work 1 to %d runs at once.", wire.BotMaxRunningMax)
	case s.KeepDays < 0 || s.KeepDays > wire.BotKeepDaysMax:
		return invalid("Ended runs are kept 1 to %d days, or by count.", wire.BotKeepDaysMax)
	case len(s.Hidden) > wire.BotHiddenMax:
		return invalid("At most %d paths are hidden from every bot.", wire.BotHiddenMax)
	case s.Defaults.Mode != "read-only" && s.Defaults.Mode != "ask" && s.Defaults.Mode != "auto":
		return invalid("A new bot's unattended runs are read-only, ask or auto.")
	case s.Defaults.Notify != wire.BotNotifyAll && s.Defaults.Notify != wire.BotNotifyNeeds && s.Defaults.Notify != wire.BotNotifyNone:
		return invalid("A new bot notifies all, needs or none.")
	case s.Defaults.MonthTokens < 0:
		return invalid("A new bot's monthly tokens are 0 for no limit, or more.")
	case s.Defaults.WarnPercent < 1 || s.Defaults.WarnPercent > 100:
		return invalid("A new bot's budget warns at 1 to 100 percent.")
	case s.Defaults.ApprovalHours < 1 || s.Defaults.ApprovalHours > 168:
		return invalid("A new bot's questions wait 1 to 168 hours.")
	}
	for _, path := range s.Hidden {
		if !strings.HasPrefix(path, "~/") && !filepath.IsAbs(path) {
			return invalid("A hidden path starts with ~/ or /: %s", path)
		}
	}
	return nil
}

func init() {
	quick(wire.OpBotSettings, func(c *call) (any, error) {
		if _, err := args[wire.Empty](c); err != nil {
			return nil, err
		}
		s := c.d.bots().settings
		s.Hidden = slices.Clone(s.Hidden)
		return s, nil
	})
	quick(wire.OpBotSettingsSet, func(c *call) (any, error) {
		a, err := args[wire.BotSettings](c)
		if err != nil {
			return nil, err
		}
		if a.Hidden == nil {
			a.Hidden = []string{}
		}
		if err := validBotSettings(a); err != nil {
			return nil, err
		}
		d, b := c.d, c.d.bots()
		if a.Paused && !b.settings.Paused {
			// pausing every bot stops the runs going and the ones queued
			now := d.now()
			for i := range b.runs {
				r := &b.runs[i]
				if r.Status == wire.BotRunRunning || r.Status == wire.BotRunQueued {
					r.Status, r.Reason, r.Ended = wire.BotRunStopped, "You paused every bot.", now
					r.Duration = now.Sub(r.Started).Milliseconds()
				}
			}
		}
		a.Hidden = slices.Clone(a.Hidden)
		b.settings = a
		d.changedBots("")
		return a, nil
	})
}
