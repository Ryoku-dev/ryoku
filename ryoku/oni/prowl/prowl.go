// Package prowl bridges Ryoku Oni to the prowl code-intelligence engine.
//
// Oni does not vendor prowl: prowl is a CGO + sqlite-vec binary, so Oni drives
// it as a subprocess. Oni owns which projects it has indexed and reports the
// tokens prowl saved across them, so the desktop can show "what Oni did for me."
package prowl

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Status mirrors `prowl status --json`. Only the fields Oni surfaces are kept;
// unknown JSON is ignored so a newer prowl does not break the parse.
type Status struct {
	Counts struct {
		Files   int            `json:"files"`
		Symbols int            `json:"symbols"`
		Edges   int            `json:"edges"`
		Langs   map[string]int `json:"langs"`
	} `json:"counts"`
	LastIndex string  `json:"last_index"`
	AIEnabled bool    `json:"ai_enabled"`
	Savings   Savings `json:"savings"`
	Semantic  struct {
		Chunks    int  `json:"chunks"`
		Embedded  int  `json:"embedded"`
		Remaining int  `json:"remaining"`
		Complete  bool `json:"complete"`
	} `json:"semantic"`
}

// Savings is prowl's conservative estimate of tokens saved by answering from
// the index instead of reading whole files.
type Savings struct {
	Queries      int64 `json:"queries"`
	AnswerTokens int64 `json:"answer_tokens"`
	SavedTokens  int64 `json:"saved_tokens"`
}

// Project is one indexed root with its live status.
type Project struct {
	Root   string `json:"root"`
	Name   string `json:"name"`
	Status Status `json:"status"`
	Error  string `json:"error,omitempty"`
}

// Report is everything the desktop shows for Oni's code intelligence.
type Report struct {
	Enabled   bool      `json:"enabled"`
	Available bool      `json:"available"`
	Binary    string    `json:"binary,omitempty"`
	Projects  []Project `json:"projects"`
	Savings   Savings   `json:"savings"`
}

// Binary locates the prowl engine. RYOKU_PROWL overrides the search so a dev
// box can point at a freshly built binary; otherwise PATH then the usual
// install locations are tried. An empty string means prowl is not installed.
func Binary() string {
	if p := strings.TrimSpace(os.Getenv("RYOKU_PROWL")); p != "" {
		if isExecutable(p) {
			return p
		}
		return ""
	}
	if p, err := exec.LookPath("prowl"); err == nil {
		return p
	}
	for _, dir := range []string{"/usr/local/bin", "/usr/bin", filepath.Join(homeDir(), ".local", "bin")} {
		if p := filepath.Join(dir, "prowl"); isExecutable(p) {
			return p
		}
	}
	return ""
}

func homeDir() string {
	if h, err := os.UserHomeDir(); err == nil {
		return h
	}
	return ""
}

func isExecutable(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	return info.Mode()&0o111 != 0
}

// indexed reports whether a root already has a prowl workspace.
func indexed(root string) bool {
	_, err := os.Stat(filepath.Join(root, ".prowl", "index.db"))
	return err == nil
}

// EnsureIndexed registers and first-indexes a project if it has no prowl
// workspace yet. Existing projects are left alone: prowl reindexes what changed
// before each query, so Oni only pays for the cold init. It is best-effort and
// bounded by ctx; a failure never blocks the user's task.
func EnsureIndexed(ctx context.Context, root string) error {
	bin := Binary()
	if bin == "" {
		return errors.New("prowl is not installed")
	}
	if root == "" || indexed(root) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "init")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		return errors.New(strings.TrimSpace(lastLine(string(out))))
	}
	return nil
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if t := strings.TrimSpace(lines[i]); t != "" {
			return t
		}
	}
	return ""
}

// ReadStatus runs `prowl status --json` in root and parses the result.
func ReadStatus(ctx context.Context, root string) (Status, error) {
	var s Status
	bin := Binary()
	if bin == "" {
		return s, errors.New("prowl is not installed")
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "status", "--json")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(out, &s); err != nil {
		return s, errors.New("invalid prowl status")
	}
	return s, nil
}

// BuildReport reads status for every Oni-indexed root and sums the savings. Roots
// that are gone or unparseable are reported with an error rather than dropped,
// so the desktop shows a real count of what Oni is tracking.
func BuildReport(ctx context.Context, roots []string) Report {
	rep := Report{Projects: []Project{}}
	bin := Binary()
	rep.Binary = bin
	rep.Available = bin != ""
	if !rep.Available {
		return rep
	}
	for _, root := range roots {
		name := filepath.Base(root)
		if root == "" {
			continue
		}
		st, err := ReadStatus(ctx, root)
		if err != nil {
			rep.Projects = append(rep.Projects, Project{Root: root, Name: name, Error: err.Error()})
			continue
		}
		rep.Projects = append(rep.Projects, Project{Root: root, Name: name, Status: st})
		rep.Savings.Queries += st.Savings.Queries
		rep.Savings.AnswerTokens += st.Savings.AnswerTokens
		rep.Savings.SavedTokens += st.Savings.SavedTokens
	}
	return rep
}
