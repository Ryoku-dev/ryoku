package wire

const (
	// OpGateStatus returns whether the Gate is on and listening, and what it serves.
	OpGateStatus = "gate.status"
	// OpGateSet changes the Gate's switch, port, token savers or how long a conversation keeps its model.
	OpGateSet = "gate.set"
	// OpGateProviders returns every model provider the Gate knows.
	OpGateProviders = "gate.providers"
	// OpGateProviderPut saves a provider, creating a custom one when its ID is empty.
	OpGateProviderPut = "gate.provider.put"
	// OpGateProviderRemove removes a custom provider or forgets a catalogue provider's settings.
	OpGateProviderRemove = "gate.provider.remove"
	// OpGateModels returns models that match a search, a provider and the abilities asked for.
	OpGateModels = "gate.models"
	// OpGateModelFavourite marks or unmarks a model as a favourite.
	OpGateModelFavourite = "gate.model.favourite"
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

// Provider is one model provider.
type Provider struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Kind         string            `json:"kind"`
	Tier         string            `json:"tier"`
	BaseURL      string            `json:"baseUrl"`
	Protocol     string            `json:"protocol"`
	Auth         string            `json:"auth"`
	Key          string            `json:"key"`
	KeyState     string            `json:"keyState"`
	Health       string            `json:"health"`
	Note         string            `json:"note"`
	SignupURL    string            `json:"signupUrl"`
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
	// Limits are the provider's allowance windows, live ones first.
	Limits []Limit `json:"limits,omitempty"`
	// Credits is the account's balance where the provider reports one.
	Credits *Credits `json:"credits,omitempty"`
	// Today and Month are what Oni sent this provider (UTC).
	Today ProviderUse `json:"today"`
	Month ProviderUse `json:"month"`
}

// Limit is one allowance: Limit of Unit per Span. Remaining is nil when
// only the limit is known. Source says whether the provider's own answers
// named it ("headers") or it is the published free limit ("documented").
type Limit struct {
	Span      string `json:"span"`
	Unit      string `json:"unit"`
	Limit     int64  `json:"limit,omitempty"`
	Remaining *int64 `json:"remaining,omitempty"`
	Reset     int64  `json:"reset,omitempty"`
	Source    string `json:"source"`
}

// Credits is an account's balance as its provider reports it.
type Credits struct {
	Limit     *float64 `json:"limit,omitempty"`
	Remaining *float64 `json:"remaining,omitempty"`
	Used      float64  `json:"used"`
	Currency  string   `json:"currency"`
	FreeTier  bool     `json:"freeTier,omitempty"`
	Seen      int64    `json:"seen"`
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

// Model is one model a provider serves.
type Model struct {
	ID          string `json:"id"`
	Provider    string `json:"provider"`
	Name        string `json:"name"`
	Tier        string `json:"tier"`
	Params      string `json:"params"`
	Reason      string `json:"reason"`
	Context     int    `json:"context"`
	QualityRank int    `json:"qualityRank"`
	SpeedRank   int    `json:"speedRank"`
	Tools       bool   `json:"tools"`
	Vision      bool   `json:"vision"`
	Reasoning   bool   `json:"reasoning"`
	Local       bool   `json:"local"`
	Favourite   bool   `json:"favourite"`
	Available   bool   `json:"available"`
}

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
	ID          string `json:"id"`
	Time        int64  `json:"time"`
	Client      string `json:"client"`
	Harness     string `json:"harness"`
	Protocol    string `json:"protocol"`
	Requested   string `json:"requested"`
	Provider    string `json:"provider"`
	Model       string `json:"model"`
	Reason      string `json:"reason"`
	Error       string `json:"error"`
	Attempts    int    `json:"attempts"`
	Status      int    `json:"status"`
	Input       int    `json:"input"`
	Output      int    `json:"output"`
	CacheRead   int    `json:"cacheRead"`
	CacheWrite  int    `json:"cacheWrite"`
	Saved       int    `json:"saved"`
	TTFBMs      int    `json:"ttfbMs"`
	DurationMs  int    `json:"durationMs"`
	Stream      bool   `json:"stream"`
	Passthrough bool   `json:"passthrough"`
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
	Error    string `json:"error"`
	Ms       int    `json:"ms"`
	Input    int    `json:"input"`
	Output   int    `json:"output"`
}
