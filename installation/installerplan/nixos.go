package installerplan

// ResolveNixOS exposes only settings accepted by the native ISO backend.
// It consumes app IDs directly, never Arch package names or download scripts.
func ResolveNixOS() EditionPlan {
	plan := ResolveSource("nixos")
	delete(plan.choices, FileManager)
	for kind, options := range plan.choices {
		var keep []Availability
		for _, option := range options {
			id := option.Choice.ID
			if kind == Browser && id != "firefox" && id != "chromium" {
				continue
			}
			if kind == LoginShell && id != "fish" && id != "zsh" {
				continue
			}
			keep = append(keep, option)
		}
		plan.choices[kind] = keep
	}
	plan.components = nil
	for _, c := range Components() {
		switch c.ID {
		case "prompt", "fastfetch", "yazi", "cli-tools", "pavucontrol", "songrec", "openrgb", "upscale", "gamescope", "gamemode", "mangohud", "vm", "mise":
			c.DefaultOn = true
		case "git-tools", "localsend", "flatpak", "go", "pytools":
			c.DefaultOn = false
		default:
			continue
		}
		c.Packages = nil
		plan.components = append(plan.components, ComponentAvailability{Component: c, Available: true})
	}
	return plan
}
