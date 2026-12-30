package doctor

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	i18n "ryoku-i18n"
	wm "ryoku-wm"
)

// ---- reconciler: window-manager plugin builds -------------------------------
//
// A compositor plugin is ABI-locked to the exact compositor build, so a distro
// bumping a dependency between two Ryoku releases leaves an enabled plugin no
// longer loading and a cursor effect or title bar the user turned on silently
// stops. The provider owns the plugin tier (inspect and rebuild); this converges
// the enabled plugins whose receipts no longer match the installed headers.
// Gated on CapPlugins: a compositor with no plugin ABI has nothing to check.

type wmPluginState struct {
	capable   bool
	listed    bool     // the provider answered
	effects   bool     // repairs must use the provider's pin-only path
	stale     []string // enabled, installed, rebuildable, built for another build
	mismatch  []string // incompatible at runtime, no local rebuild would help
	enabled   int
	toolchain bool
	missing   []string
}

var gatherWmPlugins = func() wmPluginState {
	var s wmPluginState
	c := wm.Open()
	if !c.Can(wm.CapPlugins) {
		return s
	}
	s.capable = true
	// The interactive list can load enabled plugins. A check must not.
	out, err := c.Plugins("inspect")
	if err != nil {
		return s
	}
	return parseWmPluginRoster(out)
}

func parseWmPluginRoster(out []byte) wmPluginState {
	s := wmPluginState{capable: true}
	var roster struct {
		Kind      string `json:"kind"`
		Toolchain struct {
			OK      bool     `json:"ok"`
			Missing []string `json:"missing"`
		} `json:"toolchain"`
		Plugins []struct {
			ID          string `json:"id"`
			Enabled     bool   `json:"enabled"`
			Installed   bool   `json:"installed"`
			Current     bool   `json:"current"`
			Status      string `json:"status"`
			Rebuildable bool   `json:"rebuildable"`
			Repair      bool   `json:"repair"`
		} `json:"plugins"`
	}
	if json.Unmarshal(out, &roster) != nil {
		return s
	}
	s.listed = true
	s.effects = roster.Kind == "effects"
	s.toolchain, s.missing = roster.Toolchain.OK, roster.Toolchain.Missing
	for _, p := range roster.Plugins {
		if !p.Enabled {
			continue
		}
		s.enabled++
		needsRepair := p.Installed && !p.Current && p.Rebuildable
		if s.effects {
			needsRepair = p.Repair
		}
		if needsRepair {
			s.stale = append(s.stale, p.ID)
		} else if !s.effects && p.Installed && p.Status == "stale" {
			s.mismatch = append(s.mismatch, p.ID)
		}
	}
	sort.Strings(s.stale)
	sort.Strings(s.mismatch)
	return s
}

// repairWmPlugins rebuilds the stale enabled plugins through the provider and
// reports which ones the builder could not.
func repairWmPlugins(effects bool, ids []string) (map[string]string, error) {
	args := []string{"rebuild", "--stale"}
	if effects {
		args = append(args, "--pinned")
	}
	out, err := wm.Open().Plugins(append(args, ids...)...)
	if err != nil {
		return nil, err
	}
	var res struct {
		Failed map[string]string `json:"failed"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, fmt.Errorf(i18n.T("unreadable builder result: %w"), err)
	}
	return res.Failed, nil
}

// planWmPlugins turns observed state into a result. pure.
func planWmPlugins(s wmPluginState, checkOnly bool, repair func([]string) (map[string]string, error)) recResult {
	res := planPluginRebuild(s, checkOnly, repair)
	if len(s.mismatch) == 0 {
		return res
	}
	detail := i18n.Tf("plugins incompatible with the running compositor: %s", strings.Join(s.mismatch, ", "))
	if res.status == recOK || res.status == recFixed {
		if res.status == recFixed {
			detail = res.detail + ". " + detail
		}
		return warnRes("%s", detail).
			withFix(i18n.T("update the compositor and plugins together, then log out and back in"))
	}
	res.detail += ". " + detail
	return res
}

func planPluginRebuild(s wmPluginState, checkOnly bool, repair func([]string) (map[string]string, error)) recResult {
	if !s.capable {
		return okRes(i18n.T("the window manager has no plugin support"))
	}
	if !s.listed {
		return noteRes(i18n.T("plugin builds not checked (no headers or the provider did not answer)"))
	}
	if len(s.stale) == 0 {
		if s.enabled == 0 {
			return okRes(i18n.T("no plugin enabled"))
		}
		return okRes(i18n.T("%d enabled plugin(s) built for the installed compositor"), s.enabled)
	}
	list := strings.Join(s.stale, ", ")
	toolchainAdvice := fmt.Sprintf(i18n.T("%s, then Ryoku Settings > Windows > Window manager > Rebuild"), doctorInstallAdvice("base-devel", "cmake", "git"))
	if hasPacman() {
		toolchainAdvice = i18n.T("sudo pacman -S --needed base-devel cmake git, then Ryoku Settings > Windows > Window manager > Rebuild")
	}
	if !s.toolchain {
		return warnRes(i18n.T("enabled plugin(s) built for another compositor build and this box cannot rebuild them (missing %s): %s"), strings.Join(s.missing, ", "), list).
			withFix(toolchainAdvice)
	}
	if checkOnly {
		return wouldRes(i18n.T("enabled plugin(s) built for another compositor build: %s"), list).
			withFix(i18n.T("ryoku doctor rebuilds them through the provider"))
	}
	failed, err := repair(s.stale)
	if err != nil {
		return failRes(i18n.T("could not rebuild plugins (%s): %v"), list, err).
			withFix(i18n.T("open Ryoku Settings > Windows > Window manager and use Rebuild, which shows the build log"))
	}
	if len(failed) > 0 {
		names := make([]string, 0, len(failed))
		for id, why := range failed {
			names = append(names, id+": "+why)
		}
		sort.Strings(names)
		return failRes(i18n.T("rebuilt plugins, except %s"), strings.Join(names, "; ")).
			withFix(i18n.T("open Ryoku Settings > Windows > Window manager and use Rebuild, which shows the build log"))
	}
	return fixedRes(i18n.T("rebuilt plugin(s) for the installed compositor: %s"), list)
}

func reconcileWmPlugins(checkOnly bool) recResult {
	s := gatherWmPlugins()
	// the provider's plugin setup from an older version is written again (#1337)
	if s.capable && !checkOnly {
		_, _ = wm.Open().Plugins("refresh")
	}
	return planWmPlugins(s, checkOnly, func(ids []string) (map[string]string, error) {
		return repairWmPlugins(s.effects, ids)
	})
}
