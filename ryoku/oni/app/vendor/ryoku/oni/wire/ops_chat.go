package wire

import (
	"encoding/json"
	"time"
)

// Chats are harness conversations onid hosts over the Agent Client
// Protocol: Ryoni (and ryoni chat) talks to onid with the chat.* ops below;
// onid is the only ACP client and runs one harness process per chat. A chat
// outlives the connection that made it and the Ryoni window; it does not
// outlive onid, which leaves it stopped, and the next prompt resumes it.
//
// Every type below has the JSON shape of Ryoni's session protocol
// (app/internal/protocol/session.go): ChatInfo is a SessionInfo, ChatEvent
// a SessionEvent, and the Chat*Data types are its event payloads. Event
// data travels as raw JSON end to end, so the app decodes it with its own
// tolerant types.
const (
	// OpChatNew starts a chat on a harness and returns it at once in the
	// starting state; the harness starts in the background and its model,
	// mode and option events follow on the feed.
	OpChatNew = "chat.new"
	// OpChatList returns chats, newest first.
	OpChatList = "chat.list"
	// OpChatAttach returns a chat and a page of its events after a sequence
	// number, for a window that opens it or fell behind its feed.
	OpChatAttach = "chat.attach"
	// OpChatFeed streams every change to the chats it names (all when it
	// names none) as chat.event, chat.info, chat.removed and chat.gap
	// events until the client goes away. It holds its connection.
	OpChatFeed = "chat.feed"
	// OpChatPrompt sends the person's message as the chat's next turn and
	// returns the turn's number; a chat with a turn running refuses with
	// busy.
	OpChatPrompt = "chat.prompt"
	// OpChatCancel stops the running turn; open permission requests are
	// cancelled with it.
	OpChatCancel = "chat.cancel"
	// OpChatStop ends the chat's harness; the transcript stays and the next
	// prompt resumes the chat.
	OpChatStop = "chat.stop"
	// OpChatDelete stops the chat and removes its transcript and, for an
	// Ask chat, its scratch folder.
	OpChatDelete = "chat.delete"
	// OpChatRename gives the chat a title.
	OpChatRename = "chat.rename"
	// OpChatRead marks the chat's last turn as read.
	OpChatRead = "chat.read"
	// OpChatSetModel chooses the harness's model for the chat.
	OpChatSetModel = "chat.set_model"
	// OpChatSetMode sets how far the chat goes before asking: read-only,
	// ask or auto.
	OpChatSetMode = "chat.set_mode"
	// OpChatSetOption sets one of the harness's other session options.
	OpChatSetOption = "chat.set_option"
	// OpChatPermission answers a permission request shown in a chat. Only
	// the person may call it.
	OpChatPermission = "chat.permission"
	// OpChatFork copies a chat up to a finished turn into a new chat that
	// goes on from there. The copy is exact when the harness can fork its
	// own session (ACP session/fork) at that point, else a recap: a new
	// session whose first message carries a summary of the conversation.
	// The new chat's ForkMode says which it got.
	OpChatFork = "chat.fork"
)

// Events of a chat.feed stream.
const (
	// EventChatEvent carries a ChatEvent.
	EventChatEvent = "chat.event"
	// EventChatInfo carries a ChatInfo whenever a chat's summary changes.
	EventChatInfo = "chat.info"
	// EventChatRemoved carries a ChatRemoved.
	EventChatRemoved = "chat.removed"
	// EventChatGap carries a ChatGap: the feed fell behind and dropped
	// events of that chat; the client attaches again from its last sequence
	// number.
	EventChatGap = "chat.gap"
)

// Chat kinds: an Ask chat works in a scratch folder Oni keeps for it, an
// Agent chat in the person's folder.
const (
	ChatKindAsk   = "ask"
	ChatKindAgent = "agent"
)

// Chat states.
const (
	ChatStarting = "starting"
	ChatIdle     = "idle"
	ChatWorking  = "working"
	// ChatWaiting is a chat whose harness waits for a permission answer.
	ChatWaiting = "waiting"
	// ChatStopped holds no process; the next prompt resumes it.
	ChatStopped = "stopped"
	ChatFailed  = "failed"
)

// Chat modes: how far a chat goes before it asks. read-only lets the
// harness read and search in its folder and refuses everything else, ask
// asks for everything but those reads, auto allows what the harness asks
// for. Oni's own tool approvals apply in every mode.
const (
	ChatModeReadOnly = "read-only"
	ChatModeAsk      = "ask"
	ChatModeAuto     = "auto"
)

// Settings of chats, as settings.patch keys.
const (
	// SettingChatHistory keeps chat transcripts on disk; off makes every new
	// chat behave as temporary.
	SettingChatHistory = "chat.history"
	// SettingChatIdleStop is the minutes a chat's harness may sit with no
	// turn and no open permission before Oni stops it; 0 never stops it.
	SettingChatIdleStop = "chat.idleStopMinutes"
)

// ChatInfo is one chat, in the shape of Ryoni's SessionInfo. onid fills
// every field; Harness names the registered harness it runs on.
//
// Parent, Rel, ForkSeq, ForkTurn, ForkMode and StartedBy are the chat's
// lineage: the chat it came from, how (a fork the person made, or a child
// chat a harness started), the source's event and turn it goes on after,
// whether a fork got an exact copy or a recap, and who started it.
// Children are the chats whose Parent is this one, so a list can nest them.
type ChatInfo struct {
	ID            string     `json:"id"`
	Kind          string     `json:"kind"`
	Title         string     `json:"title"`
	Harness       string     `json:"harness"`
	Model         string     `json:"model,omitempty"`
	Mode          string     `json:"mode,omitempty"`
	Cwd           string     `json:"cwd,omitempty"`
	Origin        string     `json:"origin"`
	State         string     `json:"state"`
	Created       time.Time  `json:"created"`
	Updated       time.Time  `json:"updated"`
	Turns         int        `json:"turns"`
	LastSeq       int64      `json:"lastSeq"`
	LastMessageAt time.Time  `json:"lastMessageAt,omitzero"`
	Preview       string     `json:"preview,omitempty"`
	Pending       int        `json:"pending,omitempty"`
	Alive         bool       `json:"alive,omitempty"`
	Error         string     `json:"error,omitempty"`
	Activity      string     `json:"activity,omitempty"`
	TurnStarted   *time.Time `json:"turnStarted,omitempty"`
	Steps         int        `json:"steps,omitempty"`
	Unread        bool       `json:"unread,omitempty"`
	Temporary     bool       `json:"temporary,omitempty"`
	Parent        string     `json:"parent,omitempty"`
	Rel           string     `json:"rel,omitempty"`
	ForkSeq       int64      `json:"forkSeq,omitempty"`
	ForkTurn      int        `json:"forkTurn,omitempty"`
	ForkMode      string     `json:"forkMode,omitempty"`
	StartedBy     string     `json:"startedBy,omitempty"`
	Children      []string   `json:"children,omitempty"`
	// Bot is the bot whose chat this is: its own chat or one of its runs.
	Bot string `json:"bot,omitempty"`
}

// Lineage of a chat: ChatInfo.Rel, ForkMode and StartedBy.
const (
	// ChatRelFork is a chat the person copied from another at a turn.
	ChatRelFork = "fork"
	// ChatRelChild is a chat a harness started from its own chat with
	// `ryoni tool chat new`.
	ChatRelChild = "child"

	// ChatForkExact is a fork whose harness copied its own session.
	ChatForkExact = "exact"
	// ChatForkRecap is a fork in a new session whose first message carries
	// a bounded recap of the conversation up to the fork.
	ChatForkRecap = "recap"
	// ChatForkAuto asks for an exact copy where the harness can make one
	// and a recap otherwise.
	ChatForkAuto = "auto"

	// ChatByPerson and ChatByAgent say who started a chat.
	ChatByPerson = "person"
	ChatByAgent  = "agent"
)

// ChatEvent is one line of a chat's transcript, in the shape of Ryoni's
// SessionEventData. Seq is onid's, one more than the event before it in
// the same chat.
type ChatEvent struct {
	Session string          `json:"session"`
	Seq     int64           `json:"seq"`
	TS      time.Time       `json:"ts"`
	Kind    string          `json:"kind"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// ChatRemoved names a deleted chat.
type ChatRemoved struct {
	ID string `json:"id"`
}

// ChatGap names a chat whose events the feed dropped.
type ChatGap struct {
	Session string `json:"session"`
}

// Chat event kinds: ChatEvent.Kind.
const (
	ChatEvUser               = "user"
	ChatEvText               = "text"
	ChatEvThought            = "thought"
	ChatEvTool               = "tool"
	ChatEvPermission         = "permission"
	ChatEvPermissionResolved = "permission_resolved"
	ChatEvPlan               = "plan"
	ChatEvTurnStart          = "turn_start"
	ChatEvTurnEnd            = "turn_end"
	ChatEvError              = "error"
	ChatEvModel              = "model"
	ChatEvMode               = "mode"
	ChatEvOptions            = "options"
	ChatEvCommands           = "commands"
	ChatEvTitle              = "title"
	ChatEvNotice             = "notice"
)

// ChatAttachment is a file on this machine sent with a prompt.
type ChatAttachment struct {
	Path string `json:"path"`
	Mime string `json:"mime,omitempty"`
}

// ChatUserData is the data of a user event. Links are the chats the person
// linked into the message, whose summaries went with it; From names the
// chat whose harness sent it, empty when the person did.
type ChatUserData struct {
	Text   string           `json:"text"`
	Images []ChatAttachment `json:"images,omitempty"`
	Links  []string         `json:"links,omitempty"`
	From   string           `json:"from,omitempty"`
}

// ChatTextData is the data of text and thought events: a delta of one
// message.
type ChatTextData struct {
	Message string `json:"message"`
	Delta   string `json:"delta"`
}

// Tool call statuses in ChatToolData.
const (
	ChatToolPending = "pending"
	ChatToolRunning = "running"
	ChatToolDone    = "done"
	ChatToolFailed  = "failed"
)

// ChatToolData is the data of a tool event; later events for the same Call
// overwrite only the fields they carry.
type ChatToolData struct {
	Call      string         `json:"call"`
	Title     string         `json:"title,omitempty"`
	Kind      string         `json:"kind,omitempty"`
	Status    string         `json:"status,omitempty"`
	Input     string         `json:"input,omitempty"`
	Output    string         `json:"output,omitempty"`
	Diff      *ChatDiff      `json:"diff,omitempty"`
	Terminal  string         `json:"terminal,omitempty"`
	Locations []ChatLocation `json:"locations,omitempty"`
}

// ChatDiff is a file change made or proposed by a tool call.
type ChatDiff struct {
	Path      string `json:"path"`
	Old       string `json:"old"`
	New       string `json:"new"`
	Truncated bool   `json:"truncated,omitempty"`
}

// ChatLocation points into a file.
type ChatLocation struct {
	Path string `json:"path"`
	Line int    `json:"line,omitempty"`
}

// ChatPermissionData is the data of a permission event. Request names it
// in chat.permission.
type ChatPermissionData struct {
	Request string                 `json:"request"`
	Call    string                 `json:"call,omitempty"`
	Title   string                 `json:"title"`
	Kind    string                 `json:"kind,omitempty"`
	Input   string                 `json:"input,omitempty"`
	Options []ChatPermissionOption `json:"options"`
}

// ChatPermissionOption is one answer to a permission request; Kind is
// allow_once, allow_always, reject_once or reject_always.
type ChatPermissionOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Kind  string `json:"kind"`
}

// Outcomes and deciders in ChatPermissionResolvedData.
const (
	ChatOutcomeSelected  = "selected"
	ChatOutcomeCancelled = "cancelled"
	ChatByUser           = "user"
	ChatByPolicy         = "policy"
)

// ChatPermissionResolvedData is the data of a permission_resolved event.
type ChatPermissionResolvedData struct {
	Request string `json:"request"`
	Option  string `json:"option,omitempty"`
	Outcome string `json:"outcome"`
	By      string `json:"by,omitempty"`
}

// ChatPlanData is the data of a plan event: the whole current plan.
type ChatPlanData struct {
	Entries []ChatPlanEntry `json:"entries"`
}

// ChatPlanEntry is one step of a plan.
type ChatPlanEntry struct {
	Content  string `json:"content"`
	Status   string `json:"status"`
	Priority string `json:"priority,omitempty"`
}

// ChatTurnStartData is the data of a turn_start event.
type ChatTurnStartData struct {
	Turn int `json:"turn"`
}

// Stop reasons in ChatTurnEndData: the ACP stop reasons, and error.
const (
	ChatStopEnd       = "end_turn"
	ChatStopCancelled = "cancelled"
	ChatStopError     = "error"
)

// ChatTokenUsage counts a turn's tokens as the harness reported them.
type ChatTokenUsage struct {
	Input  int `json:"input"`
	Output int `json:"output"`
}

// ChatTurnEndData is the data of a turn_end event.
type ChatTurnEndData struct {
	Turn  int             `json:"turn"`
	Stop  string          `json:"stop"`
	Usage *ChatTokenUsage `json:"usage,omitempty"`
}

// ChatErrorData is the data of an error event.
type ChatErrorData struct {
	Message string `json:"message"`
	Code    string `json:"code,omitempty"`
}

// ChatChoice is one selectable value.
type ChatChoice struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// ChatChoiceData is the data of model and mode events. A mode event lists
// the chat modes; the harness's own modes, when it has any, are an option.
type ChatChoiceData struct {
	Current string       `json:"current"`
	Options []ChatChoice `json:"options,omitempty"`
	Local   bool         `json:"local"`
	Engine  string       `json:"engine,omitempty"`
}

// ChatSessionOption is one setting the harness offers beside its model.
type ChatSessionOption struct {
	ID       string       `json:"id"`
	Name     string       `json:"name"`
	Category string       `json:"category,omitempty"`
	Current  string       `json:"current"`
	Choices  []ChatChoice `json:"choices,omitempty"`
}

// ChatOptionsData is the data of an options event: every option now.
type ChatOptionsData struct {
	Options []ChatSessionOption `json:"options"`
}

// ChatCommand is a slash command the harness offers.
type ChatCommand struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Hint        string `json:"hint,omitempty"`
}

// ChatCommandsData is the data of a commands event.
type ChatCommandsData struct {
	Commands []ChatCommand `json:"commands"`
}

// ChatTitleData is the data of a title event.
type ChatTitleData struct {
	Title string `json:"title"`
}

// Notice kinds in ChatNoticeData.
const (
	// ChatNoticeFresh: the harness could not reopen its own session, so the
	// chat goes on in a fresh one; the transcript stays.
	ChatNoticeFresh = "fresh"
	// ChatNoticePolicy: the chat's mode refused a permission request.
	ChatNoticePolicy = "policy"
	// ChatNoticeFork: the chat goes on from another chat at a turn.
	ChatNoticeFork = "fork"
	// ChatNoticeChild: the chat's harness started a child chat.
	ChatNoticeChild = "child"
)

// ChatNoticeData is the data of a notice event: one quiet line about what
// Oni did to the chat.
type ChatNoticeData struct {
	Kind string `json:"kind,omitempty"`
	Text string `json:"text"`
}

// ChatNewArgs start a chat. Harness empty means the selected harness; Kind
// empty means ask; Cwd is required for an Agent chat and ignored for an
// Ask chat; Mode empty means ask; Model empty keeps the harness's own.
// Temporary keeps the chat in memory only.
type ChatNewArgs struct {
	Harness   string `json:"harness,omitempty"`
	Kind      string `json:"kind,omitempty"`
	Cwd       string `json:"cwd,omitempty"`
	Model     string `json:"model,omitempty"`
	Mode      string `json:"mode,omitempty"`
	Title     string `json:"title,omitempty"`
	Origin    string `json:"origin,omitempty"`
	Temporary bool   `json:"temporary,omitempty"`
}

// ChatListArgs page the chats: Kind filters, Before (unix milliseconds of
// Updated) continues a page, Limit 0 means 50.
type ChatListArgs struct {
	Kind   string `json:"kind,omitempty"`
	Limit  int    `json:"limit,omitempty"`
	Before int64  `json:"before,omitempty"`
}

// ChatListResult is one page of chats.
type ChatListResult struct {
	Sessions []ChatInfo `json:"sessions"`
}

// ChatAttachArgs ask for chat ID's events after Since; Limit 0 means
// every event up to the page size.
type ChatAttachArgs struct {
	ID    string `json:"id"`
	Since int64  `json:"since,omitempty"`
	Limit int    `json:"limit,omitempty"`
}

// ChatAttachResult is the chat and a page of its events; More says another
// page follows after the last event's Seq.
type ChatAttachResult struct {
	Info   ChatInfo    `json:"info"`
	Events []ChatEvent `json:"events"`
	More   bool        `json:"more"`
}

// ChatFeedArgs name the chats to follow; none follows every chat.
type ChatFeedArgs struct {
	Sessions []string `json:"sessions,omitempty"`
}

// ChatPromptArgs send Text, and pictures at Images, to chat ID. Links name
// other chats (at most three) whose summaries go with the message; linking
// a chat lets this chat's harness read it with `ryoni tool chat read`.
type ChatPromptArgs struct {
	ID     string           `json:"id"`
	Text   string           `json:"text"`
	Images []ChatAttachment `json:"images,omitempty"`
	Links  []string         `json:"links,omitempty"`
}

// ChatPromptResult is the number of the turn the prompt started.
type ChatPromptResult struct {
	Turn int `json:"turn"`
}

// ChatRenameArgs title chat ID.
type ChatRenameArgs struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// ChatSetModelArgs choose a model by the harness's own id for it.
type ChatSetModelArgs struct {
	ID    string `json:"id"`
	Model string `json:"model"`
}

// ChatSetModeArgs set a chat mode.
type ChatSetModeArgs struct {
	ID   string `json:"id"`
	Mode string `json:"mode"`
}

// ChatSetOptionArgs set one harness option by its id.
type ChatSetOptionArgs struct {
	ID     string `json:"id"`
	Option string `json:"option"`
	Value  string `json:"value"`
}

// ChatPermissionArgs answer permission Request of chat ID with the option
// whose id is Option.
type ChatPermissionArgs struct {
	ID      string `json:"id"`
	Request string `json:"request"`
	Option  string `json:"option"`
}

// ChatForkArgs copy chat ID up to the turn holding event Seq (0 means its
// last finished turn) into a new chat. Mode is auto (the default), exact
// (refused when the harness cannot copy its session there) or recap; Title
// empty names the fork after its source; Cwd, for an agent chat, moves the
// fork to another folder, which takes a recap where the harness will not
// fork into it.
type ChatForkArgs struct {
	ID    string `json:"id"`
	Seq   int64  `json:"seq,omitempty"`
	Mode  string `json:"mode,omitempty"`
	Title string `json:"title,omitempty"`
	Cwd   string `json:"cwd,omitempty"`
}

// ChatToolSubjectPrefix starts the subject of every approval to start a
// child chat, so the desktop pop-up and Ryoni can tell those apart.
const ChatToolSubjectPrefix = "ryoni tool chat new ("

// The agent's door to chats is `ryoni tool chat <verb>`, an OpTool argv
// from a harness running in an Oni chat:
//
//	chat new [--title T] [--harness H] [--mode M] -- <task>
//	chat list
//	chat read <id> [--since SEQ] [--limit N]
//	chat send <id> -- <text>
//	chat wait <id> [--timeout SECONDS]
//	chat stop <id>
//
// new asks the person first (tool class chat) and starts a child chat whose
// mode is at most its parent's, with only the task as its first message.
// read works on the chat itself, its parent, its children and the chats
// the person linked into it; send, wait and stop on its children only.
// Results are the types below.

// ChatToolChat is a chat as the agent door shows it.
type ChatToolChat struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	State   string `json:"state"`
	Mode    string `json:"mode"`
	Harness string `json:"harness"`
	Rel     string `json:"rel,omitempty"`
	Parent  string `json:"parent,omitempty"`
	Turns   int    `json:"turns"`
	LastSeq int64  `json:"lastSeq"`
	Error   string `json:"error,omitempty"`
}

// ChatToolListResult is the calling chat's family: its parent, its
// children and the chats linked into it.
type ChatToolListResult struct {
	Self     ChatToolChat   `json:"self"`
	Parent   *ChatToolChat  `json:"parent,omitempty"`
	Children []ChatToolChat `json:"children"`
	Linked   []ChatToolChat `json:"linked"`
}

// Who said a ChatToolMessage.
const (
	ChatToolFromPerson = "person"
	ChatToolFromChat   = "chat"
	ChatToolFromAgent  = "agent"
	ChatToolFromOni    = "oni"
)

// ChatToolMessage is one message of a transcript: what the person (or the
// parent chat's harness) sent, what the harness answered, or a line from
// Oni (an error, a notice, how a turn ended). Seq is its last event.
type ChatToolMessage struct {
	Seq  int64  `json:"seq"`
	From string `json:"from"`
	Text string `json:"text"`
}

// ChatToolReadResult is a page of a chat's messages after the asked
// sequence number; More says another page follows after the last Seq.
type ChatToolReadResult struct {
	Chat     ChatToolChat      `json:"chat"`
	Messages []ChatToolMessage `json:"messages"`
	More     bool              `json:"more"`
}

// ChatToolSendResult is the child and the turn a message started.
type ChatToolSendResult struct {
	Chat ChatToolChat `json:"chat"`
	Turn int          `json:"turn"`
}

// ChatToolWaitResult is a child after a wait: Done when no turn runs and
// no question waits, else the wait ran out; Last is its harness's latest
// answer.
type ChatToolWaitResult struct {
	Chat ChatToolChat `json:"chat"`
	Done bool         `json:"done"`
	Last string       `json:"last,omitempty"`
}
