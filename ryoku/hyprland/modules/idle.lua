-- A display that drops off and returns while the screens are idle-off comes
-- back powered on and shows the lock screen to an empty room. ryoku-idle knows
-- whether the screens are meant to be off, and does nothing when they are not.
hl.on("monitor.added", function()
    hl.exec_cmd("command -v ryoku-idle >/dev/null 2>&1 && ryoku-idle output-sync")
end)
