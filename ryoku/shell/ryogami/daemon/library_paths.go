package main

func init() {
	watchSetting("paths.", func(d *daemon, key string, _ interface{}) {
		switch key {
		case "paths.wallpaper", "paths.videoWallpaper":
			// The save waits 300 ms, so reloading first reads the old folder.
			d.flushSettings()
			d.reloadConfig()
			if d.optimizer != nil {
				// Or "Optimise" rewrites the folder the person just left.
				cfg := d.config()
				d.optimizer.setDirs(cfg.wallpaperDir(), cfg.videoDir())
			}
			// The watch scans the new folder once it has it.
			libraryWatch.signalRewatch()
		}
	})
}
