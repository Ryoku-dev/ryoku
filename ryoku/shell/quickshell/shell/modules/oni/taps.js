function tap(previous, now) {
    const times = previous.filter(t => now >= t && now - t <= 900);
    times.push(now);
    return times.length >= 3 ? { open: true, times: [] } : { open: false, times };
}

if (typeof module !== 'undefined') module.exports = { tap };
