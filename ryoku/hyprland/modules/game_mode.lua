-- This loads after the user's VRR and tearing policy, even on a live toggle.
-- Keep presentation in window_rules and leave ordinary fullscreen apps alone.
hl.config({
  decoration = {
    rounding = 0,
    active_opacity = 1.0,
    inactive_opacity = 1.0,
    blur = { enabled = false },
    shadow = { enabled = false },
  },
  animations = { enabled = false },
})
hl.window_rule({ name = "game-mode-render-unfocused", match = { fullscreen = true }, render_unfocused = true })
