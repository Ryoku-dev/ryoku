package wire

import "encoding/json"

const (
	// OpActivityList returns timeline entries that match the kinds and search asked for.
	OpActivityList = "activity.list"
	// OpLogTail returns the last lines of the request log.
	OpLogTail = "log.tail"
	// OpProwlStatus returns what Prowl has indexed.
	OpProwlStatus = "prowl.status"
	// OpProwlIndex asks Prowl to index a directory.
	OpProwlIndex = "prowl.index"
)

// Entry is one event on the activity timeline.
type Entry struct {
	ID         string            `json:"id"`
	Time       int64             `json:"time"`
	Kind       string            `json:"kind"`
	Title      string            `json:"title"`
	Detail     string            `json:"detail"`
	Outcome    string            `json:"outcome"`
	Ref        string            `json:"ref"`
	Requester  Requester         `json:"requester"`
	DurationMs int               `json:"durationMs"`
	Fields     map[string]string `json:"fields,omitempty"`
}

// ActivityListArgs pages the timeline backwards from Before.
type ActivityListArgs struct {
	Limit  int      `json:"limit"`
	Before int64    `json:"before"`
	Kinds  []string `json:"kinds"`
	Query  string   `json:"query"`
}

// ActivityListResult is one page of entries, newest first.
type ActivityListResult struct {
	Entries []Entry `json:"entries"`
	More    bool    `json:"more"`
}

// LogLine is one request log line, already redacted.
type LogLine struct {
	Time    int64  `json:"time"`
	Command string `json:"command"`
	Args    string `json:"args"`
	Invoker string `json:"invoker"`
	Harness string `json:"harness"`
	// Via is the harness the caller ran under by its parents' names, a
	// label only; Harness is the harness of its session.
	Via      string `json:"via"`
	Model    string `json:"model"`
	Request  string `json:"request"`
	Response string `json:"response"`
	Error    string `json:"error"`
	Ms       int    `json:"ms"`
	OK       bool   `json:"ok"`
}

// LogTailArgs is how many lines to return.
type LogTailArgs struct {
	N int `json:"n"`
}

// LogTailResult is the lines, oldest first.
type LogTailResult struct {
	Lines []LogLine `json:"lines"`
}

// ProwlIndexArgs is the directory to index.
type ProwlIndexArgs struct {
	Dir string `json:"dir"`
}

// ProwlResult is Prowl's own report.
type ProwlResult struct {
	Report json.RawMessage `json:"report"`
}
