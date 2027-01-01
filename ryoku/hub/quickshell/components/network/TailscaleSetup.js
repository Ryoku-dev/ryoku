.pragma library

// The shell line that sets Tailscale up, run in a terminal. Every step is safe to repeat, so it
// runs whichever are left; signed in already, Tailscale stays on or off as it was.
// busyText, already quoted for the shell, is all a second window shows.
function script(busyText) {
    return [
        "(",
        "flock -n 9 || { printf '%s\\n' " + busyText + "; exit; }",
        "command -v tailscale >/dev/null || sudo ryoku-host pkg install tailscale || exit",
        "sudo ryoku-host svc --system enable --now tailscaled && sudo tailscale set --operator=\"$(id -un)\" || exit",
        "field() { tailscale status --json | sed -n 's/^ *\"'\"$1\"'\": *\"\\(.*\\)\".*/\\1/p' | head -n 1; }",
        "# once a sign-in expired, \"up\" refuses to run over saved options such as an exit node",
        "if tailscale debug prefs 2>/dev/null | grep -q '\"ControlURL\": *\"http' && [ \"$(field BackendState)\" = NeedsLogin ] &&",
        "  tailscale debug localapi POST /localapi/v0/login-interactive >/dev/null 2>&1; then",
        "  shown=",
        "  while [ \"$(field BackendState)\" = NeedsLogin ]; do",
        "    sleep 2 # a link too old to use is replaced by then",
        "    url=$(field AuthURL)",
        "    if [ -n \"$url\" ] && [ \"$url\" != \"$shown\" ]; then",
        "      shown=$url",
        "      printf '\\nTo authenticate, visit:\\n\\n\\t%s\\n\\n' \"$url\"",
        "    fi",
        "  done",
        "fi",
        "case \"$(field BackendState)\" in Running|Starting|Stopped) exit;; esac",
        "tailscale up",
        ") 9>\"$XDG_RUNTIME_DIR/ryoku-tailscale.lock\""
    ].join("\n");
}
