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
		d.applyThemeMirror()
		d.waitThemePolicy()
		if err := d.themePolicyErr(); err != nil {
			return nil, err
		}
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

// applyThemeMirror queues a mirror-only repair through the same worker, so the
// doctor's sync serializes with policy changes without reapplying them.
func (d *daemon) applyThemeMirror() {
	d.themeMu.Lock()
	d.themeMirrorPending = true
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
		if !d.themePending && !d.themeMirrorPending {
			d.themeRunning = false
			close(d.themeIdle)
			d.themeIdle = nil
			d.themeMu.Unlock()
			return
		}
		// A full apply writes the mirror too, so it takes precedence over a
		// queued mirror-only repair.
		mirrorOnly := !d.themePending
		d.themePending = false
		d.themeMirrorPending = false
		d.themeMu.Unlock()
		var err error
		if mirrorOnly {
			err = d.applyThemeMirrorNow()
		} else {
			err = d.applyThemePolicyNow()
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "ryogami: theme policy: %v\n", err)
		}
		d.themeMu.Lock()
		d.themeErr = err
		d.themeMu.Unlock()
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

// themePolicyErr reports the worker's last apply error, nil once an apply has
// succeeded again. Callers read it after waitThemePolicy.
func (d *daemon) themePolicyErr() error {
	d.themeMu.Lock()
	defer d.themeMu.Unlock()
	return d.themeErr
}

func (d *daemon) applyThemePolicyNow() error {
	switch colourPolicy(d) {
	case "wallpaper":
		if err := ensureWallpaperTheme(); err != nil {
			return err
		}
		return shellColours("wallpaper")
	case "fixed":
		name := d.settingString("theme.staticTheme")
		if name == "custom" {
			id, err := d.buildCustomSeedTheme(d.settingString("theme.customColors"))
			if err != nil {
				fmt.Fprintf(os.Stderr, "ryogami: theme custom seed: %v\n", err)
				return err
			}
			name = id
		}
		if err := shellTheme(name); err != nil {
			return err
		}
		return shellColours("wallpaper")
	case "ryoku":
		// Ryoku colours style Ryoku's own surfaces while bars, terminals, and apps
		// keep following the wallpaper palette.
		if err := ensureWallpaperTheme(); err != nil {
			return err
		}
		return shellColours("ryoku")
	}
	return nil
}

// applyThemeMirrorNow repairs only the colours mirror, never the shell theme,
// so a doctor repair cannot change the visible scheme. The mapping matches the
// doctor's expectedShellColours.
func (d *daemon) applyThemeMirrorNow() error {
	want := "wallpaper"
	if colourPolicy(d) == "ryoku" {
		want = "ryoku"
	}
	return shellColours(want)
}

// themeNameFollowsWallpaper reports whether a shell theme name means the
// desktop wears the wallpaper palette rather than a chosen scheme.
func themeNameFollowsWallpaper(name string) bool {
	return name == "" || name == "Wallpaper" || name == "Default"
}

func ensureWallpaperTheme() error {
	name := shellThemeName()
	if themeNameFollowsWallpaper(name) && followWallpaperOn() {
		return nil
	}
	return shellTheme("Wallpaper")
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
