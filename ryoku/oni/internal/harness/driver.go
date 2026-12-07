package harness

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"ryoku/oni/wire"
)

// Driver is everything Oni does differently per kind of harness. A record
// picks its driver by its driver field, never by its id, so a harness the
// user registers a second time behaves exactly like the first.
type Driver interface {
	Name() string
	// Detect finds the harness's program.
	Detect(rec Record) Detection
	// Files are the skill and hook Oni installs, with receipts.
	Files(rec Record, home string) []ManagedFile
	// Ready reports a step the user must still take for the integration to
	// work, such as enabling a plugin.
	Ready(rec Record, home string) (ok bool, note string)
	// RunArgs is the argument list of a one-shot ask.
	RunArgs(rec Record, sel Selection) ([]string, error)
	// Answer reads the final answer from that run's standard output.
	Answer(out []byte) (string, error)
	Models(ctx context.Context, rec Record) (ModelList, error)
	// StateDirs are what the harness must be able to write inside a shield.
	StateDirs(rec Record, home string) []string
	// SessionEnv and SessionArgs point one session at the Gate with that
	// session's own token.
	SessionEnv(rec Record, g Endpoint) []string
	SessionArgs(rec Record, g Endpoint) []string
	// Wire writes durable Gate wiring into the harness's own config; Unwire
	// puts back exactly what was there.
	Wire(rec Record, home string, g Endpoint) ([]Change, error)
	Unwire(rec Record, home string) ([]Change, error)
	// WireState is on, off, conflict or unsupported.
	WireState(rec Record, home string) string
}

// Endpoint is the Gate as one client reaches it. URL is like
// http://127.0.0.1:4102; Token is the client's token.
type Endpoint struct {
	URL        string
	Token      string
	Routes     []string
	Favourites []string
	// Passthrough is the pass-through switch of the harness's Gate client:
	// on, the harness sends its own sign-in to the Gate, which passes it on
	// to the harness's own host.
	Passthrough bool
}

// Detection is where a harness's program is.
type Detection struct {
	Installed bool
	Version   string
	Path      string
}

// Selection is the model, provider and thinking level of an ask.
type Selection struct {
	Model    string
	Provider string
	Thinking string
}

// ModelList is what a harness offers. A harness that picks its model in its
// own config reports SourceConfig, and asks cannot choose for it.
type ModelList struct {
	Models   []wire.ModelOption
	Source   string
	Thinking []string
}

// Where a model list came from.
const (
	SourceACP     = "acp"
	SourceCommand = "command"
	SourceConfig  = "config"
	SourceNone    = "none"
)

var drivers = map[string]Driver{
	DriverClaude:  claudeDriver{},
	DriverCodex:   codexDriver{},
	DriverOmp:     ompDriver{},
	DriverPi:      piDriver{},
	DriverHermes:  hermesDriver{},
	DriverGeneric: genericDriver{},
}

// DriverFor returns the driver a record runs with.
func DriverFor(rec Record) Driver { return drivers[rec.driverName()] }

// RunArgs is the argument list for a one-shot ask on rec.
func RunArgs(rec Record, sel Selection) ([]string, error) {
	return DriverFor(rec).RunArgs(rec, sel)
}

// Answer reads the answer from a one-shot run of rec.
func Answer(rec Record, out []byte) (string, error) { return DriverFor(rec).Answer(out) }

// baseRunArgs is the record's run recipe with the chosen model filled in.
func baseRunArgs(rec Record, sel Selection) ([]string, error) {
	if rec.RunACP {
		return nil, invalidf("%s runs over ACP, not as a one-shot command.", rec.Name)
	}
	if len(rec.RunArgs) == 0 {
		return nil, invalidf("%s has no run recipe; register it with ACP or run arguments.", rec.Name)
	}
	return append(slices.Clone(rec.RunArgs), ExpandModelArgs(rec.ModelArgs, sel)...), nil
}

// isGateModel reports a selection that names one of the Gate's models.
func isGateModel(sel Selection) bool {
	return sel.Provider == "oni" || strings.HasPrefix(sel.Model, "oni/")
}

// ExpandModelArgs fills {model} and {thinking} in a model-args template. A
// placeholder with no value drops its argument, and a bare flag right before
// it, so every harness's flag style works without per-harness code.
func ExpandModelArgs(template []string, sel Selection) []string {
	model := qualifiedModel(sel)
	thinking := sel.Thinking
	if thinking == "auto" {
		thinking = ""
	}
	bareFlag := func(t string) bool {
		return strings.HasPrefix(t, "-") && !strings.Contains(t, "=") && !strings.Contains(t, "{")
	}
	var out []string
	for _, tok := range template {
		hasModel := strings.Contains(tok, "{model}")
		hasThinking := strings.Contains(tok, "{thinking}")
		if (hasModel && model == "") || (hasThinking && thinking == "") {
			if len(out) > 0 && bareFlag(out[len(out)-1]) {
				out = out[:len(out)-1]
			}
			continue
		}
		val := strings.ReplaceAll(tok, "{model}", model)
		val = strings.ReplaceAll(val, "{thinking}", thinking)
		if val != "" {
			out = append(out, val)
		}
	}
	return out
}

// qualifiedModel writes a model as provider/id, the selector omp and pi take,
// unless it already starts with its provider.
func qualifiedModel(sel Selection) string {
	if sel.Provider != "" && sel.Model != "" && !strings.HasPrefix(sel.Model, sel.Provider+"/") {
		return sel.Provider + "/" + sel.Model
	}
	return sel.Model
}

// versions caches each program's version by path, size and modification
// time, so listing harnesses runs each --version once per binary.
var (
	versionsMu sync.Mutex
	versions   = map[string]string{}
)

func detect(rec Record) Detection {
	path, err := exec.LookPath(rec.Command)
	if err != nil {
		return Detection{}
	}
	d := Detection{Installed: true, Path: path}
	info, err := os.Stat(path)
	if err != nil {
		return d
	}
	key := path + "\x00" + info.ModTime().String() + "\x00" + strconv.FormatInt(info.Size(), 10)
	versionsMu.Lock()
	v, ok := versions[key]
	versionsMu.Unlock()
	if !ok {
		v = programVersion(path)
		versionsMu.Lock()
		versions[key] = v
		versionsMu.Unlock()
	}
	d.Version = v
	return d
}

// forgetVersions makes the next detect ask every program again.
func forgetVersions() {
	versionsMu.Lock()
	clear(versions)
	versionsMu.Unlock()
}

// programVersion runs `<path> --version` briefly and keeps the first line.
func programVersion(path string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--version")
	killGroup(cmd)
	var out OutputBuffer
	cmd.Stdout = &out
	if cmd.Run() != nil {
		return ""
	}
	line, _, _ := strings.Cut(strings.TrimSpace(out.String()), "\n")
	if len(line) > 80 {
		line = line[:80]
	}
	return strings.TrimSpace(line)
}

// killGroup makes a cancelled command take its whole process group along.
func killGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	cmd.WaitDelay = time.Second
}

// isDefaultSkillDir reports a record that keeps the harness's usual skill
// folder, and so lives wherever the harness's own variables put it.
func isDefaultSkillDir(rec Record, defaultSkillDir string) bool {
	return rec.SkillDir == "" || rec.SkillDir == defaultSkillDir
}

// agentDir is a harness's own directory. A record with the default skill
// folder follows the harness's environment override, when it has one; any
// other record lives beside its own skill folder.
func agentDir(rec Record, home, defaultSkillDir, envVar string) string {
	if isDefaultSkillDir(rec, defaultSkillDir) {
		if dir := strings.TrimSpace(os.Getenv(envVar)); envVar != "" && dir != "" {
			return dir
		}
		return filepath.Join(home, filepath.Dir(defaultSkillDir))
	}
	return filepath.Join(home, filepath.Dir(rec.SkillDir))
}

// userStateDirs expands the record's own state folders.
func userStateDirs(rec Record, home string) []string {
	var out []string
	for _, d := range rec.StateDirs {
		if rest, ok := strings.CutPrefix(d, "~/"); ok {
			d = filepath.Join(home, rest)
		}
		out = append(out, filepath.Clean(d))
	}
	return out
}

func stateDirs(rec Record, home string, own ...string) []string {
	out := slices.Clone(own)
	for _, d := range userStateDirs(rec, home) {
		if !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	return out
}

// wireFiles and unwireFiles run the shared wiring over a driver's files.
func wireFiles(id string, files []editFile, g Endpoint) ([]Change, error) {
	var changes []Change
	for _, gf := range files {
		c, err := applyEdit(id, gf, g)
		if err != nil {
			return changes, err
		}
		changes = append(changes, c)
	}
	return changes, nil
}

func unwireFiles(files []editFile) ([]Change, error) {
	var changes []Change
	var errs []error
	for _, gf := range files {
		c, err := undoEdit(gf)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		changes = append(changes, c)
	}
	return changes, errors.Join(errs...)
}

func filesWireState(id string, files []editFile) string {
	if len(files) == 0 {
		return wire.WireUnsupported
	}
	state := wire.WireOff
	for i, gf := range files {
		s := fileWireState(id, gf)
		switch {
		case s == wire.WireConflict:
			return wire.WireConflict
		case i == 0:
			state = s
		case s != state:
			return wire.WireConflict
		}
	}
	return state
}
