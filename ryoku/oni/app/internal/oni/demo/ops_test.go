package demo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"ryoku/oni/client"
	"ryoku/oni/wire"
)

// startDemo runs a demo daemon in a private runtime directory and points
// the client at it. The directory is short: a unix socket path is capped.
func startDemo(t *testing.T, options Options) *Daemon {
	t.Helper()
	dir, err := os.MkdirTemp("", "oni")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Setenv("XDG_RUNTIME_DIR", dir)
	options.Dir = dir
	d, err := Start(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return d
}

func dial(t *testing.T, side wire.Side) *client.Conn {
	t.Helper()
	c, err := client.Dial(context.Background(), side)
	if err != nil {
		t.Fatalf("dial the %s side: %v", side, err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

// unlocked is a Kura admin connection that has proved the passphrase.
func unlocked(t *testing.T) *client.Conn {
	t.Helper()
	c := dial(t, wire.SideKuraAdmin)
	if err := c.Call(context.Background(), wire.OpKuraUnlock, wire.KuraUnlockArgs{Passphrase: Passphrase}, nil); err != nil {
		t.Fatalf("unlock Kura: %v", err)
	}
	return c
}

// run sends op and reads it to its end, output included, as a caller that
// cares only whether the demo answered.
func run(c *client.Conn, op string, args any) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s := c.Stream(ctx, op, args)
	defer s.Close()
	return s.Wait(nil)
}

// setID finds a set by its name, whatever shape the keeper gives its ids.
func setID(t *testing.T, c *client.Conn, name string) string {
	t.Helper()
	var sets wire.KuraSetsResult
	if err := c.Call(context.Background(), wire.OpKuraSets, wire.Empty{}, &sets); err != nil {
		t.Fatal(err)
	}
	for _, set := range sets.Sets {
		if strings.EqualFold(set.Name, name) {
			return set.ID
		}
	}
	t.Fatalf("Kura holds no set called %s", name)
	return ""
}

func itemID(t *testing.T, c *client.Conn, name string) string {
	t.Helper()
	var items wire.KuraItemsResult
	if err := c.Call(context.Background(), wire.OpKuraItems, wire.KuraItemsArgs{}, &items); err != nil {
		t.Fatal(err)
	}
	for _, item := range items.Items {
		if item.Name == name {
			return item.ID
		}
	}
	t.Fatalf("Kura holds no item called %s", name)
	return ""
}

func TestEveryAdminAndKuraAdminOpIsAnswered(t *testing.T) {
	startDemo(t, Options{})
	on, value := true, "v"
	port := 4200
	admin := map[string]func(t *testing.T, c *client.Conn) error{
		wire.OpTool: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpTool, wire.ToolArgs{Argv: []string{"windows"}})
		},
		wire.OpContext: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpContext, wire.Text{Text: "night light"})
		},
		wire.OpAsk: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpAsk, wire.Text{Text: "Why is the fan loud?"})
		},
		wire.OpSavedGet:  func(t *testing.T, c *client.Conn) error { return run(c, wire.OpSavedGet, wire.IDArgs{ID: "saved-1"}) },
		wire.OpKuraNames: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpKuraNames, wire.Empty{}) },
		wire.OpUseHTTP: func(t *testing.T, c *client.Conn) error {
			unlocked(t)
			return run(c, wire.OpUseHTTP, wire.UseHTTPArgs{Item: "ANTHROPIC_API_KEY", Method: "GET", URL: "https://api.anthropic.com/v1/models"})
		},
		wire.OpUseRun: func(t *testing.T, c *client.Conn) error {
			unlocked(t)
			return run(c, wire.OpUseRun, wire.UseRunArgs{Env: []wire.EnvRef{{Name: "DATABASE_URL", Item: "DATABASE_URL"}}, Argv: []string{"/usr/bin/psql", "-c", "select 1"}})
		},
		wire.OpUseFill: func(t *testing.T, c *client.Conn) error {
			unlocked(t)
			return run(c, wire.OpUseFill, wire.UseFillArgs{Login: "GitHub", Field: wire.FieldBoth})
		},
		wire.OpStatus: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpStatus, wire.Empty{}) },
		wire.OpSubscribe: func(t *testing.T, c *client.Conn) error {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			other := dial(t, wire.SideAdmin)
			go func() {
				// the subscription has to be in place before the change it should hear
				for ctx.Err() == nil {
					_ = other.Call(ctx, wire.OpSettingsPatch, wire.SettingsPatchArgs{Key: wire.SettingLogText, Value: json.RawMessage("false")}, nil)
					time.Sleep(5 * time.Millisecond)
				}
			}()
			heard := false
			err := c.Subscribe(ctx, []string{wire.TopicStatus}, func(topic string, data json.RawMessage) {
				heard = topic == wire.TopicStatus
				cancel()
			})
			if heard && errors.Is(err, context.Canceled) {
				return nil
			}
			return errors.New("the subscription heard no status change: " + err.Error())
		},
		wire.OpSettingsGet: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpSettingsGet, wire.Empty{}) },
		wire.OpSettingsPatch: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpSettingsPatch, wire.SettingsPatchArgs{Key: wire.SettingFullAccess, Value: json.RawMessage("true")})
		},
		wire.OpAction: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpAction, wire.ActionArgs{Action: json.RawMessage(`{"kind":"rewrite"}`)})
		},
		wire.OpHistoryList:  func(t *testing.T, c *client.Conn) error { return run(c, wire.OpHistoryList, wire.Empty{}) },
		wire.OpHistoryClear: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpHistoryClear, wire.Empty{}) },

		wire.OpHarnessList: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpHarnessList, wire.Empty{}) },
		wire.OpHarnessRegister: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpHarnessRegister, wire.HarnessRegisterArgs{Record: wire.HarnessRecord{ID: "aider", Name: "Aider", Command: "aider"}})
		},
		wire.OpHarnessUpdate: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpHarnessUpdate, wire.HarnessUpdateArgs{ID: "omp", Shield: &on})
		},
		wire.OpHarnessUnregister: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpHarnessUnregister, wire.IDArgs{ID: "hermes"})
		},
		wire.OpHarnessSelect: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpHarnessSelect, wire.IDArgs{ID: "claude"})
		},
		wire.OpHarnessConnect: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpHarnessConnect, wire.IDArgs{ID: "pi"}) },
		wire.OpHarnessDisconnect: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpHarnessDisconnect, wire.IDArgs{ID: "claude"})
		},
		wire.OpHarnessRefresh: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpHarnessRefresh, wire.IDArgs{}) },
		wire.OpHarnessModels:  func(t *testing.T, c *client.Conn) error { return run(c, wire.OpHarnessModels, wire.IDArgs{ID: "omp"}) },
		wire.OpChatNew: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpChatNew, wire.ChatNewArgs{Harness: "omp", Title: "Ops"})
		},
		wire.OpBotList: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpBotList, wire.Empty{}) },
		wire.OpBotGet:  func(t *testing.T, c *client.Conn) error { return run(c, wire.OpBotGet, wire.IDArgs{ID: "mail-desk"}) },
		wire.OpBotCreate: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotCreate, wire.BotCreateArgs{Name: "Ops bot"})
		},
		wire.OpBotUpdate: func(t *testing.T, c *client.Conn) error {
			notify := wire.BotNotifyAll
			return run(c, wire.OpBotUpdate, wire.BotUpdateArgs{ID: "news-digest", Notify: &notify})
		},
		wire.OpBotPause: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotPause, wire.IDArgs{ID: "system-care"})
		},
		wire.OpBotResume: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotResume, wire.IDArgs{ID: "release-notes"})
		},
		wire.OpBotDuplicate: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotDuplicate, wire.BotDuplicateArgs{ID: "mail-desk"})
		},
		wire.OpBotDelete: func(t *testing.T, c *client.Conn) error {
			var made wire.Bot
			if err := c.Call(context.Background(), wire.OpBotCreate, wire.BotCreateArgs{Name: "Ops gone"}, &made); err != nil {
				return err
			}
			return run(c, wire.OpBotDelete, wire.IDArgs{ID: made.ID})
		},
		wire.OpBotAgent: func(t *testing.T, c *client.Conn) error {
			// the person's connection is not a bot's run, which is what the op answers
			err := run(c, wire.OpBotAgent, wire.BotAgentArgs{Verb: "task", Args: []string{"list"}})
			if wire.CodeOf(err) == wire.CodeDenied {
				return nil
			}
			return fmt.Errorf("bot.agent from the person's side said %v, not a refusal", err)
		},
		wire.OpBotRestore: func(t *testing.T, c *client.Conn) error {
			if err := c.Call(context.Background(), wire.OpBotDelete, wire.IDArgs{ID: "system-care"}, nil); err != nil {
				return err
			}
			return run(c, wire.OpBotRestore, wire.IDArgs{ID: "system-care"})
		},
		wire.OpBotExport: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotExport, wire.BotExportArgs{ID: "mail-desk", Dir: "/tmp/ops-mail-desk"})
		},
		wire.OpBotImport: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotImport, wire.BotImportArgs{Dir: "/tmp/ops-mail-desk"})
		},
		wire.OpBotRun: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotRun, wire.BotRunArgs{ID: "mail-desk", Schedule: "evening-digest"})
		},
		wire.OpBotRuns: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpBotRuns, wire.BotRunsArgs{Limit: 5}) },
		wire.OpBotRunGet: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotRunGet, wire.BotRunRef{ID: "mail-desk", Run: "run-mail-yest"})
		},
		wire.OpBotTaskList: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotTaskList, wire.IDArgs{ID: "mail-desk"})
		},
		wire.OpBotTaskAdd: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotTaskAdd, wire.BotTaskAddArgs{ID: "mail-desk", Title: "Ops task"})
		},
		wire.OpBotTaskSet: func(t *testing.T, c *client.Conn) error {
			status := wire.BotTaskReady
			return run(c, wire.OpBotTaskSet, wire.BotTaskSetArgs{ID: "mail-desk", Task: "task-invoice", Version: 2, Status: &status, Note: "Try ~/Mail/inbox-files"})
		},
		wire.OpBotScheduleList: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotScheduleList, wire.BotScheduleListArgs{})
		},
		wire.OpBotScheduleCreate: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotScheduleCreate, wire.BotSchedulePutArgs{ID: "news-digest", Schedule: wire.BotSchedule{Title: "Weekend page", Brief: "A longer page.", When: wire.BotWhen{Kind: wire.BotWhenCron, Cron: "0 10 * * 6"}}})
		},
		wire.OpBotScheduleUpdate: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotScheduleUpdate, wire.BotSchedulePutArgs{ID: "system-care", Schedule: wire.BotSchedule{ID: "look-around", Title: "Look around", When: wire.BotWhen{Kind: wire.BotWhenCron, Cron: "0 9 * * 1-5"}}})
		},
		wire.OpBotScheduleDelete: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotScheduleDelete, wire.BotScheduleRef{ID: "mail-desk", Schedule: "evening-digest"})
		},
		wire.OpBotSchedulePreview: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotSchedulePreview, wire.BotPreviewArgs{When: wire.BotWhen{Kind: wire.BotWhenCron, Cron: "0 9 * * 1-5"}})
		},
		wire.OpBotInbox: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpBotInbox, wire.Empty{}) },
		wire.OpBotInboxDismiss: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotInboxDismiss, wire.IDArgs{ID: "card-news"})
		},
		wire.OpBotProposalAccept: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotProposalAccept, wire.IDArgs{ID: "card-proposal"})
		},
		wire.OpBotSettings: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotSettings, wire.Empty{})
		},
		wire.OpBotSettingsSet: func(t *testing.T, c *client.Conn) error {
			var now wire.BotSettings
			if err := c.Call(context.Background(), wire.OpBotSettings, wire.Empty{}, &now); err != nil {
				return err
			}
			now.Paused, now.MaxRunning = true, 3
			if err := c.Call(context.Background(), wire.OpBotSettingsSet, now, nil); err != nil {
				return err
			}
			var after wire.BotSettings
			if err := c.Call(context.Background(), wire.OpBotSettings, wire.Empty{}, &after); err != nil {
				return err
			}
			if !after.Paused || after.MaxRunning != 3 || len(after.Hidden) != len(now.Hidden) {
				t.Errorf("the bots' settings read back as %+v", after)
			}
			now.MaxRunning = 0
			if err := c.Call(context.Background(), wire.OpBotSettingsSet, now, nil); err == nil {
				t.Error("no run at once was taken")
			}
			return nil
		},
		wire.OpBotTaskClear: func(t *testing.T, c *client.Conn) error {
			var result wire.BotTaskClearResult
			if err := c.Call(context.Background(), wire.OpBotTaskClear, wire.IDArgs{ID: "mail-desk"}, &result); err != nil {
				return err
			}
			if result.Removed == 0 {
				t.Error("the mail desk's finished tasks were not cleared")
			}
			return nil
		},
		wire.OpBotRunStop: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotRunStop, wire.BotRunRef{ID: "repo-watch", Run: "run-ci-now"})
		},
		wire.OpBotTemplates: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpBotTemplates, wire.Empty{}) },
		wire.OpBotMemoryAdd: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotMemoryAdd, wire.BotMemoryArgs{ID: "news-digest", Text: "Skip the sports feed"})
		},
		wire.OpBotMemoryForget: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotMemoryForget, wire.BotMemoryArgs{ID: "mail-desk", Text: "Ana prefers Thursday evenings"})
		},
		wire.OpBotMemoryUndo: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotMemoryUndo, wire.BotMemoryUndoArgs{ID: "mail-desk", Entry: "mem-sign"})
		},
		wire.OpBotSkillList: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotSkillList, wire.IDArgs{ID: "mail-desk"})
		},
		wire.OpBotSkillSet: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotSkillSet, wire.BotSkillSetArgs{ID: "mail-desk", Name: "Invoice reader", Enabled: true})
		},
		wire.OpBotSkillAdd: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotSkillAdd, wire.BotSkillAddArgs{ID: "news-digest", Dir: "/tmp/ops-skill"})
		},
		wire.OpBotSkillRemove: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotSkillRemove, wire.BotSkillRef{ID: "mail-desk", Name: "Calendar notes"})
		},
		wire.OpBotGrants: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotGrants, wire.IDArgs{ID: "repo-watch"})
		},
		wire.OpBotGrantRevoke: func(t *testing.T, c *client.Conn) error {
			var grants wire.BotGrantsResult
			if err := c.Call(context.Background(), wire.OpBotGrants, wire.IDArgs{ID: "repo-watch"}, &grants); err != nil {
				return err
			}
			return run(c, wire.OpBotGrantRevoke, wire.BotGrantRef{ID: "repo-watch", Grant: grants.Grants[0].ID})
		},
		wire.OpBotScheduleSecret: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotScheduleSecret, wire.BotScheduleRef{ID: "repo-watch", Schedule: "ci-hook"})
		},
		wire.OpBotDreamCreate: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotDreamCreate, wire.BotDreamCreateArgs{Statement: "A tiny game for the kids"})
		},
		wire.OpBotDreamAnswer: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpBotDreamAnswer, wire.BotDreamAnswerArgs{ID: "site-dream", Task: "task-dream", Verdict: wire.BotDreamNotes, Note: "The docs' first page reads stiffly."})
		},
		wire.OpBotDreamResume: func(t *testing.T, c *client.Conn) error {
			var made wire.BotDreamResult
			if err := c.Call(context.Background(), wire.OpBotDreamCreate, wire.BotDreamCreateArgs{Statement: "A resumed dream"}, &made); err != nil {
				return err
			}
			if err := c.Call(context.Background(), wire.OpBotRunStop, wire.BotRunRef{ID: made.Bot.ID, Run: made.Run.ID}, nil); err != nil {
				return err
			}
			return run(c, wire.OpBotDreamResume, wire.BotTaskRef{ID: made.Bot.ID, Task: made.Task.ID})
		},
		wire.OpWorkProjects: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpWorkProjects, wire.Empty{}) },
		wire.OpWorkProjectAdd: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpWorkProjectAdd, wire.WorkProjectAddArgs{Path: "/tmp/ops-project"})
		},
		wire.OpWorkProjectRemove: func(t *testing.T, c *client.Conn) error {
			var p wire.WorkProject
			if err := c.Call(context.Background(), wire.OpWorkProjectAdd, wire.WorkProjectAddArgs{Path: "/tmp/ops-forget"}, &p); err != nil {
				return err
			}
			return run(c, wire.OpWorkProjectRemove, wire.WorkProjectRef{Project: p.ID})
		},
		wire.OpWorkCheckouts: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpWorkCheckouts, wire.WorkProjectRef{Project: DemoWorkProject})
		},
		wire.OpWorkWorktreeCreate: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpWorkWorktreeCreate, wire.WorkWorktreeCreateArgs{Project: DemoWorkProject, Name: "ops", CopyEnv: true})
		},
		wire.OpWorkWorktreeRemove: func(t *testing.T, c *client.Conn) error {
			var made wire.WorkWorktreeCreated
			if err := c.Call(context.Background(), wire.OpWorkWorktreeCreate, wire.WorkWorktreeCreateArgs{Project: DemoWorkProject, Name: "ops-gone"}, &made); err != nil {
				return err
			}
			return run(c, wire.OpWorkWorktreeRemove, wire.WorkWorktreeRemoveArgs{Path: made.Worktree.Path})
		},
		wire.OpWorkBranches: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpWorkBranches, wire.WorkBranchesArgs{Project: DemoWorkProject, Remote: true})
		},
		wire.OpWorkSwitch: func(t *testing.T, c *client.Conn) error {
			var made wire.WorkWorktreeCreated
			if err := c.Call(context.Background(), wire.OpWorkWorktreeCreate, wire.WorkWorktreeCreateArgs{Project: DemoWorkProject, Name: "ops-switch"}, &made); err != nil {
				return err
			}
			return run(c, wire.OpWorkSwitch, wire.WorkSwitchArgs{Path: made.Worktree.Path, Branch: "feature/ci-cache"})
		},
		wire.OpWorkStatus: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpWorkStatus, wire.WorkStatusArgs{Path: workRoot, Base: "hyperion"})
		},
		wire.OpWorkDiff: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpWorkDiff, wire.WorkDiffArgs{Path: filepath.Join(workTreesRoot, "hyperion", "pnpm-ws"), File: "package.json"})
		},
		wire.OpWorkLog: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpWorkLog, wire.WorkLogArgs{Path: workRoot, Limit: 5})
		},
		wire.OpChatList: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpChatList, wire.ChatListArgs{}) },
		wire.OpChatAttach: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpChatAttach, wire.ChatAttachArgs{ID: SeededChat})
		},
		wire.OpChatFeed: func(t *testing.T, c *client.Conn) error {
			ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
			defer cancel()
			s := c.Stream(ctx, wire.OpChatFeed, wire.ChatFeedArgs{})
			defer s.Close()
			if err := s.Wait(nil); err != nil && wire.CodeOf(err) != wire.CodeCancelled && ctx.Err() == nil {
				return err
			}
			return nil
		},
		wire.OpChatPrompt: func(t *testing.T, c *client.Conn) error {
			var info wire.ChatInfo
			if err := c.Call(context.Background(), wire.OpChatNew, wire.ChatNewArgs{Harness: "omp"}, &info); err != nil {
				return err
			}
			return run(c, wire.OpChatPrompt, wire.ChatPromptArgs{ID: info.ID, Text: "What is using my disk?"})
		},
		wire.OpChatFork: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpChatFork, wire.ChatForkArgs{ID: ThreadGraph})
		},
		wire.OpChatCancel: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpChatCancel, wire.IDArgs{ID: SeededChat})
		},
		wire.OpChatStop: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpChatStop, wire.IDArgs{ID: SeededChat}) },
		wire.OpChatDelete: func(t *testing.T, c *client.Conn) error {
			var info wire.ChatInfo
			if err := c.Call(context.Background(), wire.OpChatNew, wire.ChatNewArgs{Harness: "omp"}, &info); err != nil {
				return err
			}
			return run(c, wire.OpChatDelete, wire.IDArgs{ID: info.ID})
		},
		wire.OpChatRename: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpChatRename, wire.ChatRenameArgs{ID: SeededChat, Title: "Disk"})
		},
		wire.OpChatRead: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpChatRead, wire.IDArgs{ID: SeededChat}) },
		wire.OpChatSetModel: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpChatSetModel, wire.ChatSetModelArgs{ID: SeededChat, Model: "freeai/qwen7b"})
		},
		wire.OpChatSetMode: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpChatSetMode, wire.ChatSetModeArgs{ID: SeededChat, Mode: wire.ChatModeAuto})
		},
		wire.OpChatSetOption: func(t *testing.T, c *client.Conn) error {
			err := run(c, wire.OpChatSetOption, wire.ChatSetOptionArgs{ID: SeededChat, Option: "speed", Value: "fast"})
			if wire.CodeOf(err) == wire.CodeInvalid {
				return nil
			}
			return err
		},
		wire.OpChatPermission: func(t *testing.T, c *client.Conn) error {
			var info wire.ChatInfo
			if err := c.Call(context.Background(), wire.OpChatNew, wire.ChatNewArgs{Harness: "omp"}, &info); err != nil {
				return err
			}
			if err := c.Call(context.Background(), wire.OpChatPrompt, wire.ChatPromptArgs{ID: info.ID, Text: "Disk?"}, nil); err != nil {
				return err
			}
			// a new chat's first turn asks question r1
			request := "r1"
			for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
				err := run(c, wire.OpChatPermission, wire.ChatPermissionArgs{ID: info.ID, Request: request, Option: "allow"})
				if wire.CodeOf(err) != wire.CodeNotFound {
					return err
				}
			}
			return errors.New("the demo chat never asked")
		},
		wire.OpHarnessModelSet: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpHarnessModelSet, wire.HarnessModelSetArgs{ID: "omp", Model: "oni/fast"})
		},
		wire.OpHarnessTest: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpHarnessTest, wire.IDArgs{ID: "omp"}) },
		wire.OpHarnessSetupPrompt: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpHarnessSetupPrompt, wire.IDArgs{ID: "omp"})
		},
		wire.OpHarnessSkill: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpHarnessSkill, wire.Empty{}) },
		wire.OpSessionOpen: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpSessionOpen, wire.SessionOpenArgs{Harness: "omp", Argv: []string{"--print"}})
		},
		wire.OpSessionClose: func(t *testing.T, c *client.Conn) error {
			var opened wire.SessionOpenResult
			if err := c.Call(context.Background(), wire.OpSessionOpen, wire.SessionOpenArgs{Harness: "omp"}, &opened); err != nil {
				return err
			}
			return run(c, wire.OpSessionClose, wire.SessionCloseArgs{Session: opened.Session})
		},

		wire.OpGateStatus:    func(t *testing.T, c *client.Conn) error { return run(c, wire.OpGateStatus, wire.Empty{}) },
		wire.OpGateSet:       func(t *testing.T, c *client.Conn) error { return run(c, wire.OpGateSet, wire.GateSetArgs{Port: &port}) },
		wire.OpGateProviders: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpGateProviders, wire.Empty{}) },
		wire.OpGateProviderPut: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpGateProviderPut, wire.GateProviderPutArgs{Provider: wire.Provider{Name: "Spare box", BaseURL: "http://192.168.1.20:8000/v1", Protocol: "chat", Auth: "none", AllowPrivate: true}})
		},
		wire.OpGateProviderRemove: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpGateProviderRemove, wire.IDArgs{ID: "lab-box"})
		},
		wire.OpGateModels: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpGateModels, wire.GateModelsArgs{Query: "coder", Abilities: []string{"tools", "standard"}})
		},
		wire.OpGateModelFavourite: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpGateModelFavourite, wire.GateModelFavouriteArgs{ID: "groq/llama-3.3-70b-versatile", On: true})
		},
		wire.OpGateModelSet: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpGateModelSet, wire.GateModelSetArgs{ID: "groq/qwen/qwen3-32b", Class: wire.ClassStandard})
		},
		wire.OpGateModelTestTools: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpGateModelTestTools, wire.GateModelTestToolsArgs{ID: "lab-box/gemma-3-27b"})
		},
		wire.OpGateDecider: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpGateDecider, wire.Empty{}) },
		wire.OpGateDeciderSet: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpGateDeciderSet, wire.GateDeciderSetArgs{Settings: wire.GateDeciderSettings{Kind: wire.DeciderLocal, Mode: "always", ModelFile: "/home/ana/.local/share/oni/deciders/Julia-1-Q8_0.gguf"}})
		},
		wire.OpGateDeciderTest: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpGateDeciderTest, wire.GateDeciderTestArgs{Text: "Plan the move of the settings store."})
		},
		wire.OpGateLocalPut: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpGateLocalPut, wire.GateLocalPutArgs{Server: wire.GateLocalServer{Address: "http://127.0.0.1:8081/v1"}})
		},
		wire.OpGateLocalRemove: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpGateLocalRemove, wire.IDArgs{ID: "llamacpp-8080"})
		},
		wire.OpGateLocalDeciderStart: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpGateLocalDeciderStart, wire.Empty{})
		},
		wire.OpGateLocalDeciderStop: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpGateLocalDeciderStop, wire.Empty{})
		},
		wire.OpGateLocalDeciderDownload: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpGateLocalDeciderDownload, wire.GateLocalDownloadArgs{Preset: "laya-q8"})
		},
		wire.OpGateRoutes: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpGateRoutes, wire.Empty{}) },
		wire.OpGateRoutePut: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpGateRoutePut, wire.GateRoutePutArgs{Route: wire.Route{ID: "cheap", Name: "Cheap", Targets: []string{"cerebras/llama3.1-8b"}}})
		},
		wire.OpGateRouteRemove: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpGateRouteRemove, wire.IDArgs{ID: "review"})
		},
		wire.OpGateClients: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpGateClients, wire.Empty{}) },
		wire.OpGateClientCreate: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpGateClientCreate, wire.GateClientCreateArgs{Name: "Scripts"})
		},
		wire.OpGateClientPut: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpGateClientPut, wire.GateClientPutArgs{Client: wire.Client{ID: "omp", Name: "Oh My Pi"}})
		},
		wire.OpGateClientRevoke: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpGateClientRevoke, wire.IDArgs{ID: "zed"})
		},
		wire.OpGateUsage: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpGateUsage, wire.GateUsageArgs{Bucket: "hour", Group: "provider"})
		},
		wire.OpGateRequests: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpGateRequests, wire.GateRequestsArgs{Limit: 20})
		},
		wire.OpGateTest: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpGateTest, wire.GateTestArgs{Model: "oni/fast"})
		},

		wire.OpBrowserStatus: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpBrowserStatus, wire.Empty{}) },

		wire.OpApprovalsList: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpApprovalsList, wire.Empty{}) },
		wire.OpApprovalsAnswer: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpApprovalsAnswer, wire.ApprovalsAnswerArgs{ID: "0d83b6f2e9a14c7d85b0c2e6f7a91d34", Verdict: wire.VerdictOnce})
		},
		wire.OpApprovalsGrants: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpApprovalsGrants, wire.Empty{}) },
		wire.OpApprovalsGrantRevoke: func(t *testing.T, c *client.Conn) error {
			var grants wire.ApprovalsGrantsResult
			if err := c.Call(context.Background(), wire.OpApprovalsGrants, wire.Empty{}, &grants); err != nil {
				return err
			}
			return run(c, wire.OpApprovalsGrantRevoke, wire.IDArgs{ID: grants.Grants[0].ID})
		},
		wire.OpRulesGet: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpRulesGet, wire.Empty{}) },
		wire.OpRulesSet: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpRulesSet, wire.RulesSetArgs{Class: wire.ClassBrowser, Mode: wire.ModeAllow})
		},

		wire.OpActivityList: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpActivityList, wire.ActivityListArgs{Kinds: []string{"ask"}, Limit: 5})
		},
		wire.OpLogTail:     func(t *testing.T, c *client.Conn) error { return run(c, wire.OpLogTail, wire.LogTailArgs{N: 10}) },
		wire.OpProwlStatus: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpProwlStatus, wire.Empty{}) },
		wire.OpProwlIndex: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpProwlIndex, wire.ProwlIndexArgs{Dir: "/home/demo/Work/notes"})
		},

		wire.OpHelperStatus:  func(t *testing.T, c *client.Conn) error { return run(c, wire.OpHelperStatus, wire.Empty{}) },
		wire.OpHelperActions: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpHelperActions, wire.Empty{}) },
		wire.OpHelperActionSave: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpHelperActionSave, wire.HelperActionSaveArgs{Title: "Gist", Prompt: "Give the gist.", Mode: wire.HelperModeRead})
		},
		wire.OpHelperPromptSet: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpHelperPromptSet, wire.HelperPromptSetArgs{ID: wire.HelperActionExplain, Prompt: "Explain it plainly. {{content}}"})
		},
		wire.OpHelperPromptReset: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpHelperPromptReset, wire.HelperPromptResetArgs{ID: wire.HelperActionExplain})
		},
		wire.OpHelperActionRemove: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpHelperActionRemove, wire.IDArgs{ID: "saved-1"})
		},
		wire.OpHelperRun: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpHelperRun, wire.HelperRunArgs{Action: wire.HelperActionTranslate, Text: "hola"})
		},
		wire.OpHelperCancel: func(t *testing.T, c *client.Conn) error {
			var started wire.HelperRunResult
			// a pace keeps the answer running while it is stopped
			if err := c.Call(context.Background(), wire.OpHelperRun, wire.HelperRunArgs{Action: wire.HelperActionExplain, Text: "hola"}, &started); err != nil {
				return err
			}
			return run(c, wire.OpHelperCancel, wire.HelperRunRef{Run: started.Run})
		},
		wire.OpHelperContinue: func(t *testing.T, c *client.Conn) error {
			var started wire.HelperRunResult
			if err := c.Call(context.Background(), wire.OpHelperRun, wire.HelperRunArgs{Action: wire.HelperActionExplain, Text: "hola"}, &started); err != nil {
				return err
			}
			return run(c, wire.OpHelperContinue, wire.HelperRunRef{Run: started.Run})
		},
		wire.OpHelperKeep: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpHelperKeep, wire.HelperKeepArgs{Text: "worth keeping", Source: wire.HelperSource{App: "kate"}})
		},
		wire.OpHelperExcerpts: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpHelperExcerpts, wire.Empty{}) },
		wire.OpHelperExcerptRemove: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpHelperExcerptRemove, wire.IDArgs{ID: "excerpt-1"})
		},
		wire.OpHelperSpeak: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpHelperSpeak, wire.HelperSpeakArgs{Text: "Read this. And this."})
		},
		wire.OpHelperSpeakStop: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpHelperSpeakStop, wire.HelperSpeakStopArgs{})
		},
		wire.OpHelperVoices: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpHelperVoices, wire.Empty{}) },
		wire.OpHelperVoiceAdd: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpHelperVoiceAdd, wire.HelperVoiceAddArgs{Path: "/home/ana/voices/amy.onnx"})
		},
		wire.OpHelperVoiceRemove: func(t *testing.T, c *client.Conn) error {
			if err := run(c, wire.OpHelperVoiceAdd, wire.HelperVoiceAddArgs{Path: "/home/ana/voices/ben.onnx"}); err != nil {
				return err
			}
			return run(c, wire.OpHelperVoiceRemove, wire.HelperVoiceRemoveArgs{ID: "local:/home/ana/voices/ben.onnx"})
		},

		wire.OpKuraState:        func(t *testing.T, c *client.Conn) error { return run(c, wire.OpKuraState, wire.Empty{}) },
		wire.OpKuraLock:         func(t *testing.T, c *client.Conn) error { return run(c, wire.OpKuraLock, wire.Empty{}) },
		wire.OpKuraUnlockPrompt: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpKuraUnlockPrompt, wire.Empty{}) },
	}
	kura := map[string]func(t *testing.T, c *client.Conn) error{
		wire.OpKuraState: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpKuraState, wire.Empty{}) },
		wire.OpKuraLock:  func(t *testing.T, c *client.Conn) error { return run(c, wire.OpKuraLock, wire.Empty{}) },
		wire.OpKuraInit: func(t *testing.T, _ *client.Conn) error {
			// a store can be created only where none exists
			startDemo(t, Options{Fresh: true})
			return run(dial(t, wire.SideKuraAdmin), wire.OpKuraInit, wire.PassphraseArgs{Passphrase: "a new passphrase"})
		},
		wire.OpKuraUnlock: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpKuraUnlock, wire.KuraUnlockArgs{Passphrase: Passphrase})
		},
		wire.OpKuraAuth: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpKuraAuth, wire.PassphraseArgs{Passphrase: Passphrase})
		},
		wire.OpKuraPassphrase: func(t *testing.T, c *client.Conn) error {
			if err := run(c, wire.OpKuraPassphrase, wire.KuraPassphraseArgs{Current: Passphrase, Next: "another passphrase"}); err != nil {
				return err
			}
			return run(c, wire.OpKuraPassphrase, wire.KuraPassphraseArgs{Current: "another passphrase", Next: Passphrase})
		},
		wire.OpKuraRecovery: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpKuraRecovery, wire.PassphraseArgs{Passphrase: Passphrase})
		},
		wire.OpKuraAutoUnlock: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpKuraAutoUnlock, wire.KuraAutoUnlockArgs{On: true, Passphrase: Passphrase})
		},
		wire.OpKuraOptions: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpKuraOptions, wire.Empty{}) },
		wire.OpKuraOptionsSet: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpKuraOptionsSet, wire.KuraOptionsSetArgs{Options: wire.KuraOptions{LockOnScreen: true, IdleMinutes: 10}})
		},
		wire.OpKuraItems: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpKuraItems, wire.KuraItemsArgs{Kind: "key"})
		},
		wire.OpKuraItemPut: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpKuraItemPut, wire.KuraItemPutArgs{Item: wire.ItemInput{Kind: "variable", Name: "FEATURE_FLAG", Value: &value, Bindings: []wire.Binding{}}})
		},
		wire.OpKuraItemRemove: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpKuraItemRemove, wire.IDArgs{ID: itemID(t, c, "UMAMI_TOKEN")})
		},
		wire.OpKuraItemReveal: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpKuraItemReveal, wire.KuraItemRevealArgs{ID: itemID(t, c, "GROQ_API_KEY"), Passphrase: Passphrase, Field: wire.FieldValue})
		},
		wire.OpKuraSets: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpKuraSets, wire.Empty{}) },
		wire.OpKuraSetPut: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpKuraSetPut, wire.KuraSetPutArgs{Set: wire.Set{Name: "notes", Path: "/home/ana/Work/notes"}})
		},
		wire.OpKuraSetRemove: func(t *testing.T, c *client.Conn) error {
			// only a set that holds nothing can go, so this removes one it has just made
			var made wire.Set
			err := c.Call(context.Background(), wire.OpKuraSetPut, wire.KuraSetPutArgs{Set: wire.Set{Name: "scratch", Path: "/home/ana/Work/scratch"}}, &made)
			if err != nil {
				t.Fatalf("make a set to remove: %v", err)
			}
			return run(c, wire.OpKuraSetRemove, wire.IDArgs{ID: made.ID})
		},
		wire.OpKuraImportEnv: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpKuraImportEnv, wire.KuraImportEnvArgs{Text: "export API_BASE=https://api.example\n# note\nTOKEN_TTL='3600'\n", Set: setID(t, c, "hyperion")})
		},
		wire.OpKuraExportRefs: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpKuraExportRefs, wire.KuraExportRefsArgs{Set: setID(t, c, "hyperion")})
		},
		wire.OpKuraGrants: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpKuraGrants, wire.Empty{}) },
		wire.OpKuraGrantRevoke: func(t *testing.T, c *client.Conn) error {
			var grants wire.KuraGrantsResult
			if err := c.Call(context.Background(), wire.OpKuraGrants, wire.Empty{}, &grants); err != nil {
				return err
			}
			return run(c, wire.OpKuraGrantRevoke, wire.IDArgs{ID: grants.Grants[0].ID})
		},
		wire.OpKuraEvents: func(t *testing.T, c *client.Conn) error { return run(c, wire.OpKuraEvents, wire.EventsArgs{Limit: 5}) },
		wire.OpKuraGrantAdd: func(t *testing.T, c *client.Conn) error {
			return run(c, wire.OpKuraGrantAdd, wire.KuraGrantAddArgs{Item: "GITHUB_TOKEN", Kind: "http", Requester: "bot:mail-desk"})
		},
	}

	ops := make([]string, 0, len(wire.Ops))
	for op := range wire.Ops {
		ops = append(ops, op)
	}
	sort.Strings(ops)
	for _, op := range ops {
		spec := wire.Ops[op]
		if spec.Sides&wire.SideAdmin != 0 {
			t.Run("admin/"+op, func(t *testing.T) {
				try, ok := admin[op]
				if !ok {
					t.Fatalf("no call is written for the admin op %q", op)
				}
				if err := try(t, dial(t, wire.SideAdmin)); err != nil {
					t.Fatalf("the demo did not answer %q: %v", op, err)
				}
			})
		}
		if spec.Sides&wire.SideKuraAdmin != 0 {
			t.Run("kura/"+op, func(t *testing.T) {
				try, ok := kura[op]
				if !ok {
					t.Fatalf("no call is written for the Kura admin op %q", op)
				}
				if err := try(t, unlocked(t)); err != nil {
					t.Fatalf("the demo did not answer %q: %v", op, err)
				}
			})
		}
	}
}

func TestAdminSideRefusesKuraAdminOps(t *testing.T) {
	startDemo(t, Options{})
	// the client refuses first, so speak the wire directly as a stray program would
	path, err := client.SocketPath(wire.SideAdmin)
	if err != nil {
		t.Fatal(err)
	}
	reply := rawCall(t, path, wire.OpKuraItems)
	if reply.OK || reply.Error.Code != wire.CodeUnsupported {
		t.Fatalf("control.sock answered a Kura admin op: %+v", reply)
	}
}

func TestStreamedOutputArrivesBeforeTheReply(t *testing.T) {
	startDemo(t, Options{})
	unlocked(t)
	c := dial(t, wire.SideAdmin)
	s := c.Stream(context.Background(), wire.OpUseHTTP, wire.UseHTTPArgs{Item: "OPENROUTER_API_KEY", Method: "GET", URL: "https://openrouter.ai/api/v1/models"})
	defer s.Close()
	var head wire.HeadEvent
	var body strings.Builder
	for {
		part, err := s.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if part.Event == wire.EventHead {
			if err := wire.DecodeArgs(part.Data, &head); err != nil {
				t.Fatal(err)
			}
		}
		body.Write(part.Stdout)
	}
	var result wire.UseHTTPResult
	if err := s.Result(&result); err != nil {
		t.Fatal(err)
	}
	if head.Status != 200 || result.Bytes != int64(body.Len()) || body.Len() == 0 {
		t.Fatalf("head %d, %d body bytes, result says %d", head.Status, body.Len(), result.Bytes)
	}
}
