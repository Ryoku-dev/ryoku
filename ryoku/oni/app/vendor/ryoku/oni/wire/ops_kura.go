package wire

const (
	// OpKuraNames returns the names and bindings of stored items, never their values.
	OpKuraNames = "kura.names"
	// OpUseHTTP sends an HTTP request with a stored credential attached by Kura and streams the response.
	OpUseHTTP = "use.http"
	// OpUseRun runs a bound program with stored variables in its environment and streams its output.
	OpUseRun = "use.run"
	// OpUseFill types a stored login into the focused window once it is approved.
	OpUseFill = "use.fill"

	// OpKuraState returns whether Kura exists, is locked and is running.
	OpKuraState = "kura.state"
	// OpKuraLock locks Kura and forgets its data key.
	OpKuraLock = "kura.lock"
	// OpKuraUnlockPrompt opens Kura's unlock window and returns when it closes.
	OpKuraUnlockPrompt = "kura.unlockPrompt"

	// OpKuraInit creates Kura with a passphrase and returns its recovery code once.
	OpKuraInit = "kura.init"
	// OpKuraUnlock unlocks Kura with the passphrase or the recovery code.
	OpKuraUnlock = "kura.unlock"
	// OpKuraAuth proves the passphrase on this connection without changing the lock.
	OpKuraAuth = "kura.auth"
	// OpKuraPassphrase replaces the passphrase.
	OpKuraPassphrase = "kura.passphrase"
	// OpKuraRecovery replaces the recovery code and returns the new one once.
	OpKuraRecovery = "kura.recovery"
	// OpKuraAutoUnlock turns unlocking at login through the login keyring on or off.
	OpKuraAutoUnlock = "kura.autoUnlock"
	// OpKuraOptions returns when Kura locks itself.
	OpKuraOptions = "kura.options"
	// OpKuraOptionsSet changes when Kura locks itself.
	OpKuraOptionsSet = "kura.options.set"
	// OpKuraItems returns stored items that match a kind, a set and a search, without values.
	OpKuraItems = "kura.items"
	// OpKuraItemPut saves an item, keeping each stored field the input leaves nil.
	OpKuraItemPut = "kura.item.put"
	// OpKuraItemRemove deletes an item.
	OpKuraItemRemove = "kura.item.remove"
	// OpKuraItemReveal returns one field of an item when the request carries the right passphrase.
	OpKuraItemReveal = "kura.item.reveal"
	// OpKuraSets returns every set of variables.
	OpKuraSets = "kura.sets"
	// OpKuraSetPut saves a set.
	OpKuraSetPut = "kura.set.put"
	// OpKuraSetRemove deletes a set.
	OpKuraSetRemove = "kura.set.remove"
	// OpKuraImportEnv stores the variables of an env file's text.
	OpKuraImportEnv = "kura.importEnv"
	// OpKuraExportRefs returns an env file that names a set's variables without their values.
	OpKuraExportRefs = "kura.exportRefs"
	// OpKuraGrants returns the permissions earlier use approvals gave.
	OpKuraGrants = "kura.grants"
	// OpKuraGrantRevoke takes back one permission a use approval gave.
	OpKuraGrantRevoke = "kura.grant.revoke"
	// OpKuraGrantAdd gives a bot, ahead of its runs, the use of an item
	// for its bindings of one kind; only the person, on a connection that
	// proved the passphrase, can.
	OpKuraGrantAdd = "kura.grant.add"
	// OpKuraEvents returns the record of every use, unlock and change.
	OpKuraEvents = "kura.events"
)

// NameEntry is an item as an agent may see it.
type NameEntry struct {
	Name     string   `json:"name"`
	Kind     string   `json:"kind"`
	Set      string   `json:"set"`
	Hosts    []string `json:"hosts"`
	Programs []string `json:"programs"`
	Windows  []string `json:"windows"`
}

// KuraNamesResult lists items, or none while Kura is locked.
type KuraNamesResult struct {
	Locked bool        `json:"locked"`
	Items  []NameEntry `json:"items"`
}

// UseHTTPArgs describes the request; when Body is true, I frames and a C
// frame carry the request body.
type UseHTTPArgs struct {
	Item   string              `json:"item"`
	Method string              `json:"method"`
	URL    string              `json:"url"`
	Header map[string][]string `json:"header,omitempty"`
	Body   bool                `json:"body"`
}

// HeadEvent carries the response status and headers before O frames carry its body.
type HeadEvent struct {
	Status int                 `json:"status"`
	Header map[string][]string `json:"header,omitempty"`
}

// UseHTTPResult is the status and how many body bytes were relayed.
type UseHTTPResult struct {
	Status int   `json:"status"`
	Bytes  int64 `json:"bytes"`
}

// EnvRef puts item Item into the environment as Name.
type EnvRef struct {
	Name string `json:"name"`
	Item string `json:"item"`
}

// UseRunArgs is the program and the items to give it; meta carries the
// working directory, the caller's environment and the terminal size, and I
// frames with a closing C frame carry stdin. EnvText is the text of a file
// of NAME=oni://... references, which the caller reads itself: the keeper
// never opens a path a caller names.
type UseRunArgs struct {
	Env     []EnvRef `json:"env"`
	Set     string   `json:"set"`
	EnvText string   `json:"envText"`
	Argv    []string `json:"argv"`
	TTY     bool     `json:"tty"`
}

// UseRunResult is the program's exit status.
type UseRunResult struct {
	Exit int `json:"exit"`
}

// Fields use.fill and kura.item.reveal name. FieldCode types or reveals a
// login's current one-time code; FieldSeed reveals the seed the codes are
// made from, which only kura.item.reveal accepts.
const (
	FieldUsername = "username"
	FieldPassword = "password"
	FieldCode     = "code"
	FieldSeed     = "seed"
	FieldBoth     = "both"
	FieldValue    = "value"
)

// UseFillArgs names the login and what to type.
type UseFillArgs struct {
	Login string `json:"login"`
	Field string `json:"field"`
}

// KuraState is Kura as everyone may see it. Pid is the keeper's process id
// as the control role knows it (0 while the keeper is not running): a client
// that is about to send the passphrase checks that the process answering on
// Kura's socket is that one. FromBackup is true when the main file could not
// be read and Kura opened its backup copy. Changed is empty while the file is
// the one this machine last saved; otherwise it is one of the KuraChanged
// words, and Kura asks for the passphrase instead of opening at login.
type KuraState struct {
	Exists        bool   `json:"exists"`
	Locked        bool   `json:"locked"`
	AutoUnlock    bool   `json:"autoUnlock"`
	Running       bool   `json:"running"`
	LockOnScreen  bool   `json:"lockOnScreen"`
	LockOnSuspend bool   `json:"lockOnSuspend"`
	PromptOpen    bool   `json:"promptOpen"`
	FromBackup    bool   `json:"fromBackup,omitempty"`
	Changed       string `json:"changed,omitempty"`
	Items         int    `json:"items"`
	IdleMinutes   int    `json:"idleMinutes"`
	Pid           int    `json:"pid"`
}

// What KuraState.Changed says about the store file.
const (
	KuraChangedOther = "other" // another store than the one last opened here
	KuraChangedOlder = "older" // an earlier save than the last one made here
)

// PassphraseArgs carries the passphrase.
type PassphraseArgs struct {
	Passphrase string `json:"passphrase"`
}

// RecoveryResult carries a recovery code shown once.
type RecoveryResult struct {
	Recovery string `json:"recovery"`
}

// KuraUnlockArgs carries the passphrase or the recovery code.
type KuraUnlockArgs struct {
	Passphrase string `json:"passphrase"`
	Recovery   string `json:"recovery"`
}

// KuraPassphraseArgs replaces Current with Next.
type KuraPassphraseArgs struct {
	Current string `json:"current"`
	Next    string `json:"next"`
}

// KuraAutoUnlockArgs turns the keyring slot on or off; the passphrase proves the person.
type KuraAutoUnlockArgs struct {
	On         bool   `json:"on"`
	Passphrase string `json:"passphrase"`
}

// KuraOptions says when Kura locks itself; zero idle minutes means never.
type KuraOptions struct {
	LockOnScreen  bool `json:"lockOnScreen"`
	LockOnSuspend bool `json:"lockOnSuspend"`
	IdleMinutes   int  `json:"idleMinutes"`
}

// KuraOptionsSetArgs is the options to save.
type KuraOptionsSetArgs struct {
	Options KuraOptions `json:"options"`
}

// Attach says how a credential goes onto a request.
type Attach struct {
	Type   string `json:"type"`
	Name   string `json:"name"`
	Prefix string `json:"prefix"`
}

// Binding says where an item may be used without the passphrase.
type Binding struct {
	ID           string   `json:"id"`
	Kind         string   `json:"kind"`
	Host         string   `json:"host"`
	PathPrefix   string   `json:"pathPrefix"`
	Program      string   `json:"program"`
	AppID        string   `json:"appId"`
	Title        string   `json:"title"`
	Mode         string   `json:"mode"`
	Methods      []string `json:"methods"`
	Attach       Attach   `json:"attach"`
	AllowHTTP    bool     `json:"allowHttp"`
	AllowPrivate bool     `json:"allowPrivate"`
	Pinned       bool     `json:"pinned"`
}

// Item is a stored item without its value.
type Item struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`
	Name     string    `json:"name"`
	Set      string    `json:"set"`
	Provider string    `json:"provider"`
	Note     string    `json:"note"`
	Username string    `json:"username"`
	HasCode  bool      `json:"hasCode"`
	Created  int64     `json:"created"`
	Updated  int64     `json:"updated"`
	LastUsed int64     `json:"lastUsed"`
	Uses     int       `json:"uses"`
	Size     int       `json:"size"`
	Bindings []Binding `json:"bindings"`
}

// ItemInput is an item to save; a nil secret field keeps the stored one.
type ItemInput struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`
	Name     string    `json:"name"`
	Set      string    `json:"set"`
	Provider string    `json:"provider"`
	Note     string    `json:"note"`
	Value    *string   `json:"value,omitempty"`
	Username *string   `json:"username,omitempty"`
	Password *string   `json:"password,omitempty"`
	CodeSeed *string   `json:"codeSeed,omitempty"`
	Bindings []Binding `json:"bindings"`
}

// KuraItemsArgs filters the item list.
type KuraItemsArgs struct {
	Kind  string `json:"kind"`
	Set   string `json:"set"`
	Query string `json:"query"`
}

// KuraItemsResult is the matching items.
type KuraItemsResult struct {
	Items []Item `json:"items"`
}

// KuraItemPutArgs is the item to save.
type KuraItemPutArgs struct {
	Item ItemInput `json:"item"`
}

// KuraItemRevealArgs names the item, the field and the passphrase that unlocks it.
type KuraItemRevealArgs struct {
	ID         string `json:"id"`
	Passphrase string `json:"passphrase"`
	Field      string `json:"field"`
}

// KuraItemRevealResult is the one value revealed. ValidFor is how many
// seconds a one-time code stays valid, 0 for every other field.
type KuraItemRevealResult struct {
	Value    string `json:"value"`
	ValidFor int    `json:"validFor"`
}

// Set groups variables for a project directory.
type Set struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Path  string `json:"path"`
	Items int    `json:"items"`
}

// KuraSetsResult is every set.
type KuraSetsResult struct {
	Sets []Set `json:"sets"`
}

// KuraSetPutArgs is the set to save.
type KuraSetPutArgs struct {
	Set Set `json:"set"`
}

// KuraImportEnvArgs is env file text to store into a set.
type KuraImportEnvArgs struct {
	Text      string `json:"text"`
	Set       string `json:"set"`
	Overwrite bool   `json:"overwrite"`
}

// KuraImportEnvResult counts what the import did and names what it stored.
type KuraImportEnvResult struct {
	Added   int      `json:"added"`
	Updated int      `json:"updated"`
	Skipped int      `json:"skipped"`
	Names   []string `json:"names"`
}

// KuraExportRefsArgs names the set to export.
type KuraExportRefsArgs struct {
	Set string `json:"set"`
}

// KuraGrant is a permission a use approval left behind. Requester names
// who was asking when it was given, as the approval showed it.
type KuraGrant struct {
	ID        string `json:"id"`
	Item      string `json:"item"`
	Kind      string `json:"kind"`
	Target    string `json:"target"`
	Scope     string `json:"scope"`
	Requester string `json:"requester"`
	Created   int64  `json:"created"`
	// Expires is when the grant ends, in Unix milliseconds; 0 is never.
	Expires int64 `json:"expires,omitempty"`
}

// KuraGrantAddArgs give Requester (a bot, "bot:<id>") the use of Item (its
// id or name) for Kind http or run at Target, one of the item's bindings
// for that kind as kura.grants names it, or at each of them when Target
// is empty. Expires is Unix milliseconds, 0 for no end. A fill is approved
// for the window it types into, so it is never granted ahead.
type KuraGrantAddArgs struct {
	Item      string `json:"item"`
	Kind      string `json:"kind"`
	Requester string `json:"requester"`
	Target    string `json:"target,omitempty"`
	Expires   int64  `json:"expires,omitempty"`
}

// LinkGrantsArgs name the requester whose grants are listed.
type LinkGrantsArgs struct {
	Requester string `json:"requester"`
}

// LinkGrantRevokeArgs take back grant ID, which must be Requester's.
type LinkGrantRevokeArgs struct {
	ID        string `json:"id"`
	Requester string `json:"requester"`
}

// KuraGrantsResult is every grant.
type KuraGrantsResult struct {
	Grants []KuraGrant `json:"grants"`
}

// KuraEvent records one use, unlock or change; it never holds a value.
type KuraEvent struct {
	Time      int64  `json:"time"`
	Item      string `json:"item"`
	Kind      string `json:"kind"`
	Target    string `json:"target"`
	Requester string `json:"requester"`
	Verdict   string `json:"verdict"`
	Outcome   string `json:"outcome"`
	Note      string `json:"note"`
}

// EventsArgs pages events backwards from Before.
type EventsArgs struct {
	Limit  int   `json:"limit"`
	Before int64 `json:"before"`
}

// KuraEventsResult is one page of events, newest first.
type KuraEventsResult struct {
	Events []KuraEvent `json:"events"`
}
