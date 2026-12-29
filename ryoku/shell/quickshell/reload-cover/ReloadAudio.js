function ownsAudio(screen, screens, phase) {
    return screens.length > 0 && screen === screens[0] && (phase === "closing" || phase === "hold");
}

function volumePercent(descriptor) {
    const value = descriptor?.audioVolume ?? 70;
    return typeof value === "number" && isFinite(value)
        ? Math.max(0, Math.min(100, Math.round(value))) : 70;
}
