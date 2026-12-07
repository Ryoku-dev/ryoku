package bot

import (
	"ryoku/oni/internal/opmux"
	"ryoku/oni/wire"
)

// Register hangs the bot ops on r. The admin ops are the person's: a caller
// in a harness session or a shield is refused, so no bot, and no harness,
// can make a bot, change one or start a run. bot.agent is the bot's own.
func Register(r opmux.Registrar, b *Bots) {
	handle := func(op string, fn opmux.Handler) {
		r.Handle(op, func(c opmux.Call) (any, error) {
			if who := c.Requester(); who.Shielded || who.Session != "" {
				return nil, wire.NewError(wire.CodeDenied, "A harness cannot make or change bots; that is the person's to do.")
			}
			return fn(c)
		})
	}
	handle(wire.OpBotList, func(c opmux.Call) (any, error) {
		if err := c.Decode(&wire.Empty{}); err != nil {
			return nil, err
		}
		return b.List(), nil
	})
	handle(wire.OpBotGet, func(c opmux.Call) (any, error) {
		var a wire.IDArgs
		if err := c.Decode(&a); err != nil {
			return nil, err
		}
		return b.Get(a.ID)
	})
	handle(wire.OpBotCreate, func(c opmux.Call) (any, error) {
		var a wire.BotCreateArgs
		if err := c.Decode(&a); err != nil {
			return nil, err
		}
		return b.Create(a)
	})
	handle(wire.OpBotUpdate, func(c opmux.Call) (any, error) {
		var a wire.BotUpdateArgs
		if err := c.Decode(&a); err != nil {
			return nil, err
		}
		return b.Update(a)
	})
	for op, paused := range map[string]bool{wire.OpBotPause: true, wire.OpBotResume: false} {
		handle(op, func(c opmux.Call) (any, error) {
			var a wire.IDArgs
			if err := c.Decode(&a); err != nil {
				return nil, err
			}
			return b.SetPaused(a.ID, paused)
		})
	}
	handle(wire.OpBotDuplicate, func(c opmux.Call) (any, error) {
		var a wire.BotDuplicateArgs
		if err := c.Decode(&a); err != nil {
			return nil, err
		}
		return b.Duplicate(a)
	})
	handle(wire.OpBotDelete, func(c opmux.Call) (any, error) {
		var a wire.IDArgs
		if err := c.Decode(&a); err != nil {
			return nil, err
		}
		return b.Delete(a.ID)
	})
	handle(wire.OpBotRestore, func(c opmux.Call) (any, error) {
		var a wire.IDArgs
		if err := c.Decode(&a); err != nil {
			return nil, err
		}
		return b.Restore(a.ID)
	})
	handle(wire.OpBotExport, func(c opmux.Call) (any, error) {
		var a wire.BotExportArgs
		if err := c.Decode(&a); err != nil {
			return nil, err
		}
		return b.Export(a)
	})
	handle(wire.OpBotImport, func(c opmux.Call) (any, error) {
		var a wire.BotImportArgs
		if err := c.Decode(&a); err != nil {
			return nil, err
		}
		return b.Import(a)
	})
	handle(wire.OpBotRun, func(c opmux.Call) (any, error) {
		var a wire.BotRunArgs
		if err := c.Decode(&a); err != nil {
			return nil, err
		}
		return b.Run(b.ctx, a)
	})
	handle(wire.OpBotRuns, func(c opmux.Call) (any, error) {
		var a wire.BotRunsArgs
		if err := c.Decode(&a); err != nil {
			return nil, err
		}
		return b.Runs(a)
	})
	handle(wire.OpBotRunGet, func(c opmux.Call) (any, error) {
		var a wire.BotRunRef
		if err := c.Decode(&a); err != nil {
			return nil, err
		}
		return b.RunGet(a)
	})
	handle(wire.OpBotTaskList, func(c opmux.Call) (any, error) {
		var a wire.IDArgs
		if err := c.Decode(&a); err != nil {
			return nil, err
		}
		if _, err := b.load(a.ID); err != nil {
			return nil, err
		}
		return wire.BotTaskListResult{Tasks: b.tasks(a.ID)}, nil
	})
	handle(wire.OpBotTaskAdd, func(c opmux.Call) (any, error) {
		var a wire.BotTaskAddArgs
		if err := c.Decode(&a); err != nil {
			return nil, err
		}
		return b.AddTask(a)
	})
	handle(wire.OpBotTaskSet, func(c opmux.Call) (any, error) {
		var a wire.BotTaskSetArgs
		if err := c.Decode(&a); err != nil {
			return nil, err
		}
		return b.SetTask(a, "you")
	})
	handle(wire.OpBotScheduleList, func(c opmux.Call) (any, error) {
		var a wire.BotScheduleListArgs
		if err := c.Decode(&a); err != nil {
			return nil, err
		}
		return b.ListSchedules(a.ID)
	})
	for op, create := range map[string]bool{wire.OpBotScheduleCreate: true, wire.OpBotScheduleUpdate: false} {
		handle(op, func(c opmux.Call) (any, error) {
			var a wire.BotSchedulePutArgs
			if err := c.Decode(&a); err != nil {
				return nil, err
			}
			return b.PutSchedule(a.ID, a.Schedule, create)
		})
	}
	handle(wire.OpBotScheduleDelete, func(c opmux.Call) (any, error) {
		var a wire.BotScheduleRef
		if err := c.Decode(&a); err != nil {
			return nil, err
		}
		return wire.Empty{}, b.DeleteSchedule(a.ID, a.Schedule)
	})
	handle(wire.OpBotSchedulePreview, func(c opmux.Call) (any, error) {
		var a wire.BotPreviewArgs
		if err := c.Decode(&a); err != nil {
			return nil, err
		}
		return Preview(a.When, b.now()), nil
	})
	handle(wire.OpBotInbox, func(c opmux.Call) (any, error) {
		if err := c.Decode(&wire.Empty{}); err != nil {
			return nil, err
		}
		return b.Inbox(), nil
	})
	handle(wire.OpBotInboxDismiss, func(c opmux.Call) (any, error) {
		var a wire.IDArgs
		if err := c.Decode(&a); err != nil {
			return nil, err
		}
		return wire.Empty{}, b.Dismiss(a.ID)
	})
	handle(wire.OpBotProposalAccept, func(c opmux.Call) (any, error) {
		var a wire.IDArgs
		if err := c.Decode(&a); err != nil {
			return nil, err
		}
		return b.Accept(a.ID)
	})
	r.Handle(wire.OpBotAgent, func(c opmux.Call) (any, error) {
		var a wire.BotAgentArgs
		if err := c.Decode(&a); err != nil {
			return nil, err
		}
		if c.Requester().Session == "" {
			return nil, wire.NewError(wire.CodeDenied, "Only a bot's own run can use `ryoni bot` "+a.Verb+"; you reach your bots in the Oni app or with `ryoni bot list`.")
		}
		return b.Agent(c.Context(), c.Requester(), a)
	})
}
