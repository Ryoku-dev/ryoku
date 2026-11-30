package main

import (
	"fmt"
	"os"
)

// nil means every apply under the wallpaper policy re-asserts follow.
var themeSourceHook func(d *daemon, ev applyEvent) (image string, retheme bool)

func init() {
	// The matugen knobs reach the shell through their own Hub write, so they are not watched here.
	watchSetting("theme.policy", func(d *daemon, key string, _ interface{}) {
		d.applyThemePolicy()
	})
	watchSetting("theme.staticTheme", func(d *daemon, key string, _ interface{}) {
		if colourPolicy(d) == "fixed" {
			d.applyThemePolicy()
		}
	})
	watchSetting("theme.customColors", func(d *daemon, key string, _ interface{}) {
		if colourPolicy(d) == "fixed" && d.settingString("theme.staticTheme") == "custom" {
			d.applyThemePolicy()
		}
	})
	afterApply(rethemeAfterApply)
	registerAction("syncThemePolicy", func(d *daemon, _ map[string]interface{}) (interface{}, error) {
		d.applyThemePolicy()
		d.waitThemePolicy()
		return map[string]interface{}{"ok": true}, nil
	})
}

// colourPolicy is the single colour family. "off" was the old spelling of
// Ryoku's own colours, kept so an existing settings file still loads.
func colourPolicy(d *daemon) string {
	p := d.settingString("theme.policy")
	if p == "off" || p == "" {
		return "ryoku"
	}
	return p
}

func (d *daemon) applyThemePolicy() {
	d.themeMu.Lock()
	d.themePending = true
	if !d.themeRunning {
		d.themeRunning = true
		d.themeIdle = make(chan struct{})
		go d.drainThemePolicy()
	}
	d.themeMu.Unlock()
}

func (d *daemon) drainThemePolicy() {
	for {
		d.themeMu.Lock()
		if !d.themePending {
			d.themeRunning = false
			close(d.themeIdle)
			d.themeIdle = nil
			d.themeMu.Unlock()
			return
		}
		d.themePending = false
		d.themeMu.Unlock()
		d.applyThemePolicyNow()
	}
}

func (d *daemon) waitThemePolicy() {
	d.themeMu.Lock()
	ch := d.themeIdle
	d.themeMu.Unlock()
	if ch != nil {
		<-ch
	}
}

func (d *daemon) applyThemePolicyNow() {
	switch colourPolicy(d) {
	case "wallpaper":
		ensureWallpaperTheme()
		shellColours("wallpaper")
	case "fixed":
		name := d.settingString("theme.staticTheme")
		if name == "custom" {
			id, err := d.buildCustomSeedTheme(d.settingString("theme.customColors"))
			if err != nil {
				fmt.Fprintf(os.Stderr, "ryogami: theme custom seed: %v\n", err)
				return
			}
			name = id
		}
		shellTheme(name)
		shellColours("wallpaper")
	case "ryoku":
		// Ryoku colours style Ryoku's own surfaces while bars, terminals, and apps
		// keep following the wallpaper palette.
		ensureWallpaperTheme()
		shellColours("ryoku")
	}
}

func ensureWallpaperTheme() {
	name := shellThemeName()
	if (name == "" || name == "Wallpaper" || name == "Default") && followWallpaperOn() {
		return
	}
	shellTheme("Wallpaper")
}

// The shell re-tints on every switch; this only re-asserts follow after something moved it off.
func rethemeAfterApply(d *daemon, ev applyEvent) {
	if colourPolicy(d) == "fixed" {
		return
	}
	if themeSourceHook != nil {
		if _, retheme := themeSourceHook(d, ev); !retheme {
			return
		}
	}
	d.applyThemePolicy()
}
