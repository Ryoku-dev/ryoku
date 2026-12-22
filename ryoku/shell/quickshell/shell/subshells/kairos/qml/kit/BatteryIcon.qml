import shell.services

Icon {
    size: 16
    filled: true
    color: Battery.low ? Md.error : Md.inkMuted
    name: Battery.charging ? "battery_charging_full"
        : Battery.pct >= 95 ? "battery_full"
        : "battery_" + Math.max(0, Math.min(6, Math.floor(Battery.pct / 14.3))) + "_bar"
}
