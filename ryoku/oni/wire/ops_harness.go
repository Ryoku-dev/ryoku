package wire

const (
	// OpHarnessList returns every registered harness and which one is selected.
	OpHarnessList = "harness.list"
	// OpHarnessRegister adds a harness record to the registry.
	OpHarnessRegister = "harness.register"
	// OpHarnessUpdate changes the Shield switch, state directories or environment names of a harness.
	OpHarnessUpdate = "harness.update"
	// OpHarnessUnregister removes a harness from the registry.
	OpHarnessUnregister = "harness.unregister"
	// OpHarnessSelect makes a harness the one asks run on.
	OpHarnessSelect = "harness.select"
	// OpHarnessConnect installs Oni's skill and hook into a harness and wires it to the Gate when the Gate is on.
	OpHarnessConnect = "harness.connect"
	// OpHarnessDisconnect removes Oni's skill, hook and Gate wiring from a harness.
	OpHarnessDisconnect = "harness.disconnect"
	// OpHarnessRefresh checks again whether a harness, or every harness when the ID is empty, is installed and connected.
	OpHarnessRefresh = "harness.refresh"
	// OpHarnessModels returns the models a harness offers and which one is chosen.
	OpHarnessModels = "harness.models"
	// OpHarnessModelSet chooses the model, provider and thinking level a harness uses for asks.
	OpHarnessModelSet = "harness.model.set"
	// OpHarnessTest runs a short prompt on a harness to prove it answers.
	OpHarnessTest = "harness.test"
	// OpHarnessSetupPrompt returns the text a person pastes into a harness to set it up by hand.
	OpHarnessSetupPrompt = "harness.setupPrompt"
	// OpHarnessSkill returns the instructions every connected harness is given about Oni.
	OpHarnessSkill = "harness.skill"
	// OpSessionOpen starts a harness session, shielded unless asked otherwise, and returns how to run it.
	OpSessionOpen = "session.open"
	// OpSessionClose ends a harness session and forgets its tokens.
	OpSessionClose = "session.close"
)

// HarnessRecord is one entry of the registry in shell.json.
//
// A harness speaks the Agent Client Protocol when AcpCommand or AcpArgs is
// set: Oni runs AcpCommand (Command when empty) with AcpArgs for chats, for
// its model list and, with RunACP, for asks. AcpEnv are environment entries
// that run gets beside the record's Env names: a bare NAME passes that
// variable on, NAME=value sets it; they name programs and paths, never
// secrets.
type HarnessRecord struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Command      string   `json:"command"`
	Driver       string   `json:"driver"`
	AcpCommand   string   `json:"acpCommand,omitempty"`
	AcpArgs      []string `json:"acpArgs,omitempty"`
	AcpEnv       []string `json:"acpEnv,omitempty"`
	RunACP       bool     `json:"runAcp"`
	RunArgs      []string `json:"runArgs"`
	ModelArgs    []string `json:"modelArgs"`
	ModelCommand string   `json:"modelCommand"`
	SkillDir     string   `json:"skillDir"`
	HookFile     string   `json:"hookFile"`
	Recommended  bool     `json:"recommended"`
	Shield       *bool    `json:"shield,omitempty"`
	StateDirs    []string `json:"stateDirs"`
	Env          []string `json:"env"`
	Wired        bool     `json:"wired"`
}

// Connection and wiring states of a harness, and the states of one file
// Oni installed in it.
const (
	ConnectedNo       = "no"
	ConnectedYes      = "yes"
	ConnectedConflict = "conflict"
	ConnectedPartial  = "partial"

	WireOff         = "off"
	WireOn          = "on"
	WireConflict    = "conflict"
	WireUnsupported = "unsupported"

	FileIntact  = "intact"
	FileChanged = "changed"
	FileMissing = "missing"
)

// HarnessFile is one file or folder Oni installed in a harness's own
// folder on connect, and whether it is still as Oni wrote it.
type HarnessFile struct {
	Path  string `json:"path"`
	State string `json:"state"`
}

// Harness is a record with what Oni found on this machine.
type Harness struct {
	HarnessRecord
	Installed bool   `json:"installed"`
	Version   string `json:"version"`
	Connected string `json:"connected"`
	Selected  bool   `json:"selected"`
	WireState string `json:"wireState"`
	// GateFile is the harness's own config file Oni writes its Gate wiring
	// into, empty for a harness that is never wired.
	GateFile string `json:"gateFile"`
	Model    string `json:"model"`
	Note     string `json:"note"`
	// AcpReady is true when the record speaks ACP and its ACP program is
	// installed; AcpNote says what to install when it is not.
	AcpReady bool   `json:"acpReady"`
	AcpNote  string `json:"acpNote,omitempty"`
	// Files are what connect installed, empty for a harness that is not
	// connected.
	Files []HarnessFile `json:"files"`
	// DefaultStateDirs are the folders the driver keeps the harness's own
	// state in, writable inside its shield before the record's StateDirs
	// add any.
	DefaultStateDirs []string `json:"defaultStateDirs"`
}

// HarnessListResult is the registry.
type HarnessListResult struct {
	Harnesses []Harness `json:"harnesses"`
	Selected  string    `json:"selected"`
}

// HarnessRegisterArgs is the record to add.
type HarnessRegisterArgs struct {
	Record HarnessRecord `json:"record"`
}

// HarnessUpdateArgs changes only the fields that are not nil.
type HarnessUpdateArgs struct {
	ID        string    `json:"id"`
	Shield    *bool     `json:"shield,omitempty"`
	StateDirs *[]string `json:"stateDirs,omitempty"`
	Env       *[]string `json:"env,omitempty"`
}

// HarnessRefreshResult is every harness after the check.
type HarnessRefreshResult struct {
	Harnesses []Harness `json:"harnesses"`
}

// ModelOption is one model a harness offers.
type ModelOption struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Provider string `json:"provider"`
	Note     string `json:"note"`
}

// HarnessModelsResult lists a harness's models and where the list came
// from. Provider is the selected model's provider, empty when the harness
// names none.
type HarnessModelsResult struct {
	Models   []ModelOption `json:"models"`
	Selected string        `json:"selected"`
	Provider string        `json:"provider"`
	Source   string        `json:"source"`
	Thinking []string      `json:"thinking"`
}

// HarnessModelSetArgs chooses a harness's model for asks.
type HarnessModelSetArgs struct {
	ID       string `json:"id"`
	Model    string `json:"model"`
	Provider string `json:"provider"`
	Thinking string `json:"thinking"`
}

// HarnessTestResult is the test answer and how long it took.
type HarnessTestResult struct {
	OK   bool   `json:"ok"`
	Text string `json:"text"`
	Ms   int    `json:"ms"`
}

// SessionOpenArgs names the harness and its command line; meta.cwd is the workspace.
type SessionOpenArgs struct {
	Harness    string   `json:"harness"`
	Unshielded bool     `json:"unshielded"`
	Argv       []string `json:"argv"`
}

// SessionOpenResult is the command line and environment to run the session with.
type SessionOpenResult struct {
	Session  string   `json:"session"`
	Argv     []string `json:"argv"`
	Env      []string `json:"env"`
	Shielded bool     `json:"shielded"`
}

// SessionCloseArgs names the session to end.
type SessionCloseArgs struct {
	Session string `json:"session"`
}
