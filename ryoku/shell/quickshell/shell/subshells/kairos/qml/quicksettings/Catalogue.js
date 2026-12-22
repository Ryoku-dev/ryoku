.pragma library

var ids = ["wifi", "bluetooth", "dnd", "night", "power", "mic", "awake", "shot",
    "record", "game", "clipboard", "wallpaper", "tailscale"];

function signalGlyph(strength) {
    var v = Number(strength || 0);
    if (v > 75) return "signal_wifi_4_bar";
    if (v > 50) return "network_wifi_3_bar";
    if (v > 25) return "network_wifi_2_bar";
    if (v > 0) return "network_wifi_1_bar";
    return "signal_wifi_0_bar";
}
