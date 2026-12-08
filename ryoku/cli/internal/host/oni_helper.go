package host

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"ryoku-cli/internal/browserext"
)

// OniHelper adds Ryoku's browser extension to the person's browsers when Oni
// Helper is turned on, and takes it back when it is turned off.
//
//	oni-helper status                 browsers found, as JSON (no root)
//	oni-helper install [id...]        as the person; asks polkit for the
//	                                  system part a browser needs
//	oni-helper remove [id...]
//	oni-helper install --system id... the root part (pkexec runs this)
//	oni-helper remove --system [id...]
//
// With no id, install acts on every browser that takes the extension
// automatically and remove on every browser it was added to. Install prints
// one line per browser it set up: "<Name>: <what to do next>". Exit 4 means a
// named browser is absent or takes the extension in developer mode only; its
// stderr line says why and gives the developer-mode steps.
func (a *App) OniHelper(args []string) int {
	if len(args) == 0 {
		return ExitUsage
	}
	verb := args[0]
	system := false
	var ids []string
	for _, arg := range args[1:] {
		switch {
		case arg == "--system":
			system = true
		case strings.HasPrefix(arg, "-"):
			return ExitUsage
		default:
			if _, ok := browserext.ByID(arg); !ok {
				return a.usagef("unknown browser %q", arg)
			}
			ids = append(ids, arg)
		}
	}
	env := a.browserEnv()
	switch verb {
	case "status":
		if system || len(ids) > 0 {
			return ExitUsage
		}
		body, err := json.Marshal(env.Status())
		if err != nil {
			return a.failf("encode status: %v", err)
		}
		fmt.Fprintln(a.cfg.Stdout, string(body))
		return ExitOK
	case "install":
		if system {
			return a.oniHelperSystem(env, ids, true)
		}
		return a.oniHelperInstall(env, ids)
	case "remove":
		if system {
			return a.oniHelperSystem(env, ids, false)
		}
		return a.oniHelperRemove(env, ids)
	default:
		return ExitUsage
	}
}

func (a *App) usagef(format string, args ...any) int {
	fmt.Fprintf(a.cfg.Stderr, "ryoku-host: "+format+"\n", args...)
	return ExitUsage
}

func (a *App) browserEnv() browserext.Env {
	if a.cfg.BrowserEnv != nil {
		return a.cfg.BrowserEnv.Defaults()
	}
	return browserext.DefaultEnv()
}

func (a *App) oniHelperInstall(env browserext.Env, ids []string) int {
	if a.cfg.UID == 0 {
		return a.failf("run oni-helper install as yourself; it asks for the system part")
	}
	named := len(ids) > 0
	targets, code := a.oniHelperTargets(env, ids)
	if code != ExitOK {
		return code
	}
	var system []string
	var failed []string
	var done []browserext.Browser
	for _, b := range targets {
		if ok, reason := env.Auto(b); !ok {
			// Developer mode still needs the native host.
			if _, err := env.EnsureHost(b); err != nil {
				failed = append(failed, err.Error())
			}
			if named {
				fmt.Fprintf(a.cfg.Stderr, "ryoku-host: %s: %s %s\n", b.Name, reason, env.ManualSteps(b))
				code = ExitAbsent
			}
			continue
		}
		needs, err := env.InstallUser(b)
		if err != nil {
			failed = append(failed, b.Name+": "+err.Error())
			continue
		}
		if needs {
			system = append(system, b.ID)
		}
		done = append(done, b)
	}
	sysFailed := false
	if len(system) > 0 {
		if res := a.run("pkexec", append([]string{"/usr/bin/ryoku-host", "oni-helper", "install", "--system"}, system...)...); res.Code != 0 {
			sysFailed = true
			failed = append(failed, "the system part for "+strings.Join(system, ", ")+" was not added (authentication refused or failed)")
		}
	}
	// Say where each browser stands now, and what the person does next.
	for _, b := range done {
		if sysFailed && slices.Contains(system, b.ID) {
			continue
		}
		st := env.BrowserStatus(b)
		line := st.Next
		if line == "" {
			line = st.Reason
		}
		fmt.Fprintf(a.cfg.Stdout, "%s: %s\n", b.Name, line)
	}
	if len(failed) > 0 {
		return a.failf("%s", strings.Join(failed, "; "))
	}
	return code
}

func (a *App) oniHelperRemove(env browserext.Env, ids []string) int {
	if a.cfg.UID == 0 {
		return a.failf("run oni-helper remove as yourself; it asks for the system part")
	}
	var targets []browserext.Browser
	if len(ids) == 0 {
		targets = browserext.Browsers
	} else {
		for _, id := range ids {
			b, _ := browserext.ByID(id)
			targets = append(targets, b)
		}
	}
	recorded := map[string]bool{}
	for _, id := range env.RecordedBrowsers() {
		recorded[id] = true
	}
	var failed, system []string
	for _, b := range targets {
		if err := env.RemoveUser(b); err != nil {
			failed = append(failed, err.Error())
		}
		if recorded[b.ID] {
			system = append(system, b.ID)
		}
	}
	if len(system) > 0 {
		if res := a.run("pkexec", append([]string{"/usr/bin/ryoku-host", "oni-helper", "remove", "--system"}, system...)...); res.Code != 0 {
			failed = append(failed, "the system part stays until it is removed with authentication")
		}
	}
	if len(failed) > 0 {
		return a.failf("%s", strings.Join(failed, "; "))
	}
	return ExitOK
}

// oniHelperTargets resolves the browsers to install into: the named ones
// (each must be here), or every browser present.
func (a *App) oniHelperTargets(env browserext.Env, ids []string) ([]browserext.Browser, int) {
	var out []browserext.Browser
	if len(ids) == 0 {
		for _, b := range browserext.Browsers {
			if env.Present(b) {
				out = append(out, b)
			}
		}
		return out, ExitOK
	}
	for _, id := range ids {
		b, _ := browserext.ByID(id)
		if !env.Present(b) {
			fmt.Fprintf(a.cfg.Stderr, "ryoku-host: %s is not installed\n", b.Name)
			return nil, ExitAbsent
		}
		out = append(out, b)
	}
	return out, ExitOK
}

// oniHelperSystem is the root part. It touches only fixed paths with fixed
// content naming the package's own files, so the browser list is the only
// input it takes.
func (a *App) oniHelperSystem(env browserext.Env, ids []string, install bool) int {
	if a.cfg.UID != 0 {
		return a.failf("oni-helper --system needs root; run it through pkexec")
	}
	if install && len(ids) == 0 {
		return ExitUsage
	}
	if !install && len(ids) == 0 {
		ids = env.RecordedBrowsers()
	}
	var failed []string
	for _, id := range ids {
		b, _ := browserext.ByID(id)
		var err error
		if install {
			if !b.Gecko && b.SystemExternal == "" {
				continue
			}
			err = env.InstallSystem(b)
		} else {
			err = env.RemoveSystem(b)
		}
		if err != nil {
			failed = append(failed, b.Name+": "+err.Error())
		}
	}
	if len(failed) > 0 {
		return a.failf("%s", strings.Join(failed, "; "))
	}
	return ExitOK
}
