package keeper

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"ryoku/oni/internal/kura/connect"
	"ryoku/oni/internal/kura/run"
	"ryoku/oni/internal/kura/store"
	"ryoku/oni/internal/opmux"
	"ryoku/oni/internal/paths"
	"ryoku/oni/internal/shield"
	"ryoku/oni/wire"
)

// want is one variable a run puts in the program's environment.
type want struct {
	name string
	item store.Item
}

// useRun runs a bound program with stored variables in its environment and
// relays its scrubbed output.
func (k *Keeper) useRun(c opmux.Call) (any, error) {
	var a wire.LinkUseRunArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	if len(a.Argv) == 0 || a.Argv[0] == "" {
		return nil, invalidArgs("A run needs a program to start.")
	}
	k.begin()
	defer k.end()
	who := requesterLabel(a.Requester)
	v, gen, err := k.ensureUnlocked(c.Context(), who, runHint(a), "")
	if err != nil {
		return nil, err
	}
	ctx, done := bound(c.Context(), gen)
	defer done()

	wants, err := runWants(v, a)
	if err != nil {
		return nil, err
	}
	prog, err := newProgram(a.Argv[0], a.Cwd, wants)
	if err != nil {
		return nil, err
	}
	u := &use{
		kind:      useRun,
		requester: a.Requester,
		target:    shownText(prog.shown(), 200),
		summary:   commandText(prog.shown(), a.Argv[1:], 200),
		options:   []string{wire.VerdictOnce, wire.VerdictSession, wire.VerdictAlways, wire.VerdictDeny},
		bindTo: func(store.Item) (store.Binding, error) {
			path, err := prog.resolve()
			if err != nil {
				return store.Binding{}, err
			}
			return store.Binding{Kind: store.BindProgram, Program: path}, nil
		},
	}
	seen := map[string]bool{}
	var names []string
	for _, w := range wants {
		names = append(names, w.name)
		if seen[w.item.ID] {
			continue
		}
		seen[w.item.ID] = true
		in := involved{item: w.item}
		if prog.path != "" {
			if b, ok := store.MatchProgram(w.item, prog.path); ok {
				in.binding = &b
			}
		}
		u.items = append(u.items, in)
	}
	u.detail = []string{"Variables: " + strings.Join(names, ", ")}
	if a.Shield != nil {
		u.detail = append(u.detail, "The program runs shielded in "+shownText(a.Shield.Workspace, 200)+".")
	}
	verdict, err := k.decide(ctx, v, u)
	if err != nil {
		k.record(v, u, verdict, outcomeOf(err))
		return nil, useError(ctx, err, nil)
	}
	program, err := prog.resolve()
	if err != nil {
		k.record(v, u, verdict, "failed")
		return nil, err
	}
	pin, err := runPin(u.items, program)
	if err != nil {
		k.record(v, u, verdict, "failed")
		return nil, err
	}

	secrets := make([]run.Secret, 0, len(wants))
	defer func() {
		for _, s := range secrets {
			clear(s.Value)
		}
	}()
	scrubbed := make([]connect.Secret, 0, len(wants))
	for _, w := range wants {
		value, err := secretOf(v, w.item)
		if err != nil {
			k.record(v, u, verdict, "failed")
			return nil, useError(ctx, err, nil)
		}
		secrets = append(secrets, run.Secret{Name: w.name, Value: value})
		scrubbed = append(scrubbed, connect.Secret{Name: w.name, Value: value})
	}
	scrub := textScrubber(scrubbed)
	spec := run.Spec{
		Program:   program,
		PinSHA256: pin,
		Args:      a.Argv[1:],
		Dir:       a.Cwd,
		CallerEnv: a.CallerEnv,
		Secrets:   secrets,
	}
	if a.TTY != nil {
		spec.TTY = &run.TTY{Cols: a.TTY.Cols, Rows: a.TTY.Rows}
	}
	var wrapErr error
	if a.Shield != nil {
		spec.Wrap = k.shieldWrap(*a.Shield, c.Stderr(), &wrapErr)
	}
	exit, err := run.Run(ctx, spec, c.Stdin(), c.Stdout(), c.Stderr(), resizes(ctx, c, a.TTY != nil))
	if wrapErr != nil {
		err = wrapErr
	}
	if err != nil {
		k.record(v, u, verdict, "failed")
		return nil, useError(ctx, err, scrub)
	}
	k.record(v, u, verdict, "exit "+strconv.Itoa(exit))
	return wire.UseRunResult{Exit: exit}, nil
}

// runHint names what a locked run is waiting for, for the unlock window.
func runHint(a wire.LinkUseRunArgs) string {
	switch {
	case len(a.Env) > 0:
		return a.Env[0].Item
	case a.Set != "":
		return "the set " + a.Set
	}
	return ""
}

// runWants lists the variables a run takes: each reference, every variable
// of a named set, and each line of env text made of oni:// references.
func runWants(v *store.Vault, a wire.LinkUseRunArgs) ([]want, error) {
	var wants []want
	for _, ref := range a.Env {
		item, err := findItem(v, ref.Item, store.KindVariable, store.KindKey)
		if err != nil {
			return nil, storeError(err)
		}
		name := ref.Name
		if name == "" {
			name = item.Name
		}
		wants = append(wants, want{name: name, item: item})
	}
	if a.Set != "" {
		sets, err := v.Sets()
		if err != nil {
			return nil, storeError(err)
		}
		found := false
		for _, s := range sets {
			found = found || s.Name == a.Set
		}
		if !found {
			return nil, wire.NewError(wire.CodeNotFound, "There is no set by that name.")
		}
		items, err := v.Items(store.ItemFilter{Kind: store.KindVariable, Set: a.Set})
		if err != nil {
			return nil, storeError(err)
		}
		for _, item := range items {
			wants = append(wants, want{name: item.Name, item: item})
		}
	}
	if a.EnvText != "" {
		more, err := envTextWants(v, a.EnvText)
		if err != nil {
			return nil, err
		}
		wants = append(wants, more...)
	}
	if len(wants) == 0 {
		return nil, invalidArgs("The run names no Kura items.")
	}
	seen := map[string]bool{}
	for _, w := range wants {
		if seen[w.name] {
			return nil, invalidArgs("The variable " + w.name + " is given twice.")
		}
		seen[w.name] = true
	}
	return wants, nil
}

// envTextWants reads env text whose values are all oni:// references. The
// caller read the file; the keeper never opens a path a caller names. A
// line holding anything else is refused by its number alone, since its
// value may be a secret the person meant to keep out of the file.
func envTextWants(v *store.Vault, text string) ([]want, error) {
	pairs, err := store.ParseEnv(text)
	if err != nil {
		return nil, storeError(err)
	}
	defer func() {
		for _, p := range pairs {
			clear(p.Value)
		}
	}()
	var wants []want
	for _, p := range pairs {
		if !strings.HasPrefix(string(p.Value), "oni://") {
			return nil, invalidArgs(fmt.Sprintf("Line %d of the env file holds a value instead of an oni:// reference.", p.Line))
		}
		item, err := findItem(v, string(p.Value), store.KindVariable, store.KindKey)
		if err != nil {
			return nil, wire.NewError(wire.CodeNotFound, fmt.Sprintf("Line %d of the env file refers to nothing Kura holds.", p.Line))
		}
		wants = append(wants, want{name: p.Name, item: item})
	}
	return wants, nil
}

// systemDirs are the directories a bare program name is looked for in: the
// ones the run itself gets as PATH. The caller's PATH is never used.
var systemDirs = sync.OnceValue(func() []string {
	name := ""
	if u, err := user.Current(); err == nil {
		name = u.Username
	}
	return filepath.SplitList(run.SystemPath(name))
})

// program is the program a run names, as far as it may be known before the
// decision. A caller learns nothing about the filesystem from it: a name
// is matched against the paths the items' bindings name, and no path is
// looked at until the person approved the run.
type program struct {
	name string
	// path is the program the run starts: the cleaned path the caller
	// gave, or the bound path a bare name matched. Empty while a bare name
	// matched no binding.
	path string
}

func newProgram(name, cwd string, wants []want) (*program, error) {
	p := &program{name: name}
	switch {
	case filepath.IsAbs(name):
		p.path = filepath.Clean(name)
	case strings.Contains(name, "/"):
		if !filepath.IsAbs(cwd) {
			return nil, invalidArgs("The program is named relative to no working directory.")
		}
		p.path = filepath.Join(cwd, name)
	default:
		for _, dir := range systemDirs() {
			candidate := filepath.Join(dir, name)
			for _, w := range wants {
				if _, ok := store.MatchProgram(w.item, candidate); ok {
					p.path = candidate
					return p, nil
				}
			}
		}
	}
	return p, nil
}

// shown names the program for people before it is resolved.
func (p *program) shown() string {
	if p.path != "" {
		return p.path
	}
	return p.name
}

// resolve finds a bare name that no binding named in the system
// directories. It runs only after the person approved the run.
func (p *program) resolve() (string, error) {
	if p.path != "" {
		return p.path, nil
	}
	for _, dir := range systemDirs() {
		candidate := filepath.Join(dir, p.name)
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
			p.path = candidate
			return candidate, nil
		}
	}
	return "", wire.NewError(wire.CodeNotFound, "There is no program "+p.name+" in the system directories.")
}

// runPin is the hash the bindings pin the program to. Two bindings that
// pin different files mean one of them is out of date, so nothing runs.
func runPin(items []involved, program string) (string, error) {
	pin := ""
	for _, in := range items {
		if in.binding == nil || in.binding.SHA256 == "" {
			continue
		}
		if pin != "" && pin != in.binding.SHA256 {
			return "", denied("The bindings of these items pin different versions of " + program + ", so it was not run. Bind it again.")
		}
		pin = in.binding.SHA256
	}
	return pin, nil
}

// shieldWrap runs the program in a sibling shield of the session that
// asked, with its workspace. What the shield could not hide goes to the
// caller's error stream before the program's own output; a failure to
// build the shield is kept in failed, since the wrap cannot return one.
func (k *Keeper) shieldWrap(p wire.ShieldProfile, notes io.Writer, failed *error) func(argv, env []string) []string {
	return func(argv, env []string) []string {
		home, _ := os.UserHomeDir()
		profile := shield.Profile{
			Home:       home,
			Workspace:  p.Workspace,
			ReadWrite:  p.ReadWrite,
			Hide:       p.Hide,
			Env:        env,
			RuntimeDir: os.Getenv("XDG_RUNTIME_DIR"),
		}
		if sock, err := paths.AgentSocket(); err == nil {
			if _, err := os.Stat(sock); err == nil {
				profile.Sockets = []string{sock}
			}
		}
		prepared, err := shield.Prepare(profile, k.cfg.self, argv)
		if err != nil {
			*failed = wire.NewError(wire.CodeUnavailable, err.Error())
			return nil
		}
		if len(prepared.Notes) > 0 {
			_, _ = io.WriteString(notes, "Shield: "+strings.Join(prepared.Notes, " ")+"\n")
		}
		return append([]string{prepared.Cmd.Path}, prepared.Cmd.Args[1:]...)
	}
}

// resizes passes the client's terminal sizes on to the run.
func resizes(ctx context.Context, c opmux.Call, tty bool) <-chan run.TTY {
	src, ok := c.(interface{ Resizes() <-chan wire.TTY })
	if !tty || !ok {
		return nil
	}
	out := make(chan run.TTY)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case size := <-src.Resizes():
				select {
				case out <- run.TTY{Cols: size.Cols, Rows: size.Rows}:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return out
}
