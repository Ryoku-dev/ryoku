package wire

// Side names one kind of socket. A shielded session can reach only the
// agent side, so the table below is what keeps admin ops out of a sandbox.
type Side uint8

const (
	// SideAgent is onid.sock: tools, asks and Kura uses for harnesses.
	SideAgent Side = 1 << iota
	// SideAdmin is control.sock: the app and the user's own ryoni verbs.
	SideAdmin
	// SideKuraAdmin is kura-admin.sock: the app talking to the keeper.
	SideKuraAdmin
	// SideLink is kura-link.sock: control talking to its keeper.
	SideLink
	// SideKeeper is the inherited channel on which the keeper asks control.
	SideKeeper
)

func (s Side) String() string {
	switch s {
	case SideAgent:
		return "agent"
	case SideAdmin:
		return "admin"
	case SideKuraAdmin:
		return "Kura admin"
	case SideLink:
		return "Kura link"
	case SideKeeper:
		return "keeper"
	}
	return "unknown"
}

// DefaultCap is the request size allowed for an op without its own cap.
const DefaultCap = 64 << 10

// OpSpec says which sides accept an op and how large its request may be.
type OpSpec struct {
	Sides Side
	Cap   int
}

const (
	agentOp = SideAgent | SideAdmin
	adminOp = SideAdmin
	kuraOp  = SideKuraAdmin
	linkOp  = SideLink
	keepOp  = SideKeeper
)

// Ops is the whole protocol: every op a server may accept.
var Ops = map[string]OpSpec{
	OpTool:      {agentOp, DefaultCap},
	OpContext:   {agentOp, DefaultCap},
	OpAsk:       {agentOp, DefaultCap},
	OpSavedGet:  {agentOp, DefaultCap},
	OpKuraNames: {agentOp, DefaultCap},
	OpUseHTTP:   {agentOp, DefaultCap},
	OpUseRun:    {agentOp, DefaultCap},
	OpUseFill:   {agentOp, DefaultCap},
	OpBotAgent:  {agentOp, 128 << 10},

	OpStatus:        {adminOp, DefaultCap},
	OpSubscribe:     {adminOp, DefaultCap},
	OpSettingsGet:   {adminOp, DefaultCap},
	OpSettingsPatch: {adminOp, DefaultCap},
	OpAction:        {adminOp, 4 << 20},
	OpHistoryList:   {adminOp, DefaultCap},
	OpHistoryClear:  {adminOp, DefaultCap},

	OpHarnessList:        {adminOp, DefaultCap},
	OpHarnessRegister:    {adminOp, 64 << 10},
	OpHarnessUpdate:      {adminOp, DefaultCap},
	OpHarnessUnregister:  {adminOp, DefaultCap},
	OpHarnessSelect:      {adminOp, DefaultCap},
	OpHarnessConnect:     {adminOp, DefaultCap},
	OpHarnessDisconnect:  {adminOp, DefaultCap},
	OpHarnessRefresh:     {adminOp, DefaultCap},
	OpHarnessModels:      {adminOp, DefaultCap},
	OpHarnessModelSet:    {adminOp, DefaultCap},
	OpHarnessTest:        {adminOp, DefaultCap},
	OpHarnessSetupPrompt: {adminOp, DefaultCap},
	OpHarnessSkill:       {adminOp, DefaultCap},
	OpSessionOpen:        {adminOp, DefaultCap},
	OpSessionClose:       {adminOp, DefaultCap},

	OpChatNew:        {adminOp, DefaultCap},
	OpChatList:       {adminOp, DefaultCap},
	OpChatAttach:     {adminOp, DefaultCap},
	OpChatFeed:       {adminOp, DefaultCap},
	OpChatPrompt:     {adminOp, 1 << 20},
	OpChatCancel:     {adminOp, DefaultCap},
	OpChatStop:       {adminOp, DefaultCap},
	OpChatDelete:     {adminOp, DefaultCap},
	OpChatRename:     {adminOp, DefaultCap},
	OpChatRead:       {adminOp, DefaultCap},
	OpChatSetModel:   {adminOp, DefaultCap},
	OpChatSetMode:    {adminOp, DefaultCap},
	OpChatSetOption:  {adminOp, DefaultCap},
	OpChatPermission: {adminOp, DefaultCap},
	OpChatFork:       {adminOp, DefaultCap},

	OpWorkProjects:       {adminOp, DefaultCap},
	OpWorkProjectAdd:     {adminOp, DefaultCap},
	OpWorkProjectRemove:  {adminOp, DefaultCap},
	OpWorkCheckouts:      {adminOp, DefaultCap},
	OpWorkWorktreeCreate: {adminOp, DefaultCap},
	OpWorkWorktreeRemove: {adminOp, DefaultCap},
	OpWorkBranches:       {adminOp, DefaultCap},
	OpWorkSwitch:         {adminOp, DefaultCap},
	OpWorkStatus:         {adminOp, DefaultCap},
	OpWorkDiff:           {adminOp, DefaultCap},
	OpWorkLog:            {adminOp, DefaultCap},

	OpBrowserStatus: {adminOp, DefaultCap},

	OpHelperStatus:        {adminOp, DefaultCap},
	OpHelperActions:       {adminOp, DefaultCap},
	OpHelperActionSave:    {adminOp, DefaultCap},
	OpHelperActionRemove:  {adminOp, DefaultCap},
	OpHelperPromptSet:     {adminOp, DefaultCap},
	OpHelperPromptReset:   {adminOp, DefaultCap},
	OpHelperRun:           {adminOp, MaxMessage},
	OpHelperCancel:        {adminOp, DefaultCap},
	OpHelperContinue:      {adminOp, DefaultCap},
	OpHelperKeep:          {adminOp, 128 << 10},
	OpHelperExcerpts:      {adminOp, DefaultCap},
	OpHelperExcerptRemove: {adminOp, DefaultCap},

	OpHelperSpeak:       {adminOp, HelperSpeakTextMax + 4<<10},
	OpHelperSpeakStop:   {adminOp, DefaultCap},
	OpHelperVoices:      {adminOp, DefaultCap},
	OpHelperVoiceAdd:    {adminOp, DefaultCap},
	OpHelperVoiceRemove: {adminOp, DefaultCap},

	OpBotList:            {adminOp, DefaultCap},
	OpBotGet:             {adminOp, DefaultCap},
	OpBotCreate:          {adminOp, DefaultCap},
	OpBotUpdate:          {adminOp, 512 << 10},
	OpBotPause:           {adminOp, DefaultCap},
	OpBotResume:          {adminOp, DefaultCap},
	OpBotDuplicate:       {adminOp, DefaultCap},
	OpBotDelete:          {adminOp, DefaultCap},
	OpBotRestore:         {adminOp, DefaultCap},
	OpBotExport:          {adminOp, DefaultCap},
	OpBotImport:          {adminOp, DefaultCap},
	OpBotRun:             {adminOp, DefaultCap},
	OpBotRuns:            {adminOp, DefaultCap},
	OpBotRunGet:          {adminOp, DefaultCap},
	OpBotTaskList:        {adminOp, DefaultCap},
	OpBotTaskAdd:         {adminOp, DefaultCap},
	OpBotTaskSet:         {adminOp, DefaultCap},
	OpBotScheduleList:    {adminOp, DefaultCap},
	OpBotScheduleCreate:  {adminOp, DefaultCap},
	OpBotScheduleUpdate:  {adminOp, DefaultCap},
	OpBotScheduleDelete:  {adminOp, DefaultCap},
	OpBotSchedulePreview: {adminOp, DefaultCap},
	OpBotInbox:           {adminOp, DefaultCap},
	OpBotInboxDismiss:    {adminOp, DefaultCap},
	OpBotProposalAccept:  {adminOp, DefaultCap},
	OpBotTemplates:       {adminOp, DefaultCap},
	OpBotTaskClear:       {adminOp, DefaultCap},
	OpBotSettings:        {adminOp, DefaultCap},
	OpBotSettingsSet:     {adminOp, DefaultCap},
	OpBotRunStop:         {adminOp, DefaultCap},
	OpBotMemoryAdd:       {adminOp, DefaultCap},
	OpBotMemoryForget:    {adminOp, DefaultCap},
	OpBotMemoryUndo:      {adminOp, DefaultCap},
	OpBotSkillList:       {adminOp, DefaultCap},
	OpBotSkillSet:        {adminOp, DefaultCap},
	OpBotSkillAdd:        {adminOp, DefaultCap},
	OpBotSkillRemove:     {adminOp, DefaultCap},
	OpBotGrants:          {adminOp, DefaultCap},
	OpBotGrantRevoke:     {adminOp, DefaultCap},
	OpBotScheduleSecret:  {adminOp, DefaultCap},
	OpBotDreamCreate:     {adminOp, DefaultCap},
	OpBotDreamAnswer:     {adminOp, DefaultCap},
	OpBotDreamResume:     {adminOp, DefaultCap},

	OpGateStatus:               {adminOp, DefaultCap},
	OpGateSet:                  {adminOp, DefaultCap},
	OpGateProviders:            {adminOp, DefaultCap},
	OpGateProviderPut:          {adminOp, 64 << 10},
	OpGateProviderRemove:       {adminOp, DefaultCap},
	OpGateModels:               {adminOp, DefaultCap},
	OpGateModelFavourite:       {adminOp, DefaultCap},
	OpGateRoutes:               {adminOp, DefaultCap},
	OpGateRoutePut:             {adminOp, 64 << 10},
	OpGateRouteRemove:          {adminOp, DefaultCap},
	OpGateClients:              {adminOp, DefaultCap},
	OpGateClientCreate:         {adminOp, DefaultCap},
	OpGateClientPut:            {adminOp, 64 << 10},
	OpGateClientRevoke:         {adminOp, DefaultCap},
	OpGateUsage:                {adminOp, DefaultCap},
	OpGateRequests:             {adminOp, DefaultCap},
	OpGateTest:                 {adminOp, DefaultCap},
	OpGateLogins:               {adminOp, DefaultCap},
	OpGateModelSet:             {adminOp, DefaultCap},
	OpGateModelTestTools:       {adminOp, DefaultCap},
	OpGateDecider:              {adminOp, DefaultCap},
	OpGateDeciderSet:           {adminOp, DefaultCap},
	OpGateDeciderTest:          {adminOp, DefaultCap},
	OpGateLocalPut:             {adminOp, DefaultCap},
	OpGateLocalRemove:          {adminOp, DefaultCap},
	OpGateLocalDeciderStart:    {adminOp, DefaultCap},
	OpGateLocalDeciderStop:     {adminOp, DefaultCap},
	OpGateLocalDeciderDownload: {adminOp, DefaultCap},

	OpApprovalsList:        {adminOp, DefaultCap},
	OpApprovalsAnswer:      {adminOp, DefaultCap},
	OpApprovalsGrants:      {adminOp, DefaultCap},
	OpApprovalsGrantRevoke: {adminOp, DefaultCap},
	OpRulesGet:             {adminOp, DefaultCap},
	OpRulesSet:             {adminOp, DefaultCap},

	OpActivityList: {adminOp, DefaultCap},
	OpLogTail:      {adminOp, DefaultCap},
	OpProwlStatus:  {adminOp, DefaultCap},
	OpProwlIndex:   {adminOp, DefaultCap},

	OpKuraState:        {adminOp | kuraOp, DefaultCap},
	OpKuraLock:         {adminOp | kuraOp, DefaultCap},
	OpKuraUnlockPrompt: {adminOp, DefaultCap},

	OpKuraInit:        {kuraOp, DefaultCap},
	OpKuraUnlock:      {kuraOp, DefaultCap},
	OpKuraAuth:        {kuraOp, DefaultCap},
	OpKuraPassphrase:  {kuraOp, DefaultCap},
	OpKuraRecovery:    {kuraOp, DefaultCap},
	OpKuraAutoUnlock:  {kuraOp, DefaultCap},
	OpKuraOptions:     {kuraOp, DefaultCap},
	OpKuraOptionsSet:  {kuraOp, DefaultCap},
	OpKuraItems:       {kuraOp, DefaultCap},
	OpKuraItemPut:     {kuraOp, 128 << 10},
	OpKuraItemRemove:  {kuraOp, DefaultCap},
	OpKuraItemReveal:  {kuraOp, DefaultCap},
	OpKuraSets:        {kuraOp, DefaultCap},
	OpKuraSetPut:      {kuraOp, DefaultCap},
	OpKuraSetRemove:   {kuraOp, DefaultCap},
	OpKuraImportEnv:   {kuraOp, 1 << 20},
	OpKuraExportRefs:  {kuraOp, DefaultCap},
	OpKuraGrants:      {kuraOp, DefaultCap},
	OpKuraGrantRevoke: {kuraOp, DefaultCap},
	OpKuraGrantAdd:    {kuraOp, DefaultCap},
	OpKuraEvents:      {kuraOp, DefaultCap},

	OpLinkUseHTTP:      {linkOp, DefaultCap},
	OpLinkUseRun:       {linkOp, DefaultCap},
	OpLinkUseFill:      {linkOp, DefaultCap},
	OpLinkNames:        {linkOp, DefaultCap},
	OpLinkState:        {linkOp, DefaultCap},
	OpLinkLock:         {linkOp, DefaultCap},
	OpLinkSession:      {linkOp, DefaultCap},
	OpLinkSessionEnd:   {linkOp, DefaultCap},
	OpLinkScrub:        {linkOp, DefaultCap},
	OpLinkEvents:       {linkOp, DefaultCap},
	OpLinkUnlockPrompt: {linkOp, DefaultCap},
	OpLinkGrants:       {linkOp, DefaultCap},
	OpLinkGrantRevoke:  {linkOp, DefaultCap},

	OpSoftApprove: {keepOp, DefaultCap},
	OpWindowFocus: {keepOp, DefaultCap},
	OpNotify:      {keepOp, DefaultCap},
}

// Accepts reports whether a server on side serves op.
func Accepts(side Side, op string) bool {
	spec, ok := Ops[op]
	return ok && spec.Sides&side != 0
}

// RequestCap returns the largest request message allowed for op; an op
// outside the table gets the default so its refusal can still be read.
func RequestCap(op string) int {
	if spec, ok := Ops[op]; ok {
		return spec.Cap
	}
	return DefaultCap
}

// Requester is the caller as the kernel and the session table see it, never
// as the caller describes itself.
type Requester struct {
	Session  string `json:"session"`
	Harness  string `json:"harness"`
	Exe      string `json:"exe"`
	Pid      int    `json:"pid"`
	Shielded bool   `json:"shielded"`
	// Bot is the bot whose run the session is, as onid knows its runs;
	// Kura's grants for a bot's run name the bot.
	Bot string `json:"bot,omitempty"`
	// Via is the registered harness the caller runs under, read from the
	// names its parent processes run as, when it named no session. It is a
	// label for the person and the log, never a ground for trust: any
	// program can run under a harness's name.
	Via string `json:"via,omitempty"`
}

// Empty is the args or result of an op that carries nothing.
type Empty struct{}

// IDArgs names one record.
type IDArgs struct {
	ID string `json:"id"`
}

// Text is a single piece of text, used for prompts, answers and steps.
type Text struct {
	Text string `json:"text"`
}
