function place(x, y, width, height, outputWidth, outputHeight) {
    const gap = 12;
    const left = x + gap + width <= outputWidth ? x + gap : x - gap - width;
    const top = y + gap + height <= outputHeight ? y + gap : y - gap - height;
    return {
        x: Math.max(0, Math.min(left, outputWidth - width)),
        y: Math.max(0, Math.min(top, outputHeight - height))
    };
}

if (typeof module !== 'undefined') module.exports = { place };
