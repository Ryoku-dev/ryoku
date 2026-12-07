# Ryoni wire protocol

These are the shapes Ryoni's pages speak. Two servers answer them. Chats are
Oni's: onid hosts them with a harness over the Agent Client Protocol and serves
them as the `chat.*` ops (`ryoku/oni/wire/ops_chat.go`), and it reads the
person's Git projects and serves them as the `work.*` ops
(`ryoku/oni/wire/ops_work.go`). `internal/app/conn` reaches both through
`ryoku/oni/client` and turns them into the session, project, worktree and git
methods and events below (see "Chats on onid" and "Work on onid"). Bots are
onid's too, and the Bots place speaks onid's `bot.*` ops
(`ryoku/oni/wire/ops_bot.go`) through `conn.Bots`, never through this
protocol. Everything else, and every session while Oni does not answer, is
served by the in-process preview daemon (`internal/app/demo`) on a socket in a
private temporary folder, with sample data. Its transport is a Unix stream
socket carrying compact JSON, one object per line, at most 16 MiB a line. Go
types for every shape below are in this package; `methods.go` is the registry
the preview daemon dispatches from.

```
request   {"id": 1, "method": "hello", "params": {"client": "bar", "version": 1}}
response  {"id": 1, "result": {"daemon": "ryoni", "version": "2.0.0", "protocol": 1, "enabled": true}}
error     {"id": 2, "error": {"code": "not_found", "message": "No session ask-20261109-233200-a1f3."}}
event     {"event": "session.event", "data": {"session": "ask-...", "seq": 4, "ts": "...", "kind": "text", "data": {"message": "m1", "delta": "Hello"}}}
```

- `hello` is the first request on every connection. `client` is `app`, `bar`,
  `cli` or `hub`.
- Requests on one connection may be in flight together; responses carry the
  request id and may come back in any order. Events interleave with responses.
- Error codes: `bad_request`, `not_found`, `unavailable`, `conflict`,
  `disabled`, `unsupported`, `forbidden`, `internal`, `no_vision`, `local_only`.
  Messages are sentences for people.
- `forbidden` refuses an app-only method to any connection not opened by the
  Ryoni app binary (`ryoni-app` beside the daemon, or `/usr/bin/ryoni-app`,
  read from the peer's `/proc/<pid>/exe`). App-only are `models.probe`,
  `local.stop`, and every
  `learning.*` method that changes something or runs a model
  (`learning.skill_delete`, `learning.decision_delete`, `learning.rule_save`,
  `learning.rule_delete`, `learning.rule_forge`,
  `learning.grievances_clear`), plus the methods marked app only below.
- Ryoni has no engine of its own. A chat on onid runs on the harness it was
  started on (omp, hermes, or one behind an ACP adapter), in that harness's
  Shield, with the model the harness offers; the preview daemon plays
  scripted turns and calls no model. Goal, memory and checkpoint methods have
  no counterpart in a harness chat; they are the preview daemon's, and a chat
  refuses them with a sentence. Fork has one (`chat.fork`), and the project,
  worktree and git methods Work uses are onid's (see "Work on onid").
- Optional app features live in `Settings.features`, keyed by `FeatureIDs`.
  They start off, unknown ids are dropped, and any ordinary client can patch
  them with `settings.set`. `ask.resumeMinutes` is 0 for off or 1 to 120,
  clamped on read and write. `memory.profile` holds `name`, `work`, `about`
  and `traits`, and stays behind the existing app-only memory settings gate.
- The self-improvement features `autolearn`, `decisions`, `rules` and
  `grievances` are features like the others, off until turned on. What they
  kept stays listed and removable through `learning.*` after they are turned
  off; `learning.rule_forge` alone answers `disabled` while `rules` is off.
- `SessionInfo.starred` and `archived` are independent conversation flags,
  changed with `session.set_flags`.
  `lastMessageAt` records conversation activity separately from metadata
  updates, so reopening a conversation does not extend its resume window.

## Methods

| Method | Params | Result |
|---|---|---|
| `hello` | `HelloParams` | `HelloResult` |
| `status` | | `Status` |
| `subscribe` | | `Snapshot`, then global events |
| `shutdown` | | |
| `session.list` | `SessionListParams` | `SessionListResult` |
| `session.new` | `SessionNewParams` | `SessionInfo` |
| `session.attach` | `SessionAttachParams` | `SessionAttachResult`, then `session.event` |
| `session.detach` | `SessionRef` | |
| `session.prompt` | `PromptParams` (text and attachments, or for Ask `run`: a command the user runs) | `PromptResult` |
| `session.cancel` | `SessionRef` | |
| `session.permission` | `PermissionParams` | |
| `session.set_model` | `SetModelParams` | |
| `session.set_mode` | `SetModeParams` (an approvals value: `read-only`, `ask`, `auto`) | |
| `session.set_option` | `SetOptionParams` (one of the model's options, or `plan` `on`/`off` for Plan first) | |
| `session.rename` | `RenameParams` | `SessionInfo` |
| `session.delete` | `SessionRef` | |
| `session.stop` | `SessionRef` | |
| `session.handoff` | `HandoffParams` | `SessionInfo` (the new Agent session) |
| `session.goal` | `GoalParams` (set, pause, resume, stop, turns, get, complete, block, clear) | `SessionInfo` |
| `session.fork` | `ForkParams` (`seq`: a finished turn's last event, 0 for the last finished turn; `mode`: `auto`, `exact` or `recap`; `title`; `cwd`: another checkout) | `SessionInfo` (its `forkMode` says which copy it got) |
| `screen.list` | | `ScreensResult` |
| `screen.act` | `ScreenActParams` (by the agent or the user) | `ScreenActResult` (`waiting` when an agent's action was not done yet) |
| `screen.control` | `ScreenControlParams` (take, release, ask, watch, unwatch, stop) | `ScreenState` |
| `ask` | `AskParams` | `AskResult`, caller attached |
| `glance` | `GlanceParams` (capture modes, model and local-only routing) | `AskResult`, caller attached |
| `writing.check` | `WritingCheckParams` | `WritingCheckResult` |
| `writing.transform` | `WritingTransformParams` | `WritingTransformResult` |
| `writing.cancel` | `WritingCancelParams` | `Empty` |
| `writing.voice.get` | `WritingVoiceGetParams` | `WritingVoice` |
| `writing.voice.set` | `WritingVoiceSetParams` | `WritingVoice` |
| `writing.voice.learn` | `WritingVoiceLearnParams` | `WritingVoice` |
| `writing.words` | `WritingWordsParams` | `WritingWords` |
| `writing.words.add` | `WritingWordParams` (`word`) | `WritingWords` |
| `writing.words.remove` | `WritingWordParams` (`word`) | `WritingWords` |
| `prompts.list` | `PromptsListParams` | `PromptsListResult` |
| `prompts.save` | `PromptSaveParams` | `Prompt` |
| `prompts.delete` | `PromptDeleteParams` | `Empty` |
| `prompts.expand` | `PromptExpandParams` | `PromptExpandResult` |
| `compare.start` | `CompareStartParams` | `CompareStartResult` |
| `compare.keep` | `CompareKeepParams` | `SessionInfo` |
| `session.set_flags` | `SessionFlagsParams` | `SessionInfo` |
| `mcp.list` | `MCPListParams` | `MCPListResult` |
| `mcp.save` | `MCPServer` (app only) | `MCPServerInfo` |
| `mcp.delete` | `MCPDeleteParams` (app only) | `Empty` |
| `mcp.check` | `MCPCheckParams` | `MCPServerInfo` |
| `mcp.signin` | `MCPSignInParams` (app only) | `MCPSignInResult` |
| `disk.usage` | `DiskUsageParams` | `DiskUsage` |
| `disk.clean` | `DiskCleanParams` (app only) | `DiskUsage` |
| `artifact.open` | `ArtifactOpenParams` | `ArtifactOpenResult` |
| `artifact.errors` | `ArtifactErrorsParams` | `ArtifactErrorsResult` |
| `artifact.repair` | `ArtifactRepairParams` | `AskResult` |
| `artifact.close` | `ArtifactCloseParams` | `Empty` |
| `collections.list` | `CollectionsListParams` | `CollectionsListResult` |
| `collections.save` | `CollectionSaveParams` | `Collection` |
| `collections.add` | `CollectionAddParams` | `CollectionItem` |
| `collections.items` | `CollectionItemsParams` | `CollectionItemsResult` |
| `collections.remove` | `CollectionRemoveParams` | `Empty` |
| `collections.check` | `CollectionCheckParams` | `CollectionItem` |
| `collections.chat` | `CollectionChatParams` | `AskResult` |
| `providers.list` | | `ProvidersResult` |
| `providers.limits` | `ProviderParams` | `Empty` (then `providers.changed`) |
| `models.list` | `ModelsParams` | `ModelsResult` |
| `models.probe` | `ModelProbeParams` (app only; one small streamed request with a no-op tool) | `ModelProbeResult` (`ok` false with a `message` when the model did not answer or refused an option) |
| `local.stop` | `LocalModelParams` (app only; id ignored) | `LocalRuntime` (first broadcasts `stopping`, then `stopped` after the process group exits) |
| `learning.skills` | | `LearningSkillsResult` (managed skills; `shadowed` when a built-in or authored skill wins the name) |
| `learning.skill_delete` | `LearningSkillParams` (app only) | `LearningSkillsResult` |
| `learning.decisions` | `LearningDecisionsParams` (`project` folder, empty for every bank) | `LearningDecisionsResult` |
| `learning.decision_delete` | `DecisionDeleteParams` (app only; `area` is `architecture`, `product` or `style`, `line` the decision's text) | `DecisionBank` |
| `learning.rules` | `LearningRulesParams` (global rules, and a `project`'s with it) | `LearningRulesResult` |
| `learning.rule_save` | `RuleSaveParams` (app only; `overwrite` replaces a rule of the same name) | `Rule` |
| `learning.rule_delete` | `RuleRef` (app only) | |
| `learning.rule_forge` | `RuleForgeParams` (app only; needs the `rules` feature; saves nothing) | `RuleForgeResult` |
| `learning.grievances` | `LearningGrievancesParams` | `LearningGrievancesResult` |
| `learning.grievances_clear` | `GrievancesClearParams` (app only; `ids`, else a `tool`, else all) | |
| `index.list` | | `IndexesResult` |
| `index.add` | `IndexAddParams` | `IndexInfo` |
| `index.remove` | `IndexRef` | |
| `index.refresh` | `IndexRef` | `IndexInfo` |
| `index.status` | `IndexRef` | `IndexInfo` |
| `index.search` | `SearchParams` | `SearchResult` |
| `index.find` | `NameParams` | `SymbolsResult` |
| `index.def` | `NameParams` | `DefResult` |
| `index.outline` | `PathParams` | `SymbolsResult` |
| `index.references` | `NameParams` | `ReferencesResult` |
| `index.peek` | `PeekParams` | `PeekResult` |
| `index.overview` | `IndexRef` | `Overview` |
| `index.impact` | `PathParams` | `Impact` |
| `index.wip` | `WipParams` | `WipResult` |
| `index.changed` | `WipParams` | `WipResult` |
| `settings.get` | | `Settings` |
| `settings.set` | `SettingsSetParams` (merge patch) | `Settings` |
| `ui.open` | `UIOpenParams` (a `session`, a `tab`, a `project` with its `view` and `worktree`, or a `bot` with the `view` of its page) | `UIOpenResult` |

Fields clients rely on:

- `SessionInfo.turnStarted` is when the running turn began, absent while no
  turn runs; `steps` counts its tool calls, or the last turn's once it ended.
- `SessionInfo.parent` is the chat this one forked from or the chat whose
  harness started it; `rel` is `fork` or `child` (empty for a hand-off),
  `forkSeq` and `forkTurn` are the parent's event and turn it goes on after,
  `forkMode` is `exact` (the harness copied its own session) or `recap` (a new
  session that starts with a summary), `startedBy` is `person` or `agent`, and
  `children` are the chats whose parent this is. A fork or a child chat also
  has a `notice` event of that kind in its log.
- `PromptParams.links` are at most `LinksMax` (3) chat ids; the daemon puts a
  short summary of each before the message, and a `user` event keeps them in
  its `links`.
- `Settings.agent` carries `model` (a route or `provider/model`, default
  `auto`), `options`, `plan` (Plan first for new Agent sessions),
  `approvals` and `idleStopMinutes`. `Settings.providers.models` configures
  Ryoni's own llama.cpp: `binary` (an absolute path; empty uses the
  managed runtime, then `llama-server` on PATH), `idleMinutes` (1 to 120,
  default 5), `device`, `light` (the model for light work) and
  `remoteFirst` (false keeps models on this computer first in Auto, Fast and
  Smart). `providers.local` holds addresses for `llamacpp` and
  `ollama-local` only; `ryoni-models` has none.

## Events

| Event | Data | Sent to |
|---|---|---|
| `session.event` | `SessionEventData` | connections attached to the session |
| `session.info` | `SessionInfo` | subscribers, and connections attached to it |
| `sessions.changed` | `SessionsChanged` | subscribers |
| `settings.changed` | `Settings` | subscribers |
| `providers.changed` | `ProvidersResult` | subscribers |
| `local.progress` | `LocalProgress` | subscribers |
| `local.changed` | `LocalResult` | subscribers |
| `learning.changed` | `LearningChanged` (read that part again) | subscribers |
| `index.progress` | `IndexProgress` | subscribers |
| `index.changed` | `IndexInfo` | subscribers |
| `ui.focus` | `UIOpenParams` | app subscribers |
| `notice` | `Notice` | subscribers |
| `screen` | `ScreenState` (`stopped` when it ended) | subscribers |

## Session events

A session log is the ordered list of `SessionEvent{seq, ts, kind, data}`.
`seq` starts at 1 and only grows. A client applies events in order and
remembers the last `seq`; reattaching with that `since` resumes without gaps.
A replay that does not fit one frame comes in pages: while the result has
`more`, the client attaches again with `since` set to the last event's `seq`.
The connection receives live `session.event`s only after the last page.

`writing.check` always uses the built-in checker for `engine:"local"`, regardless
of language. `auto` checks likely English on this computer and uses the model
for other languages when a provider is configured, otherwise it checks locally.
`model` always uses the model. Dialects are `us`, `uk`, `ca`, `au` and `in`.
Issue offsets are UTF-16 units, including for text with emoji. Categories in
`off` suppress matching issues. `writing.words` returns `{words:[...]}`.
Add and remove accept `{word:"..."}` and return the updated dictionary.
Words keep their typed casing, are deduplicated case-insensitively with the
newest spelling kept, and are accepted in every English dialect. Up to 5,000
words are saved privately in `words.txt` in Ryoni's data directory.
These writing methods are open to bar, CLI and Hub.

`glance` takes `session`, `mode`, `question`, `text`, `images`, `language`,
`source`, `target`, `model`, `local` and string-valued `options`.
Modes are `explain`, `ask`, `read`, `translate`, `summarize`, `deepread`,
`solve`, `learn`, `define`, `rewrite`, `tone`, `fluent`, `humanize`,
`reactions`, `reply` and `aicheck`. Options select each mode's style, lens,
form, count, audience or tone; `voice:"on"` uses the saved writing voice.
Without `session` it creates a temporary Ask with origin `sight`, and with one
it continues that conversation. Origins are `app`, `bar`, `cli`, `terminal`,
`fix`, `import`, `team` and `sight`.

A capture uses a short mode prompt without tools or memory
recall, routing to `model`, else light work on the smallest local model that
fits. `local:true` keeps it to models on this computer. No picture-capable
route produces `no_vision` with the provider guidance.

Model events also carry `local` and `engine`, so a capture can show where its
answer came from. Keeping a temporary session with `session.fork` copies its
runtime-directory images into Ryoni's data directory before keeping the log.
Oversized images are downscaled below 8 MiB without changing their shape.

An Agent session reports its `model`, `mode` and `options` when it is created,
without a prompt: its mode is its approvals value, and its options are the
model's knobs (`effort` on a model with reasoning) plus `plan`, Plan first,
which keeps it on read-only tools and a todo list until the user approves the
plan. A session made before the native engine keeps its log; its next prompt
starts a fresh engine transcript and says so in a `notice`. The subscribe
`Snapshot` carries `local`, Ryoni's own models and runtime.

| Kind | Data type |
|---|---|
| `user` | `UserData` |
| `text`, `thought` | `TextData` (append `delta` to message `message`) |
| `tool` | `ToolData` (merge by `call`; `agents` are the subagents a call runs, `parent` the call a subagent's call belongs to) |
| `permission` | `PermissionData` |
| `permission_resolved` | `PermissionResolvedData` |
| `plan` | `PlanData` (replaces the plan) |
| `terminal` | `TerminalData` (append `delta` to terminal `terminal`) |
| `turn_start` | `TurnStartData` |
| `turn_end` | `TurnEndData` |
| `error` | `ErrorData` |
| `model`, `mode` | `ChoiceData` |
| `options` | `OptionsData` (replaces the options) |
| `commands` | `CommandsData` |
| `answer` | `AnswerData` |
| `title` | `TitleData` |
| `goal` | `GoalData` (the goal as it now stands) |
| `compare` | `CompareStartResult` (`id`, `source`, `seq`, `lanes`; an empty id and lanes clear the comparison at `seq`) |
| `notice` | `NoticeData` (one quiet transcript line; `kind` is `fresh`, `limit`, `loop`, `plan`, `fork` or `child`) |

Comparison lanes are independent temporary sessions. The source conversation
records the comparison event so reattaching restores its lanes.

## Chats on onid

While Oni answers, `conn.Chats` keeps two connections to onid's admin
socket, dialled through `ryoku/oni/client` so onid knows the app: one for
commands and one holding `chat.feed`. It reads `chat.list` once the feed is
running and hands the chats to the store, which shows them in place of the
preview daemon's plain Ask and Agent sessions (sessions bound to a project,
worktree or task stay). `SessionInfo.harness` marks a chat. The session
methods map to chat ops:

| Session method | Chat op |
|---|---|
| `session.new` (no project, worktree or task) | `chat.new` (`harness`, `kind`, `cwd`, `model`, `mode`, `title`, `origin`, `temporary`) |
| `session.attach` | `chat.attach`, page by page from the transcript's last `seq` |
| `session.prompt` | `chat.prompt` (a `run` is refused; `links` go along) |
| `session.fork` | `chat.fork` (`seq`, `mode`, `title`, `cwd`) |
| `session.cancel`, `stop`, `read`, `delete`, `rename` | `chat.cancel`, `stop`, `read`, `delete`, `rename` |
| `session.permission` | `chat.permission` (onid takes it only from the app) |
| `session.set_model`, `set_mode`, `set_option` | `chat.set_model`, `set_mode`, `set_option` |
| `session.queue`, `unqueue`, `steer` | kept by the app: a queued message is sent with `chat.prompt` once the chat is idle; steer cancels the turn first |

Other session methods answer `unsupported` for a chat. The feed's
`chat.event` is a `session.event`, `chat.info` a `session.info` (onid's
`starting` reads as `idle` with an activity line, since a message waits for
the harness), and `chat.removed` drops the chat. An event whose `seq` is not
one past the transcript's last, or a `chat.gap`, makes the app attach again
from that last `seq`. A chat's model list is the harness's own (`model`
events, or `harness.models` before the chat exists); a harness whose ACP
program is missing is listed with what to install and cannot be picked.

## Work on onid

`conn.Work` rides the chats link's command connection and maps the project,
worktree and git methods the Work place uses onto onid's `work.*` ops. It asks
nothing of onid while Oni is off and never polls: a page asks when it is shown
or after an action. The first call on a connection reads `work.projects`; an
onid that answers `unsupported` (an older one, or the Oni demo) leaves Work to
the preview daemon.

| Method | Work op |
|---|---|
| `projects.list`, `add`, `remove` | `work.projects`, `work.project.add`, `work.project.remove` |
| `projects.watch` | answered at once; onid sends no git events |
| `worktrees.list` | `work.checkouts` |
| `worktrees.create` | `work.worktree.create` (`mode`: `new-branch`, `existing-branch` or `detached`; `branch`, `base`, `copyEnv`) |
| `worktrees.remove` | `work.worktree.remove` (`force`; `deleteBranch` answers `unsupported`: the branch stays) |
| `worktrees.locate` | the deepest checkout of any project holding a folder, from `work.projects` and `work.checkouts` |
| `git.status` | `work.status` (`base`: everything since the checkout left it) |
| `git.diff` | `work.diff` (uncommitted, or since `from` in mode `base`; any other mode answers `unsupported`) |
| `git.log` | `work.log` |
| `git.branches` | `work.branches` |
| `git.checkout` | `work.switch` (`create` makes the branch) |

Every other project, worktree and git method, among them staging, commit,
push, fetch, pull and merge, answers `unsupported` ("Oni does not offer this
for your projects."). Review comments are not on the wire: the window keeps
them until they are sent to the chat as one message.
