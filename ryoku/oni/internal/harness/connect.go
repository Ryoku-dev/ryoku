package harness

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"ryoku/oni/internal/settings"
	"ryoku/oni/wire"
)

// Deps is what the harness ops need from the rest of onid.
type Deps struct {
	// Gate reports whether the Gate is on and where it listens; the Token
	// field is left empty.
	Gate func() (Endpoint, bool)
	// NewClientToken creates a durable Gate client for a harness and returns
	// its token, which the Gate never shows again.
	NewClientToken func(harnessID string) (string, error)
	// DropClientToken revokes a harness's durable client.
	DropClientToken func(harnessID string) error
	// Passthrough reports the pass-through switch of a harness's durable
	// Gate client; nil means off.
	Passthrough func(harnessID string) bool
}

func (d Deps) gate() (Endpoint, bool) {
	if d.Gate == nil {
		return Endpoint{}, false
	}
	return d.Gate()
}

// gateFor is the Gate as harness id reaches it, with its client's
// pass-through switch.
func (d Deps) gateFor(id string) (Endpoint, bool) {
	g, on := d.gate()
	if d.Passthrough != nil {
		g.Passthrough = d.Passthrough(id)
	}
	return g, on
}

func homeDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", errors.New("Oni cannot find the home folder")
	}
	return home, nil
}

// gateFilesFor is where a driver keeps Oni's Gate wiring; drivers that are
// never wired have no entry.
var gateFilesFor = map[string]func(Record, string) []editFile{
	DriverClaude: claudeGateFiles,
	DriverCodex:  func(_ Record, home string) []editFile { return codexGateFiles(home) },
	DriverOmp:    ompGateFiles,
	DriverPi:     piGateFiles,
	DriverHermes: hermesGateFiles,
}

// currentToken is the token already in the harness's wiring, if any.
func currentToken(rec Record, home string) string {
	files := gateFilesFor[rec.driverName()]
	if files == nil {
		return ""
	}
	for _, gf := range files(rec, home) {
		if t := wiredToken(rec.ID, gf); t != "" {
			return t
		}
	}
	return ""
}

// status is a record with what Oni finds on this machine.
func status(rec Record, home, selected string) wire.Harness {
	d := DriverFor(rec)
	det := d.Detect(rec)
	h := wire.Harness{
		HarnessRecord: rec.wire(),
		Installed:     det.Installed,
		Version:       det.Version,
		Selected:      rec.ID == selected,
		WireState:     d.WireState(rec, home),
	}
	if files := gateFilesFor[rec.driverName()]; files != nil {
		if list := files(rec, home); len(list) > 0 {
			h.GateFile = list[0].path
		}
	}
	if h.Selected {
		h.Model = ModelSettings().Model
	}
	h.AcpReady, h.AcpNote = ACPState(rec)
	rep := reportFiles(d.Files(rec, home))
	switch {
	case rep.err != nil:
		h.Connected, h.Note = wire.ConnectedConflict, rep.err.Error()
	case rep.present == 0:
		h.Connected = wire.ConnectedNo
		if !det.Installed {
			h.Note = rec.Name + " is not installed or not on PATH."
		}
	case rep.current < rep.total:
		h.Connected = wire.ConnectedPartial
		h.Note = "Some of Oni's files for " + rec.Name + " are missing; connect it again."
		if rep.present == rep.total {
			h.Note = "An older Oni integration is installed; refresh " + rec.Name + " to update it."
		}
	default:
		h.Connected = wire.ConnectedYes
		if ok, note := d.Ready(rec, home); !ok {
			h.Connected, h.Note = wire.ConnectedPartial, note
		}
	}
	if h.WireState == wire.WireConflict && h.Note == "" {
		h.Note = "Oni's Gate entry in " + rec.Name + "'s config was changed by hand; Oni leaves it alone."
	}
	plain := rec
	plain.StateDirs = nil
	h.DefaultStateDirs = []string{}
	for _, dir := range d.StateDirs(plain, home) {
		h.DefaultStateDirs = append(h.DefaultStateDirs, fromHome(home, dir))
	}
	h.Files = []wire.HarnessFile{}
	if h.Connected != wire.ConnectedNo {
		h.Files = installedFiles(d.Files(rec, home), home)
	}
	return h
}

// fromHome writes a path inside home as ~/...
func fromHome(home, path string) string {
	if rel, err := filepath.Rel(home, path); err == nil && filepath.IsLocal(rel) {
		return "~/" + filepath.ToSlash(rel)
	}
	return path
}

// installedFiles is each file and folder connect installed and whether it
// is still as Oni wrote it.
func installedFiles(files []ManagedFile, home string) []wire.HarnessFile {
	out := []wire.HarnessFile{}
	seen := map[string]bool{}
	add := func(path, state string) {
		if !seen[path] {
			seen[path] = true
			out = append(out, wire.HarnessFile{Path: fromHome(home, path), State: state})
		}
	}
	for _, f := range files {
		for _, dir := range fileDirs(f) {
			state := wire.FileMissing
			if info, err := os.Lstat(dir); err == nil && info.IsDir() {
				state = wire.FileIntact
			}
			add(dir, state)
		}
		var present bool
		var err error
		if f.entry != nil {
			present, _, err = f.entry.state(f.Path)
		} else {
			present, err = integrationState(f)
		}
		switch {
		case err != nil:
			add(f.Path, wire.FileChanged)
		case present:
			add(f.Path, wire.FileIntact)
		default:
			add(f.Path, wire.FileMissing)
		}
	}
	return out
}

// Harnesses reports every registered harness and which one is selected.
func Harnesses() (wire.HarnessListResult, error) {
	list, err := List()
	if err != nil {
		return wire.HarnessListResult{}, err
	}
	home, err := homeDir()
	if err != nil {
		return wire.HarnessListResult{}, err
	}
	oni, _ := settings.Read()
	out := wire.HarnessListResult{Harnesses: make([]wire.Harness, len(list)), Selected: strings.TrimSpace(oni.Harness)}
	var wg sync.WaitGroup
	for i, rec := range list {
		wg.Go(func() { out.Harnesses[i] = status(rec, home, out.Selected) })
	}
	wg.Wait()
	return out, nil
}

// Status reports one harness.
func Status(id string) (wire.Harness, error) {
	rec, err := Lookup(id)
	if err != nil {
		return wire.Harness{}, err
	}
	home, err := homeDir()
	if err != nil {
		return wire.Harness{}, err
	}
	oni, _ := settings.Read()
	return status(rec, home, strings.TrimSpace(oni.Harness)), nil
}

// Connect installs Oni's skill and hook into a harness and, when the Gate
// is on, wires the harness to it.
func Connect(id string, deps Deps) error {
	rec, err := Lookup(id)
	if err != nil {
		return err
	}
	home, err := homeDir()
	if err != nil {
		return err
	}
	lock, err := lockHarness(home)
	if err != nil {
		return err
	}
	defer lock.Close()
	if _, err := exec.LookPath(rec.Command); err != nil {
		return unavailablef("%s is not installed or not on PATH.", rec.Name)
	}
	if err := installFiles(DriverFor(rec).Files(rec, home)); err != nil {
		return err
	}
	return wireRecord(rec, home, deps)
}

// wireRecord writes or refreshes a harness's Gate wiring when the Gate is
// on, keeping the token the harness already has.
func wireRecord(rec Record, home string, deps Deps) error {
	g, on := deps.gateFor(rec.ID)
	d := DriverFor(rec)
	if !on || d.WireState(rec, home) == wire.WireUnsupported {
		return nil
	}
	g.Token = currentToken(rec, home)
	minted := false
	if g.Token == "" {
		if deps.NewClientToken == nil {
			return unavailablef("The Gate cannot give %s a token right now.", rec.Name)
		}
		token, err := deps.NewClientToken(rec.ID)
		if err != nil {
			return err
		}
		g.Token, minted = token, true
	}
	if _, err := d.Wire(rec, home, g); err != nil {
		if minted && deps.DropClientToken != nil {
			err = errors.Join(err, deps.DropClientToken(rec.ID))
		}
		return err
	}
	return markWired(rec.ID, true)
}

// Disconnect removes Oni's Gate wiring, skill and hook from a harness.
func Disconnect(id string, deps Deps) error {
	rec, err := Lookup(id)
	if err != nil {
		return err
	}
	return disconnect(rec, deps)
}

func disconnect(rec Record, deps Deps) error {
	home, err := homeDir()
	if err != nil {
		return err
	}
	lock, err := lockHarness(home)
	if err != nil {
		return err
	}
	defer lock.Close()
	d := DriverFor(rec)
	wired := d.WireState(rec, home) == wire.WireOn
	// An unwire problem is reported with the rest, but never keeps Oni's
	// own hook and skill installed.
	_, unwireErr := d.Unwire(rec, home)
	if unwireErr == nil {
		if err := markWired(rec.ID, false); err != nil {
			return err
		}
		if wired && deps.DropClientToken != nil {
			if err := deps.DropClientToken(rec.ID); err != nil {
				return err
			}
		}
	}
	return errors.Join(unwireErr, removeFiles(d.Files(rec, home)))
}

// Unregister undoes a harness's integration and forgets it.
func Unregister(id string, deps Deps) error {
	rec, err := Lookup(id)
	if err != nil {
		return err
	}
	if err := disconnect(rec, deps); err != nil {
		return err
	}
	if err := unregister(id); err != nil {
		return err
	}
	registryMu.Lock()
	defer registryMu.Unlock()
	if oni, err := settings.Read(); err == nil && strings.TrimSpace(oni.Harness) == id {
		return settings.Remove("harness")
	}
	return nil
}

// Refresh checks a harness again, or every harness when id is empty: it
// updates Oni's files from an older release that nobody edited, and
// rewires when the Gate's routes or favourites changed.
func Refresh(id string, deps Deps) ([]wire.Harness, error) {
	list, err := List()
	if err != nil {
		return nil, err
	}
	home, err := homeDir()
	if err != nil {
		return nil, err
	}
	forgetVersions()
	var errs []error
	var refreshed []Record
	for _, rec := range list {
		if id != "" && rec.ID != id {
			continue
		}
		refreshed = append(refreshed, rec)
		errs = append(errs, refreshOne(rec, home, deps))
	}
	if id != "" && len(refreshed) == 0 {
		return nil, &notFoundError{id}
	}
	oni, _ := settings.Read()
	out := make([]wire.Harness, len(refreshed))
	for i, rec := range refreshed {
		out[i] = status(rec, home, strings.TrimSpace(oni.Harness))
	}
	return out, errors.Join(errs...)
}

func refreshOne(rec Record, home string, deps Deps) error {
	lock, err := lockHarness(home)
	if err != nil {
		return err
	}
	defer lock.Close()
	d := DriverFor(rec)
	if err := refreshFiles(d.Files(rec, home)); err != nil {
		return err
	}
	switch state := d.WireState(rec, home); {
	case state == wire.WireOn:
		return wireRecord(rec, home, deps)
	case state == wire.WireOff && rec.Wired:
		return markWired(rec.ID, false)
	}
	return nil
}

// WireAll wires every connected harness; onid runs it when the Gate turns on.
func WireAll(deps Deps) error {
	list, err := List()
	if err != nil {
		return err
	}
	home, err := homeDir()
	if err != nil {
		return err
	}
	lock, err := lockHarness(home)
	if err != nil {
		return err
	}
	defer lock.Close()
	var errs []error
	for _, rec := range list {
		if rep := reportFiles(DriverFor(rec).Files(rec, home)); rep.err != nil || rep.present == 0 {
			continue
		}
		if err := wireRecord(rec, home, deps); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// UnwireAll removes every harness's Gate wiring. It needs nothing but the
// records and the receipts, so `onid retire` can run it when Oni is off; an
// unreadable registry still covers the built-in harnesses.
func UnwireAll() ([]Change, error) {
	list, err := List()
	readable := err == nil
	if !readable {
		list = Defaults()
	}
	home, err := homeDir()
	if err != nil {
		return nil, err
	}
	lock, err := lockHarness(home)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	var changes []Change
	var errs []error
	for _, rec := range list {
		d := DriverFor(rec)
		if state := d.WireState(rec, home); state == wire.WireUnsupported || (state == wire.WireOff && !rec.Wired) {
			continue
		}
		c, err := d.Unwire(rec, home)
		changes = append(changes, c...)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if readable {
			if err := markWired(rec.ID, false); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return changes, errors.Join(errs...)
}

// Connected fails unless rec is installed, its integration is current and
// any step the user must take is done.
func Connected(ctx context.Context, rec Record) error {
	if _, err := exec.LookPath(rec.Command); err != nil {
		return unavailablef("%s is not installed or not on PATH.", rec.Name)
	}
	home, err := homeDir()
	if err != nil {
		return err
	}
	d := DriverFor(rec)
	for _, f := range d.Files(rec, home) {
		if current, err := integrationCurrent(f); err != nil || !current {
			return unavailablef("%s is disconnected or its integration changed; connect it again in Oni settings.", rec.Name)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if ok, note := d.Ready(rec, home); !ok {
		return unavailablef("%s", note)
	}
	return nil
}

// hookSkill is the absolute path of the built-in record's skill when its
// whole integration is current; the prompt hook names it.
func hookSkill(driver, home string) (string, bool) {
	for _, rec := range Defaults() {
		if rec.Driver != driver {
			continue
		}
		files := DriverFor(rec).Files(rec, home)
		for _, f := range files {
			if current, err := integrationCurrent(f); err != nil || !current {
				return "", false
			}
		}
		path, err := filepath.Abs(files[0].Path)
		return path, err == nil
	}
	return "", false
}
