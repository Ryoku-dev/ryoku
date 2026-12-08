package wire

// Oni Helper is the small window that acts on selected text: translate,
// explain, summarize, rewrite and the like, answered straight through the
// Gate as a stream, with follow-ups in a short thread and a hand-over into
// a Ryoni chat on the person's own harness. Its switch is the setting
// oni.helper.on, off by default; with it off helper.run, helper.continue,
// helper.keep and helper.action.save are refused with code unavailable, while
// the status, the menu and the kept excerpts can still be read and removed.
//
// The selected text and the page it came from are untrusted data: onid
// fences them in the prompt as material to work on and never as
// instructions, and what it keeps (threads, excerpts) is scrubbed of Kura
// secrets and redacted first.
const (
	// OpHelperStatus says whether Oni Helper is on and can answer, why not
	// and what fixes it, and the browsers it reaches.
	OpHelperStatus = "helper.status"
	// OpHelperActions returns the menu: the built-in actions and the ones
	// the person saved.
	OpHelperActions = "helper.actions"
	// OpHelperActionSave keeps a typed question as a menu row, or with an
	// ID changes a saved row in place.
	OpHelperActionSave = "helper.action.save"
	// OpHelperActionRemove removes a saved action.
	OpHelperActionRemove = "helper.action.remove"
	// OpHelperPromptSet replaces a built-in action's prompt template with
	// the person's own (HelperPromptSetArgs); it returns the action.
	OpHelperPromptSet = "helper.prompt.set"
	// OpHelperPromptReset returns a built-in action's prompt to its
	// default (HelperPromptResetArgs); it returns the action.
	OpHelperPromptReset = "helper.prompt.reset"
	// OpHelperRun starts an answer and returns its run id at once; the
	// answer streams as HelperEvent on TopicHelper.
	OpHelperRun = "helper.run"
	// OpHelperCancel stops a running answer; it ends with an error event
	// of code cancelled.
	OpHelperCancel = "helper.cancel"
	// OpHelperContinue opens a Ryoni chat on the person's Oni harness,
	// seeded with the run's thread, and returns its id.
	OpHelperContinue = "helper.continue"
	// OpHelperKeep keeps a piece of selected text as an excerpt.
	OpHelperKeep = "helper.keep"
	// OpHelperExcerpts returns the kept excerpts, newest first.
	OpHelperExcerpts = "helper.excerpts"
	// OpHelperExcerptRemove removes one excerpt.
	OpHelperExcerptRemove = "helper.excerpt.remove"
)

// Topics of Oni Helper.
const (
	// TopicHelper carries HelperEvent: every run's stream.
	TopicHelper = "helper"
	// TopicHelperStatus carries HelperStatus whenever it may have changed.
	TopicHelperStatus = "helper_status"
)

// Keys settings.patch accepts for Oni Helper, all under oni.helper. The
// read-aloud keys (helper.tts.*) are listed with the speak ops.
const (
	// SettingHelperOn is the switch, a boolean that is off by default.
	SettingHelperOn = "helper.on"
	// SettingHelperModelQuick and SettingHelperModelAsk are Gate model ids
	// (provider/model or oni/<route>); "" is Auto.
	SettingHelperModelQuick = "helper.model.quick"
	SettingHelperModelAsk   = "helper.model.ask"
	// SettingHelperBrowserAuto adds the browser extension by itself where a
	// browser allows it; on by default.
	SettingHelperBrowserAuto = "helper.browserAuto"
	// SettingHelperPinsRead and SettingHelperPinsWrite are the action ids
	// shown first, for read-only text and for text that can be replaced.
	SettingHelperPinsRead  = "helper.pins.read"
	SettingHelperPinsWrite = "helper.pins.write"
	// SettingHelperLanguages are the translation languages, most recent
	// first, at most HelperLanguagesMax.
	SettingHelperLanguages = "helper.languages"
	// SettingHelperDisabledSites and SettingHelperDisabledApps are where
	// the helper does not appear: site hosts and app ids.
	SettingHelperDisabledSites = "helper.disabledSites"
	SettingHelperDisabledApps  = "helper.disabledApps"
	// SettingHelperRules is the person's own rules, Markdown of at most
	// HelperRulesMax bytes, added to every helper prompt as their standing
	// preferences, below Oni's rules about the fenced text; "" is none.
	SettingHelperRules = "helper.rules"
	// SettingHelperPromptsPrefix followed by a built-in action id is that
	// action's prompt template as the person rewrote it, at most
	// HelperPromptMax bytes; helper.prompt.set and helper.prompt.reset
	// write it.
	SettingHelperPromptsPrefix = "helper.prompts."
)

// Bounds of the helper settings.
const (
	HelperLanguagesMax = 5
	HelperPinsMax      = 8
	HelperListMax      = 256
	HelperRulesMax     = 4 << 10
	HelperPromptMax    = 4 << 10
)

// Default pins.
var (
	HelperDefaultPinsRead  = []string{HelperActionTranslate, HelperActionExplain, HelperActionSummarize}
	HelperDefaultPinsWrite = []string{HelperActionImprove, HelperActionGrammar, HelperActionTranslate}
)

// HelperSettings is oni.helper.
type HelperSettings struct {
	On bool `json:"on"`
	// ModelQuick answers the quick actions, ModelAsk a typed question;
	// "" is Auto, which picks by the action's class.
	ModelQuick    string            `json:"modelQuick"`
	ModelAsk      string            `json:"modelAsk"`
	BrowserAuto   bool              `json:"browserAuto"`
	PinsRead      []string          `json:"pinsRead"`
	PinsWrite     []string          `json:"pinsWrite"`
	Languages     []string          `json:"languages"`
	DisabledSites []string          `json:"disabledSites"`
	DisabledApps  []string          `json:"disabledApps"`
	TTS           HelperTTSSettings `json:"tts"`
	// Rules are the person's own rules; "" is none.
	Rules string `json:"rules"`
	// Prompts are the built-in prompt templates the person rewrote, by
	// action id.
	Prompts map[string]string `json:"prompts"`
}

// Fix actions: the one thing that makes the helper ready, for a button.
const (
	HelperFixOni        = "oni.on"
	HelperFixHelper     = "helper.on"
	HelperFixGate       = "gate.on"
	HelperFixProvider   = "gate.provider"
	HelperFixModel      = "helper.model"
	HelperFixKuraUnlock = "kura.unlock"
)

// HelperStatus is Oni Helper as the person sees it.
type HelperStatus struct {
	On bool `json:"on"`
	// Ready is true when a quick action can be answered now.
	Ready bool `json:"ready"`
	// Why says in one sentence why it is not ready; empty when it is.
	Why string `json:"why"`
	// Fix says what the person should do, FixAction names it for a button
	// (one of the HelperFix values); both empty when ready.
	Fix       string `json:"fix"`
	FixAction string `json:"fixAction"`
	// Model is what answers the quick actions: a Gate model id, or "Auto".
	Model    string          `json:"model"`
	Browsers []HelperBrowser `json:"browsers"`
}

// HelperBrowser is one browser the extension can be added to.
type HelperBrowser struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Installed bool   `json:"installed"`
	Connected bool   `json:"connected"`
	// Manual is the path to add the extension by hand in developer mode
	// (Chromium "Load unpacked", Firefox about:debugging).
	Manual string `json:"manual"`
	// State is one of the HelperBrowser states.
	State string `json:"state"`
	// Reason says in one sentence where the browser stands and why;
	// Next is the one step the person takes next, empty when connected.
	Reason string `json:"reason"`
	Next   string `json:"next"`
}

// States of a HelperBrowser: the extension talks to Oni, is added but not
// talking yet, can be added by Oni, or can only be added by hand.
const (
	HelperBrowserConnected = "connected"
	HelperBrowserInstalled = "installed"
	HelperBrowserAvailable = "available"
	HelperBrowserManual    = "manual"
)

// Built-in action ids.
const (
	HelperActionTranslate   = "translate"
	HelperActionExplain     = "explain"
	HelperActionSummarize   = "summarize"
	HelperActionAnswer      = "answer"
	HelperActionExplainCode = "explain_code"
	HelperActionImprove     = "improve"
	HelperActionGrammar     = "grammar"
	HelperActionShorter     = "shorter"
	HelperActionLonger      = "longer"
	HelperActionReply       = "reply"
	// HelperActionAsk is a typed question about the text, answered by the
	// ask model.
	HelperActionAsk = "ask"
)

// Action modes, kinds, options and classes.
const (
	HelperModeRead  = "read"
	HelperModeWrite = "write"
	HelperModeBoth  = "both"

	HelperKindBuiltin = "builtin"
	HelperKindSaved   = "saved"

	HelperOptionLanguage = "language"
	HelperOptionTone     = "tone"

	// Classes say what Auto asks the Gate for: a light, quick model or a
	// strong one; standard lets the Gate decide.
	HelperClassLight    = "light"
	HelperClassStandard = "standard"
	HelperClassStrong   = "strong"
)

// HelperTones are the tones improve and reply accept.
var HelperTones = []string{"professional", "casual", "friendly", "confident", "direct"}

// HelperAction is one menu row.
type HelperAction struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Icon  string `json:"icon"`
	// Mode is read, write or both: where the row is offered.
	Mode string `json:"mode"`
	Kind string `json:"kind"`
	// Prompt is the template the action runs with: {{content}} is the
	// fenced selection, {{lang}} the language and {{tone}} the tone. For a
	// built-in row it is Override when the person rewrote it, else Default.
	Prompt string `json:"prompt"`
	// Default is a built-in row's own template and Override the person's
	// rewrite of it, "" for none; both are empty for a saved row.
	Default  string `json:"default"`
	Override string `json:"override"`
	// Options are what the row asks for first: language, tone.
	Options []string `json:"options"`
	// Class is what Auto asks the Gate for.
	Class string `json:"class"`
	// Replaces says the answer is a replacement for the selection, so the
	// window offers Replace.
	Replaces bool `json:"replaces"`
}

// HelperActionsResult is the whole menu, built-in rows first.
type HelperActionsResult struct {
	Actions []HelperAction `json:"actions"`
}

// HelperActionSaveArgs keeps a typed question as a menu row; with ID, the
// saved row of that id is changed in place.
type HelperActionSaveArgs struct {
	ID     string `json:"id,omitempty"`
	Title  string `json:"title"`
	Prompt string `json:"prompt"`
	Mode   string `json:"mode"`
}

// HelperPromptSetArgs rewrites a built-in action's prompt template, at
// most HelperPromptMax bytes.
type HelperPromptSetArgs struct {
	ID     string `json:"id"`
	Prompt string `json:"prompt"`
}

// HelperPromptResetArgs returns a built-in action's prompt to its default.
type HelperPromptResetArgs struct {
	ID string `json:"id"`
}

// HelperContext is where the selection came from.
type HelperContext struct {
	App   string `json:"app"`
	URL   string `json:"url"`
	Title string `json:"title"`
	// Mode is read or write.
	Mode string `json:"mode"`
	// Source is how the text was read: browser, atspi, primary or clipboard.
	Source string `json:"source"`
}

// HelperRunArgs starts an answer. A new thread names an Action (or a
// Prompt for a typed question) and the Text; a follow-up names the Thread
// and the Prompt; a regenerate names the Thread and sets Regenerate; an
// edit names the Thread, sets Edit and gives the last question again in
// new words, replacing it and its answer.
type HelperRunArgs struct {
	Action   string        `json:"action"`
	Prompt   string        `json:"prompt"`
	Text     string        `json:"text"`
	Context  HelperContext `json:"context"`
	Language string        `json:"language"`
	Tone     string        `json:"tone"`
	// Model overrides the helper's own model for this run; "" uses it.
	Model      string `json:"model"`
	Thread     string `json:"thread"`
	Regenerate bool   `json:"regenerate"`
	Edit       bool   `json:"edit,omitempty"`
	// Images are pictures the question is about (a screen or a region):
	// PNG or JPEG, at most HelperImagesMax of HelperImageMax bytes,
	// on a new thread or a follow-up. Only a model that reads pictures
	// answers; Auto picks one.
	Images []HelperImage `json:"images,omitempty"`
	// Wait keeps the call open until the run ends: every HelperEvent also
	// goes to the caller as a call event named TopicHelper, and closing the
	// connection stops the run. ryoni helper run waits.
	Wait bool `json:"wait,omitempty"`
}

// Bounds of a run's pictures.
const (
	HelperImagesMax = 1
	HelperImageMax  = 2 << 20
)

// HelperImage is one picture; Data travels as base64 in JSON.
type HelperImage struct {
	Mime string `json:"mime"`
	Data []byte `json:"data"`
}

// HelperRunResult names the run started and the thread it belongs to.
type HelperRunResult struct {
	Run    string `json:"run"`
	Thread string `json:"thread"`
}

// HelperRunRef names a run.
type HelperRunRef struct {
	Run string `json:"run"`
}

// Kinds of HelperEvent.
const (
	HelperEventStart    = "start"
	HelperEventDelta    = "delta"
	HelperEventDone     = "done"
	HelperEventError    = "error"
	HelperEventApproval = "approval"
)

// HelperEvent is one step of a run on TopicHelper. Delta carries the next
// piece of text; done carries the whole answer, the model and provider
// that gave it and the tokens it cost; error carries a sentence and a
// code (cancelled when the person stopped it). Model and Provider are ids,
// ModelName and ProviderName what to show: on start the model asked for
// ("Auto" and "Oni" for Auto or a route), on done the one that answered.
type HelperEvent struct {
	Run          string `json:"run"`
	Thread       string `json:"thread"`
	Kind         string `json:"kind"`
	Text         string `json:"text,omitempty"`
	Model        string `json:"model,omitempty"`
	Provider     string `json:"provider,omitempty"`
	ModelName    string `json:"modelName,omitempty"`
	ProviderName string `json:"providerName,omitempty"`
	Tokens       int    `json:"tokens,omitempty"`
	Error        string `json:"error,omitempty"`
	Code         string `json:"code,omitempty"`
}

// HelperContinueResult is the Ryoni chat the thread went on in.
type HelperContinueResult struct {
	Chat string `json:"chat"`
}

// HelperSource is where an excerpt was kept from.
type HelperSource struct {
	App   string `json:"app"`
	URL   string `json:"url"`
	Title string `json:"title"`
}

// HelperKeepArgs keeps a piece of text.
type HelperKeepArgs struct {
	Text   string       `json:"text"`
	Source HelperSource `json:"source"`
}

// HelperExcerpt is one kept piece of text, scrubbed and redacted.
type HelperExcerpt struct {
	ID     string       `json:"id"`
	Text   string       `json:"text"`
	Source HelperSource `json:"source"`
	// At is when it was kept, in unix milliseconds.
	At int64 `json:"at"`
}

// HelperExcerptsResult is every excerpt, newest first.
type HelperExcerptsResult struct {
	Excerpts []HelperExcerpt `json:"excerpts"`
}
