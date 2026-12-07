package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"ryoku/oni/wire"
)

const (
	botUsage         = "bot list | show | new | set | pause | resume | copy | delete | restore | export | import | start | runs | run | stop | tasks | clear | give | schedules | schedule | inbox | accept | dismiss | templates | settings | memory | skills | skill | grants | grant | dreams, or from a bot's run: report | ask | task | remember | forget | propose | handoff | dream | hire | release | present"
	botNewUsage      = "bot new <name> [--template=ID] [--harness=ID] [--model=M] [--mode=read-only|ask|auto] [--soul=-|TEXT]"
	botMemUsage      = "bot memory add <bot> -- <fact> | memory forget <bot> -- <words> | memory undo <bot> <change>"
	botSkillUsage    = "bot skills <bot> | skill add <bot> <folder> [--name=N] | skill on|off|remove <bot> <name>"
	botGrantUsage    = "bot grants <bot> | grant revoke <bot> <grant>"
	botSettingsUsage = "bot settings | settings set < changes.json"
	botDreamUsage    = "bot dreams new [--bot=ID] [--name=N] [--folder=F] [--harness=H] [--model=M] [--month-tokens=N] -- <statement> | dreams accept|resume <bot> <task> | dreams notes <bot> <task> [-- notes]"
	botStartUsage    = "bot start <bot> [--schedule=ID] [-- text|-]"
	botRunsUsage     = "bot runs [bot] [--status=S] [--limit=N]"
	botSchedUsage    = "bot schedule add|set <bot> < schedule.json | schedule remove <bot> <id> | schedule secret <bot> <id> | schedule preview <cron>"
)

// botAgentVerbs reach onid's agent side: a bot's own run uses them.
var botAgentVerbs = []string{"report", "ask", "task", "remember", "forget", "propose", "handoff", "dream", "hire", "release", "present"}

// maxBotText bounds what a bot verb reads from standard input.
const maxBotText = 64 << 10

// botVerb drives bots. The person's verbs go to the admin side; a bot's
// own run uses the agent verbs from inside its Shield.
func botVerb(c *cli, args []string) error {
	if len(args) == 0 {
		return usagef(botUsage, "Name a bot verb.")
	}
	verb, rest := args[0], args[1:]
	if slices.Contains(botAgentVerbs, verb) {
		words, text, err := botText(c, rest)
		if err != nil {
			return err
		}
		return show[wire.BotAgentResult](c, wire.SideAgent, wire.OpBotAgent, wire.BotAgentArgs{Verb: verb, Args: words, Text: text})
	}
	admin := func(op string, a any) error { return show[json.RawMessage](c, wire.SideAdmin, op, a) }
	one := func(usage string) (string, error) {
		if len(rest) != 1 {
			return "", usagef(usage, "Name one bot.")
		}
		return rest[0], nil
	}
	switch verb {
	case "list":
		if err := noArgs(rest, "bot list"); err != nil {
			return err
		}
		return admin(wire.OpBotList, wire.Empty{})
	case "settings":
		switch {
		case len(rest) == 0:
			return admin(wire.OpBotSettings, wire.Empty{})
		case len(rest) == 1 && rest[0] == "set":
			return setBotSettings(c, func(s *wire.BotSettings) error { return readBotJSON(c, s) })
		}
		return usagef(botSettingsUsage, "Say settings, or settings set with the changes on stdin.")
	case "pause", "resume":
		if len(rest) == 1 && rest[0] == "--all" {
			return setBotSettings(c, func(s *wire.BotSettings) error {
				s.Paused = verb == "pause"
				return nil
			})
		}
		id, err := one("bot " + verb + " <bot> | --all")
		if err != nil {
			return err
		}
		op := map[string]string{"pause": wire.OpBotPause, "resume": wire.OpBotResume}[verb]
		return admin(op, wire.IDArgs{ID: id})
	case "show", "delete", "restore", "tasks", "clear":
		id, err := one("bot " + verb + " <bot>")
		if err != nil {
			return err
		}
		op := map[string]string{"show": wire.OpBotGet,
			"delete": wire.OpBotDelete, "restore": wire.OpBotRestore, "tasks": wire.OpBotTaskList, "clear": wire.OpBotTaskClear}[verb]
		return admin(op, wire.IDArgs{ID: id})
	case "new":
		var a wire.BotCreateArgs
		words, err := workFlags(rest, botNewUsage, map[string]*string{"--harness": &a.Harness, "--model": &a.Model, "--mode": &a.Mode, "--soul": &a.Soul, "--template": &a.Template}, nil)
		if err != nil {
			return err
		}
		if len(words) == 0 && a.Template == "" {
			return usagef(botNewUsage, "Name the bot, or start from a template.")
		}
		a.Name = strings.Join(words, " ")
		if a.Soul == "-" {
			if a.Soul, err = readBotInput(c); err != nil {
				return err
			}
		}
		return admin(wire.OpBotCreate, a)
	case "set":
		id, err := one("bot set <bot> < changes.json")
		if err != nil {
			return err
		}
		var a wire.BotUpdateArgs
		if err := readBotJSON(c, &a); err != nil {
			return err
		}
		a.ID = id
		return admin(wire.OpBotUpdate, a)
	case "copy":
		var a wire.BotDuplicateArgs
		words, err := workFlags(rest, "bot copy <bot> [--name=NAME]", map[string]*string{"--name": &a.Name}, nil)
		if err != nil {
			return err
		}
		if len(words) != 1 {
			return usagef("bot copy <bot> [--name=NAME]", "Name one bot.")
		}
		a.ID = words[0]
		return admin(wire.OpBotDuplicate, a)
	case "export":
		if len(rest) != 2 {
			return usagef("bot export <bot> <new folder>", "Name the bot and a new folder.")
		}
		dir, err := filepath.Abs(rest[1])
		if err != nil {
			return err
		}
		return admin(wire.OpBotExport, wire.BotExportArgs{ID: rest[0], Dir: dir})
	case "import":
		var a wire.BotImportArgs
		words, err := workFlags(rest, "bot import <folder> [--name=NAME]", map[string]*string{"--name": &a.Name}, nil)
		if err != nil {
			return err
		}
		if len(words) != 1 {
			return usagef("bot import <folder> [--name=NAME]", "Name one folder.")
		}
		if a.Dir, err = filepath.Abs(words[0]); err != nil {
			return err
		}
		return admin(wire.OpBotImport, a)
	case "start":
		var a wire.BotRunArgs
		words, text, err := botText(c, rest)
		if err != nil {
			return err
		}
		if words, err = workFlags(words, botStartUsage, map[string]*string{"--schedule": &a.Schedule}, nil); err != nil {
			return err
		}
		if len(words) != 1 {
			return usagef(botStartUsage, "Name one bot.")
		}
		a.ID, a.Text = words[0], text
		return admin(wire.OpBotRun, a)
	case "runs":
		var a wire.BotRunsArgs
		var limit string
		words, err := workFlags(rest, botRunsUsage, map[string]*string{"--status": &a.Status, "--limit": &limit}, nil)
		if err != nil {
			return err
		}
		if limit != "" {
			if a.Limit, err = strconv.Atoi(limit); err != nil || a.Limit < 1 {
				return usagef(botRunsUsage, "--limit is a number of 1 or more.")
			}
		}
		if len(words) > 1 {
			return usagef(botRunsUsage, "Name at most one bot.")
		}
		if len(words) == 1 {
			a.ID = words[0]
		}
		return admin(wire.OpBotRuns, a)
	case "run", "stop":
		if len(rest) != 2 {
			return usagef("bot "+verb+" <bot> <run>", "Name the bot and the run.")
		}
		op := wire.OpBotRunGet
		if verb == "stop" {
			op = wire.OpBotRunStop
		}
		return admin(op, wire.BotRunRef{ID: rest[0], Run: rest[1]})
	case "give":
		var a wire.BotTaskAddArgs
		words, text, err := botText(c, rest)
		if err != nil {
			return err
		}
		if words, err = workFlags(words, "bot give <bot> --title=T [--done-means=D] [-- brief]", map[string]*string{"--title": &a.Title, "--done-means": &a.DoneMeans}, nil); err != nil {
			return err
		}
		if len(words) != 1 {
			return usagef("bot give <bot> --title=T [--done-means=D] [-- brief]", "Name one bot.")
		}
		a.ID, a.Brief = words[0], text
		return admin(wire.OpBotTaskAdd, a)
	case "schedules":
		if len(rest) > 1 {
			return usagef("bot schedules [bot]", "Name at most one bot.")
		}
		a := wire.BotScheduleListArgs{}
		if len(rest) == 1 {
			a.ID = rest[0]
		}
		return admin(wire.OpBotScheduleList, a)
	case "schedule":
		return botSchedule(c, rest, admin)
	case "inbox":
		if err := noArgs(rest, "bot inbox"); err != nil {
			return err
		}
		return admin(wire.OpBotInbox, wire.Empty{})
	case "accept", "dismiss":
		if len(rest) != 1 {
			return usagef("bot "+verb+" <card>", "Name one card.")
		}
		op := wire.OpBotProposalAccept
		if verb == "dismiss" {
			op = wire.OpBotInboxDismiss
		}
		return admin(op, wire.IDArgs{ID: rest[0]})
	case "templates":
		if err := noArgs(rest, "bot templates"); err != nil {
			return err
		}
		return admin(wire.OpBotTemplates, wire.Empty{})
	case "memory":
		return botMemory(c, rest, admin)
	case "skills":
		id, err := one("bot skills <bot>")
		if err != nil {
			return err
		}
		return admin(wire.OpBotSkillList, wire.IDArgs{ID: id})
	case "skill":
		return botSkill(rest, admin)
	case "grants":
		id, err := one("bot grants <bot>")
		if err != nil {
			return err
		}
		return admin(wire.OpBotGrants, wire.IDArgs{ID: id})
	case "grant":
		if len(rest) != 3 || rest[0] != "revoke" {
			return usagef(botGrantUsage, "Revoke one grant of one bot.")
		}
		return admin(wire.OpBotGrantRevoke, wire.BotGrantRef{ID: rest[1], Grant: rest[2]})
	case "dreams":
		return botDreams(c, rest, admin)
	}
	return usagef(botUsage, "%q is not a bot verb.", verb)
}

// botMemory is the person changing a bot's memory one fact at a time, or
// undoing one listed change.
func botMemory(c *cli, rest []string, admin func(string, any) error) error {
	if len(rest) == 0 {
		return usagef(botMemUsage, "Name a memory verb.")
	}
	sub, rest := rest[0], rest[1:]
	if sub == "undo" {
		if len(rest) != 2 {
			return usagef(botMemUsage, "Name the bot and the change.")
		}
		return admin(wire.OpBotMemoryUndo, wire.BotMemoryUndoArgs{ID: rest[0], Entry: rest[1]})
	}
	words, text, err := botText(c, rest)
	if err != nil {
		return err
	}
	if len(words) != 1 || strings.TrimSpace(text) == "" {
		return usagef(botMemUsage, "Name one bot and give the fact after --.")
	}
	switch sub {
	case "add":
		return admin(wire.OpBotMemoryAdd, wire.BotMemoryArgs{ID: words[0], Text: text})
	case "forget":
		return admin(wire.OpBotMemoryForget, wire.BotMemoryArgs{ID: words[0], Text: text})
	}
	return usagef(botMemUsage, "%q is not a memory verb.", sub)
}

// botSkill adds, switches and removes a bot's skills.
func botSkill(rest []string, admin func(string, any) error) error {
	if len(rest) == 0 {
		return usagef(botSkillUsage, "Name a skill verb.")
	}
	switch rest[0] {
	case "add":
		var a wire.BotSkillAddArgs
		words, err := workFlags(rest[1:], botSkillUsage, map[string]*string{"--name": &a.Name}, nil)
		if err != nil {
			return err
		}
		if len(words) != 2 {
			return usagef(botSkillUsage, "Name the bot and the skill's folder.")
		}
		if a.Dir, err = filepath.Abs(words[1]); err != nil {
			return err
		}
		a.ID = words[0]
		return admin(wire.OpBotSkillAdd, a)
	case "on", "off":
		if len(rest) != 3 {
			return usagef(botSkillUsage, "Name the bot and the skill.")
		}
		return admin(wire.OpBotSkillSet, wire.BotSkillSetArgs{ID: rest[1], Name: rest[2], Enabled: rest[0] == "on"})
	case "remove":
		if len(rest) != 3 {
			return usagef(botSkillUsage, "Name the bot and the skill.")
		}
		return admin(wire.OpBotSkillRemove, wire.BotSkillRef{ID: rest[1], Name: rest[2]})
	}
	return usagef(botSkillUsage, "%q is not a skill verb.", rest[0])
}

// botDreams starts a dream and answers or resumes one.
func botDreams(c *cli, rest []string, admin func(string, any) error) error {
	if len(rest) == 0 {
		return usagef(botDreamUsage, "Name a dreams verb.")
	}
	sub := rest[0]
	words, text, err := botText(c, rest[1:])
	if err != nil {
		return err
	}
	switch sub {
	case "new":
		var a wire.BotDreamCreateArgs
		var tokens string
		words, err := workFlags(words, botDreamUsage, map[string]*string{"--bot": &a.Bot, "--name": &a.Name, "--folder": &a.Folder,
			"--harness": &a.Harness, "--model": &a.Model, "--month-tokens": &tokens}, nil)
		if err != nil {
			return err
		}
		if len(words) != 0 || strings.TrimSpace(text) == "" {
			return usagef(botDreamUsage, "Say the dream after --.")
		}
		if tokens != "" {
			if a.MonthTokens, err = strconv.ParseInt(tokens, 10, 64); err != nil || a.MonthTokens < 0 {
				return usagef(botDreamUsage, "--month-tokens is a number of 0 or more.")
			}
		}
		if a.Folder != "" {
			if a.Folder, err = filepath.Abs(a.Folder); err != nil {
				return err
			}
		}
		a.Statement = text
		return admin(wire.OpBotDreamCreate, a)
	case "accept", "notes":
		if len(words) != 2 {
			return usagef(botDreamUsage, "Name the bot and the dream's task.")
		}
		verdict := wire.BotDreamAccepted
		if sub == "notes" {
			verdict = wire.BotDreamNotes
		}
		return admin(wire.OpBotDreamAnswer, wire.BotDreamAnswerArgs{ID: words[0], Task: words[1], Verdict: verdict, Note: text})
	case "resume":
		if len(words) != 2 {
			return usagef(botDreamUsage, "Name the bot and the dream's task.")
		}
		return admin(wire.OpBotDreamResume, wire.BotTaskRef{ID: words[0], Task: words[1]})
	}
	return usagef(botDreamUsage, "%q is not a dreams verb.", sub)
}

func botSchedule(c *cli, rest []string, admin func(string, any) error) error {
	if len(rest) == 0 {
		return usagef(botSchedUsage, "Name a schedule verb.")
	}
	switch rest[0] {
	case "add", "set":
		if len(rest) != 2 {
			return usagef(botSchedUsage, "Name one bot.")
		}
		var s wire.BotSchedule
		if err := readBotJSON(c, &s); err != nil {
			return err
		}
		op := wire.OpBotScheduleCreate
		if rest[0] == "set" {
			op = wire.OpBotScheduleUpdate
		}
		return admin(op, wire.BotSchedulePutArgs{ID: rest[1], Schedule: s})
	case "remove", "secret":
		if len(rest) != 3 {
			return usagef(botSchedUsage, "Name the bot and the schedule.")
		}
		if rest[0] == "secret" {
			return admin(wire.OpBotScheduleSecret, wire.BotScheduleRef{ID: rest[1], Schedule: rest[2]})
		}
		return admin(wire.OpBotScheduleDelete, wire.BotScheduleRef{ID: rest[1], Schedule: rest[2]})
	case "preview":
		if len(rest) < 2 {
			return usagef(botSchedUsage, "Give the five cron fields.")
		}
		return admin(wire.OpBotSchedulePreview, wire.BotPreviewArgs{When: wire.BotWhen{Kind: wire.BotWhenCron, Cron: strings.Join(rest[1:], " ")}})
	}
	return usagef(botSchedUsage, "%q is not a schedule verb.", rest[0])
}

// botText splits a verb's words from the text after "--"; a text of "-"
// is read from standard input, so a long one needs no quoting.
func botText(c *cli, args []string) ([]string, string, error) {
	i := slices.Index(args, "--")
	if i < 0 {
		return args, "", nil
	}
	text := strings.Join(args[i+1:], " ")
	if text == "-" {
		var err error
		if text, err = readBotInput(c); err != nil {
			return nil, "", err
		}
	}
	return args[:i], text, nil
}

func readBotInput(c *cli) (string, error) {
	data, err := io.ReadAll(io.LimitReader(c.stdin, maxBotText+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxBotText {
		return "", errors.New("The text on standard input is larger than 64 KiB.")
	}
	if !utf8.Valid(data) {
		return "", errors.New("The text on standard input is not valid UTF-8.")
	}
	return string(data), nil
}

// readBotJSON reads one JSON object from standard input, refusing unknown
// fields.
func readBotJSON(c *cli, v any) error {
	text, err := readBotInput(c)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(text)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return errors.New("Standard input must be one JSON object: " + err.Error())
	}
	if dec.Decode(new(any)) != io.EOF {
		return errors.New("Standard input must be one JSON object.")
	}
	return nil
}

// setBotSettings reads what every bot shares, changes it with edit and
// gives it back; what edit leaves alone stays as it was.
func setBotSettings(c *cli, edit func(*wire.BotSettings) error) error {
	var s wire.BotSettings
	if err := c.call(wire.SideAdmin, wire.OpBotSettings, wire.Empty{}, &s); err != nil {
		return err
	}
	if err := edit(&s); err != nil {
		return err
	}
	return show[wire.BotSettings](c, wire.SideAdmin, wire.OpBotSettingsSet, s)
}
