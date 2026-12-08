package wire

const (
	// OpGateStatus returns whether the Gate is on and listening, and what it serves.
	OpGateStatus = "gate.status"
	// OpGateSet changes the Gate's switch, port, token savers or how long a conversation keeps its model.
	OpGateSet = "gate.set"
	// OpGateProviders returns every model provider the Gate knows.
	OpGateProviders = "gate.providers"
	// OpGateProviderPut saves a provider: a new OpenAI-compatible (or
	// Anthropic or Responses) endpoint when its ID is empty, else the
	// switch, key item, tier and form fields of one the person added, or the
	// switch and address of a local llama.cpp server.
	OpGateProviderPut = "gate.provider.put"
	// OpGateProviderRemove removes a provider the person added, or forgets
	// the switch of a local server (use gate.local.remove to unlist one).
	OpGateProviderRemove = "gate.provider.remove"
	// OpGateModels returns models that match a search, a provider and the abilities asked for.
	OpGateModels = "gate.models"
	// OpGateModelFavourite marks or unmarks a model as a favourite.
	OpGateModelFavourite = "gate.model.favourite"
	// OpGateModelSet saves the person's class and tools settings for one
	// provider/model; a model the provider does not list is added by it.
	OpGateModelSet = "gate.model.set"
	// OpGateModelTestTools sends one request with one dummy tool to a model
	// and keeps whether it called the tool for 24 hours; routing reads it
	// for a model whose listing does not say.
	OpGateModelTestTools = "gate.model.test_tools"
	// OpGateDecider returns the decider settings, whether the router asks
	// it now and why not, the local runtime and the presets.
	OpGateDecider = "gate.decider.get"
	// OpGateDeciderSet saves the decider settings whole.
	OpGateDeciderSet = "gate.decider.set"
	// OpGateDeciderTest judges a text with the rules and the decider, as
	// routing would, without the cache; nothing is routed.
	OpGateDeciderTest = "gate.decider.test"
	// OpGateLocalPut lists a llama.cpp server address, or moves one; an
	// empty ID adds a server.
	OpGateLocalPut = "gate.local.put"
	// OpGateLocalRemove unlists a llama.cpp server.
	OpGateLocalRemove = "gate.local.remove"
	// OpGateLocalDeciderStart starts the local decider now, as routing
	// would on its first decision; it needs the Gate on and a model file.
	OpGateLocalDeciderStart = "gate.local.decider.start"
	// OpGateLocalDeciderStop stops the local decider until it is next needed.
	OpGateLocalDeciderStop = "gate.local.decider.stop"
	// OpGateLocalDeciderDownload downloads a preset decision model, checks
	// its pinned SHA-256 and makes it the local decider's model file; it
	// sends EventDownload as it goes.
	OpGateLocalDeciderDownload = "gate.local.decider.download"
	// OpGateRoutes returns every named route.
	OpGateRoutes = "gate.routes"
	// OpGateRoutePut saves a named route.
	OpGateRoutePut = "gate.route.put"
	// OpGateRouteRemove removes one of the user's own routes.
	OpGateRouteRemove = "gate.route.remove"
	// OpGateClients returns every client allowed to use the Gate.
	OpGateClients = "gate.clients"
	// OpGateClientCreate makes a client and returns its token once.
	OpGateClientCreate = "gate.client.create"
	// OpGateClientPut changes a client's name, pass-through switch or model mapping.
	OpGateClientPut = "gate.client.put"
	// OpGateClientRevoke removes a client so its token stops working.
	OpGateClientRevoke = "gate.client.revoke"
	// OpGateUsage returns request and token counts over time, grouped as asked.
	OpGateUsage = "gate.usage"
	// OpGateRequests returns the most recent requests the Gate answered.
	OpGateRequests = "gate.requests"
	// OpGateTest sends a short prompt to a model through the Gate and streams the answer.
	OpGateTest = "gate.test"
	// OpGateLogins returns the harness sign-ins that can be added as
	// providers, whether each is ready and whether it is added.
	OpGateLogins = "gate.logins"
)

// GateStatus is the Gate in full.
type GateStatus struct {
	On            bool     `json:"on"`
	Listening     bool     `json:"listening"`
	Port          int      `json:"port"`
	BindError     string   `json:"bindError"`
	Endpoint      string   `json:"endpoint"`
	Savers        string   `json:"savers"`
	StickyMinutes int      `json:"stickyMinutes"`
	Providers     int      `json:"providers"`
	Models        int      `json:"models"`
	Clients       int      `json:"clients"`
	Wired         []string `json:"wired"`
	KuraLocked    bool     `json:"kuraLocked"`
}

// GateSetArgs changes only the fields that are not nil.
type GateSetArgs struct {
	On            *bool   `json:"on,omitempty"`
	Port          *int    `json:"port,omitempty"`
	Savers        *string `json:"savers,omitempty"`
	StickyMinutes *int    `json:"stickyMinutes,omitempty"`
}

// Token saver levels.
const (
	SaversOff    = "off"
	SaversSafe   = "safe"
	SaversStrong = "strong"
)

// EventDownload reports a download's progress: GateDownload.
const EventDownload = "download"

// GateDownload is how far a download got.
type GateDownload struct {
	Done  int64 `json:"done"`
	Total int64 `json:"total"`
}

// Provider kinds.
const (
	// ProviderCustom is an endpoint the person added.
	ProviderCustom = "custom"
	// ProviderLocal is a llama.cpp server the person listed.
	ProviderLocal = "local"
	// ProviderLogin is a harness's own sign-in: Oni runs the harness over
	// ACP and it answers with its own login. No key goes to Kura.
	ProviderLogin = "login"
)

// Harness sign-ins a login provider can use; each is also its id.
const (
	// LoginCodex is Codex's ChatGPT sign-in, through codex-acp.
	LoginCodex = "codex"
	// LoginClaude is Claude Code's Claude sign-in, through claude-agent-acp.
	LoginClaude = "claude"
)

// Provider is one model provider: an endpoint the person added (Kind
// custom), a llama.cpp server they listed (Kind local) or a harness's own
// sign-in (Kind login, Login codex or claude). Name is the name to show.
//
// The form of a custom provider: Name, BaseURL, Protocol (chat, anthropic
// or responses), Auth (bearer, none, header:<Name> or cloudflare), Key (the
// Kura item holding the key), Tier (free, credits or paid; left empty it is
// free for an address on this computer or a private network and paid
// otherwise, and a paid model is only reached when named), AllowPrivate
// and ExtraHeaders. A login provider needs only Kind and Login; its id is
// its Login. Per-model class, tools and vision settings are saved with
// gate.model.set and shown in Settings.
//
// Health is one word: ok, off, found, stopped, locked, no key, unbound,
// resting, and for a login provider signed out or not installed, with
// Refused saying what to do.
type Provider struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Login    string `json:"login,omitempty"`
	Tier     string `json:"tier"`
	BaseURL  string `json:"baseUrl"`
	Protocol string `json:"protocol"`
	Auth     string `json:"auth"`
	Key      string `json:"key"`
	KeyState string `json:"keyState"`
	Health   string `json:"health"`
	Note     string `json:"note"`
	// Automatic is one sentence on which of its models automatic routing
	// (oni/auto, oni/fast, oni/smart, oni/local) may use: only the models
	// the person marked as favourites or gave a setting, or, while none is,
	// every listed model when it lists at most 20 and none when it lists
	// more. Empty when every listed model may be used.
	Automatic    string            `json:"automatic,omitempty"`
	Enabled      bool              `json:"enabled"`
	Keyless      bool              `json:"keyless"`
	Models       int               `json:"models"`
	CoolUntil    int64             `json:"coolUntil"`
	ExtraHeaders map[string]string `json:"extraHeaders,omitempty"`
	// AllowPrivate lets a provider the user added be reached at an address
	// on this machine or the local network. Off unless the user said so.
	AllowPrivate bool `json:"allowPrivate,omitempty"`
	// Refused is why Oni will not send this provider anything although it
	// is switched on, such as a program other than the user's model server
	// listening at a local server's address. Empty when nothing is wrong.
	Refused string `json:"refused,omitempty"`
	// Settings are the person's class and tools settings, by model id.
	Settings map[string]ModelSetting `json:"settings,omitempty"`
	// Limits are the allowance windows the provider's answers named.
	Limits []Limit `json:"limits,omitempty"`
	// Today and Month are what Oni sent this provider (UTC).
	Today ProviderUse `json:"today"`
	Month ProviderUse `json:"month"`
}

// Limit is one allowance: Limit of Unit per Span. Remaining is nil when
// only the limit is known. Source is "headers": the provider's own answers
// named it.
type Limit struct {
	Span      string `json:"span"`
	Unit      string `json:"unit"`
	Limit     int64  `json:"limit,omitempty"`
	Remaining *int64 `json:"remaining,omitempty"`
	Reset     int64  `json:"reset,omitempty"`
	Source    string `json:"source"`
}

// ProviderUse is what Oni sent a provider over a span.
type ProviderUse struct {
	Requests int64 `json:"requests"`
	Tokens   int64 `json:"tokens"`
}

// GateProvidersResult is every provider.
type GateProvidersResult struct {
	Providers []Provider `json:"providers"`
}

// GateProviderPutArgs is the provider to save.
type GateProviderPutArgs struct {
	Provider Provider `json:"provider"`
}

// ModelSetting is the person's choice for one model: Class light,
// standard or strong, Tools and Vision yes or no; empty leaves it to what
// Oni learns.
type ModelSetting struct {
	Class  string `json:"class,omitempty"`
	Tools  string `json:"tools,omitempty"`
	Vision string `json:"vision,omitempty"`
}

// Model classes.
const (
	ClassLight    = "light"
	ClassStandard = "standard"
	ClassStrong   = "strong"
)

// Model is one model a provider serves.
//
// Class is light, standard or strong; ClassBy says what decided it:
// setting, size (the parameter count, the server's or the one in the id),
// listing (reasoning, or a window of 8,192 tokens or less), name or
// default. ToolsKnown says whether anything said if it calls tools;
// ToolsBy says what: setting, test, listing or server. ToolsTested is when
// a tools test that still stands ran (unix ms), 0 for none.
//
// DisplayName is the model as a person reads it: its listing's name, else
// its id tidied; ProviderName is its provider's. Vision says it reads
// pictures; VisionBy says what said so: setting, listing, server or name
// (a known family of models that read pictures), empty when nothing did.
type Model struct {
	ID           string `json:"id"`
	Provider     string `json:"provider"`
	Name         string `json:"name"`
	DisplayName  string `json:"displayName"`
	ProviderName string `json:"providerName"`
	Tier         string `json:"tier"`
	Params       string `json:"params"`
	Reason       string `json:"reason"`
	Context      int    `json:"context"`
	Class        string `json:"class"`
	ClassBy      string `json:"classBy"`
	Tools        bool   `json:"tools"`
	ToolsKnown   bool   `json:"toolsKnown"`
	ToolsBy      string `json:"toolsBy"`
	ToolsTested  int64  `json:"toolsTested,omitempty"`
	Vision       bool   `json:"vision"`
	VisionBy     string `json:"visionBy"`
	Reasoning    bool   `json:"reasoning"`
	Local        bool   `json:"local"`
	Favourite    bool   `json:"favourite"`
	Available    bool   `json:"available"`
}

// GateModelSetArgs saves the settings of one provider/model; empty fields
// clear them.
type GateModelSetArgs struct {
	ID     string `json:"id"`
	Class  string `json:"class"`
	Tools  string `json:"tools"`
	Vision string `json:"vision"`
}

// GateModelTestToolsArgs names the provider/model to test.
type GateModelTestToolsArgs struct {
	ID string `json:"id"`
}

// GateToolsTestResult is a tools test. Tested is false when the model did
// not answer, and Error says why; nothing is kept then.
type GateToolsTestResult struct {
	ID     string `json:"id"`
	Tested bool   `json:"tested"`
	Tools  bool   `json:"tools"`
	Reason string `json:"reason,omitempty"`
	Error  string `json:"error,omitempty"`
	Ms     int    `json:"ms"`
	At     int64  `json:"at,omitempty"`
}

// Abilities a model search may ask for: tools, vision, reasoning, local,
// available, favourite, free, light, standard and strong.

// GateModelsArgs filters and pages the model list; Refresh asks providers
// again. IDs, when set, asks for exactly those models by their
// provider/model ids and the other filters are ignored.
type GateModelsArgs struct {
	Query     string   `json:"query"`
	Provider  string   `json:"provider"`
	Abilities []string `json:"abilities"`
	IDs       []string `json:"ids,omitempty"`
	Limit     int      `json:"limit"`
	Offset    int      `json:"offset"`
	Refresh   bool     `json:"refresh"`
}

// GateModelsResult is one page of models and how many match in all.
type GateModelsResult struct {
	Models []Model `json:"models"`
	Total  int     `json:"total"`
}

// GateModelFavouriteArgs marks or unmarks one model.
type GateModelFavouriteArgs struct {
	ID string `json:"id"`
	On bool   `json:"on"`
}

// Route is a named, ordered list of models; empty Targets means the automatic order.
type Route struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Builtin   bool     `json:"builtin"`
	LocalOnly bool     `json:"localOnly"`
	Targets   []string `json:"targets"`
}

// GateRoutesResult is every route.
type GateRoutesResult struct {
	Routes []Route `json:"routes"`
}

// GateRoutePutArgs is the route to save.
type GateRoutePutArgs struct {
	Route Route `json:"route"`
}

// Client is one caller allowed to use the Gate.
type Client struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Harness     string            `json:"harness"`
	Created     int64             `json:"created"`
	LastUsed    int64             `json:"lastUsed"`
	Passthrough bool              `json:"passthrough"`
	Durable     bool              `json:"durable"`
	Mapping     map[string]string `json:"mapping,omitempty"`
}

// GateClientsResult is every client.
type GateClientsResult struct {
	Clients []Client `json:"clients"`
}

// GateClientCreateArgs describes the new client.
type GateClientCreateArgs struct {
	Name        string            `json:"name"`
	Harness     string            `json:"harness"`
	Passthrough bool              `json:"passthrough"`
	Mapping     map[string]string `json:"mapping,omitempty"`
}

// GateClientCreateResult carries the token, which is never shown again.
type GateClientCreateResult struct {
	Client Client `json:"client"`
	Token  string `json:"token"`
}

// GateClientPutArgs is the client to save.
type GateClientPutArgs struct {
	Client Client `json:"client"`
}

// GateUsageArgs picks the window in unix seconds, the bucket size and the grouping.
type GateUsageArgs struct {
	From   int64  `json:"from"`
	To     int64  `json:"to"`
	Bucket string `json:"bucket"`
	Group  string `json:"group"`
}

// Series is one group's counters, one value per bucket.
type Series struct {
	Key        string  `json:"key"`
	Requests   []int64 `json:"requests"`
	Failures   []int64 `json:"failures"`
	Input      []int64 `json:"input"`
	Output     []int64 `json:"output"`
	CacheRead  []int64 `json:"cacheRead"`
	CacheWrite []int64 `json:"cacheWrite"`
	Saved      []int64 `json:"saved"`
	TTFBMs     []int64 `json:"ttfbMs"`
}

// Totals sums a usage window.
type Totals struct {
	Requests   int64 `json:"requests"`
	Failures   int64 `json:"failures"`
	Input      int64 `json:"input"`
	Output     int64 `json:"output"`
	CacheRead  int64 `json:"cacheRead"`
	CacheWrite int64 `json:"cacheWrite"`
	Saved      int64 `json:"saved"`
	TTFBMs     int64 `json:"ttfbMs"`
}

// GateUsageResult holds the bucket start times and a series per group.
type GateUsageResult struct {
	Buckets []int64  `json:"buckets"`
	Series  []Series `json:"series"`
	Totals  Totals   `json:"totals"`
}

// RequestRow is one request the Gate answered; it never holds prompt text.
type RequestRow struct {
	ID        string `json:"id"`
	Time      int64  `json:"time"`
	Client    string `json:"client"`
	Harness   string `json:"harness"`
	Protocol  string `json:"protocol"`
	Requested string `json:"requested"`
	Provider  string `json:"provider"`
	Model     string `json:"model"`
	// ProviderName and ModelName are the names to show.
	ProviderName string `json:"providerName"`
	ModelName    string `json:"modelName"`
	Reason       string `json:"reason"`
	Error        string `json:"error"`
	Attempts     int    `json:"attempts"`
	Status       int    `json:"status"`
	Input        int    `json:"input"`
	Output       int    `json:"output"`
	CacheRead    int    `json:"cacheRead"`
	CacheWrite   int    `json:"cacheWrite"`
	Saved        int    `json:"saved"`
	TTFBMs       int    `json:"ttfbMs"`
	DurationMs   int    `json:"durationMs"`
	Stream       bool   `json:"stream"`
	Passthrough  bool   `json:"passthrough"`
}

// GateRequestsArgs pages the request rows backwards from Before.
type GateRequestsArgs struct {
	Limit  int   `json:"limit"`
	Before int64 `json:"before"`
}

// GateRequestsResult is one page of rows, newest first.
type GateRequestsResult struct {
	Rows []RequestRow `json:"rows"`
}

// GateTestArgs names the model to try.
type GateTestArgs struct {
	Model string `json:"model"`
}

// GateTestResult is the answer, who gave it and what it cost.
type GateTestResult struct {
	OK       bool   `json:"ok"`
	Text     string `json:"text"`
	Provider string `json:"provider"`
	Model    string `json:"model"`
	// ProviderName and ModelName are the names to show.
	ProviderName string `json:"providerName"`
	ModelName    string `json:"modelName"`
	Error        string `json:"error"`
	Ms           int    `json:"ms"`
	Input        int    `json:"input"`
	Output       int    `json:"output"`
}

// Decider kinds.
const (
	// DeciderSystemOne is a System One endpoint (POST /v1/systemone):
	// TypeSafe's hosted decision models, or a llama-server the person runs.
	DeciderSystemOne = "systemone"
	// DeciderOpenAI is an OpenAI-compatible chat model asked to classify;
	// experimental.
	DeciderOpenAI = "openai"
	// DeciderLocal is a llama-server Oni starts on loopback with the
	// person's decision model.
	DeciderLocal = "local"
)

// GateDeciderSettings are the decider's settings. Kind empty means no
// decider: the rules alone route. Mode is off, ambiguous (the default: ask
// when the rules are not sure) or always. TimeoutMs and Floor default to
// 1,500 ms for a host off this computer, 800 ms on it, and 0.55. URL, Key
// (a Kura item) and Model reach a systemone or openai decider; Server (the
// llama-server path, empty for PATH) and ModelFile (a GGUF of at most
// 600 MB) run a local one. RemoteConsent is the person's confirmation that
// the last message, up to 4,000 characters, goes to the URL's host; it is
// needed for any host off this computer and lapses when the host changes.
type GateDeciderSettings struct {
	Kind          string  `json:"kind"`
	Mode          string  `json:"mode"`
	URL           string  `json:"url"`
	Key           string  `json:"key"`
	Model         string  `json:"model"`
	TimeoutMs     int     `json:"timeoutMs"`
	Floor         float64 `json:"floor"`
	RemoteConsent bool    `json:"remoteConsent"`
	Server        string  `json:"server"`
	ModelFile     string  `json:"modelFile"`
}

// GateDecider is the decider as the app shows it. Active says the router
// asks it now; Why says why not. Host is where it sends the last message,
// Remote whether that is off this computer.
type GateDecider struct {
	Settings  GateDeciderSettings    `json:"settings"`
	Active    bool                   `json:"active"`
	Why       string                 `json:"why,omitempty"`
	Host      string                 `json:"host,omitempty"`
	Remote    bool                   `json:"remote"`
	KeyState  string                 `json:"keyState,omitempty"`
	Runtime   GateDeciderRuntime     `json:"runtime"`
	Endpoints []GateDeciderEndpoint  `json:"endpoints"`
	Presets   []GateDeciderModelFile `json:"presets"`
}

// GateDeciderRuntime is the local decider's llama-server.
type GateDeciderRuntime struct {
	Running  bool   `json:"running"`
	Starting bool   `json:"starting"`
	PID      int    `json:"pid,omitempty"`
	RSS      int64  `json:"rss,omitempty"`
	Server   string `json:"server,omitempty"`
	Model    string `json:"model,omitempty"`
	Error    string `json:"error,omitempty"`
}

// GateDeciderEndpoint is a ready-made choice for the decider form.
type GateDeciderEndpoint struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	URL   string `json:"url,omitempty"`
	Model string `json:"model,omitempty"`
}

// GateDeciderModelFile is a decision model the local decider can download,
// pinned by URL and SHA-256. Path is set once it is on this computer.
type GateDeciderModelFile struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	URL     string `json:"url"`
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size"`
	License string `json:"license"`
	Memory  string `json:"memory"`
	Path    string `json:"path,omitempty"`
}

// GateDeciderSetArgs is the settings to save.
type GateDeciderSetArgs struct {
	Settings GateDeciderSettings `json:"settings"`
}

// GateDeciderTestArgs is the text to judge; empty uses a sample.
type GateDeciderTestArgs struct {
	Text string `json:"text"`
}

// GateNeed is a judgement: the class (light, standard or strong), how sure
// (0 to 1), by what (rules, decider:<name>) and why.
type GateNeed struct {
	Tier   string  `json:"tier"`
	Conf   float64 `json:"conf"`
	By     string  `json:"by"`
	Reason string  `json:"reason"`
}

// GateDeciderTestResult is what the rules said, what the decider said, if
// it was asked and answered, and which one routing would follow. Error
// says why the decider gave nothing.
type GateDeciderTestResult struct {
	Rules   GateNeed  `json:"rules"`
	Decider *GateNeed `json:"decider,omitempty"`
	Used    GateNeed  `json:"used"`
	Error   string    `json:"error,omitempty"`
	Ms      int       `json:"ms"`
}

// GateLocalServer is a llama.cpp server address; Address is the base its
// OpenAI paths go under, such as http://127.0.0.1:9931/v1.
type GateLocalServer struct {
	ID      string `json:"id"`
	Address string `json:"address"`
}

// GateLocalPutArgs is the server to list.
type GateLocalPutArgs struct {
	Server GateLocalServer `json:"server"`
}

// GateLocalDownloadArgs names the preset to download.
type GateLocalDownloadArgs struct {
	Preset string `json:"preset"`
}

// GateLogin is a harness sign-in that can be added as a provider. Name is
// the choice as a person reads it, Hint one plain line on what it uses.
// Ready says the harness and its ACP program are installed and signed in;
// Why says what to do when not. Added says it is a provider now.
type GateLogin struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Hint  string `json:"hint"`
	Ready bool   `json:"ready"`
	Why   string `json:"why,omitempty"`
	Added bool   `json:"added"`
}

// GateLoginsResult is every harness sign-in Oni can use.
type GateLoginsResult struct {
	Logins []GateLogin `json:"logins"`
}
