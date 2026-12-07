#version 440
// the figure renderer: a cut-out photograph (`source`, alpha matte) drawn as one of four
// looks on a `cell` px grid. 0 photo: grey stone toned toward the ink's hue; 1 dither: a
// crisp 1-bit 8x8 ordered dither; 2 ascii: glyphs from the `atlas` ramp, sparse to dense;
// 3 dots: round LED dots sized by tone. Tone is taken relative to the ink, so the light
// parts of the stone carry the ink in a dark look and the shadows carry it in a light one.
// `reveal` (0..1) resolves the figure cell by cell (hash dissolve, ascii scramble, dots
// growing), and a pointer lens of `lensRadius` shows `lensMode` inside a thin accent ring.
// Taps per pixel: 1 source at the pixel, 4 source across the cell, 1 atlas.
layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;
layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    vec2 size;
    float mode;
    float cell;
    vec4 ink;
    vec4 accent;
    float reveal;
    float scramble;
    vec2 pointer;
    float lensRadius;
    float lensMode;
    vec2 atlasGrid;
    float glyphs;
    float time;
    vec3 levels;
    float scan;
};
layout(binding = 1) uniform sampler2D source;
layout(binding = 2) uniform sampler2D atlas;

const vec3 LUMA = vec3(0.299, 0.587, 0.114);

float hash12(vec2 p) {
    vec3 p3 = fract(vec3(p.xyx) * 0.1031);
    p3 += dot(p3, p3.yzx + 33.33);
    return fract((p3.x + p3.y) * p3.z);
}

// bit k of v, k a power of two; plain float arithmetic, as legacy GLSL has no bit ops
float bitOf(float v, float k) { return mod(floor(v / k), 2.0); }

// the 8x8 Bayer threshold by bit interleave: for each bit, (x xor y) above y, reversed
float bayer8(vec2 pos) {
    vec2 f = mod(floor(pos), 8.0);
    float x0 = bitOf(f.x, 1.0), x1 = bitOf(f.x, 2.0), x2 = bitOf(f.x, 4.0);
    float y0 = bitOf(f.y, 1.0), y1 = bitOf(f.y, 2.0), y2 = bitOf(f.y, 4.0);
    float v = abs(x0 - y0) * 32.0 + y0 * 16.0
            + abs(x1 - y1) * 8.0 + y1 * 4.0
            + abs(x2 - y2) * 2.0 + y2;
    return (v + 0.5) / 64.0;
}

float unpremulLum(vec4 c) {
    return c.a > 0.0001 ? dot(c.rgb / c.a, LUMA) : 0.0;
}

// black point, white point, gamma: applied to every luminance before any look
float level(float lum) {
    float t = clamp((lum - levels.x) / max(0.001, levels.y - levels.x), 0.0, 1.0);
    return pow(t, max(levels.z, 0.001));
}

// grey stone: the photograph's luminance, toned toward the ink's hue
vec3 stone(float lum) {
    float l = smoothstep(0.02, 0.98, lum);
    float peak = max(max(ink.r, ink.g), max(ink.b, 0.001));
    return vec3(l) * mix(vec3(1.0), ink.rgb / peak, 0.35);
}

void main() {
    vec2 uv = qt_TexCoord0;
    vec2 p = uv * size;
    float cs = max(cell, 1.0);
    vec2 cid = floor(p / cs);
    vec2 f = (p - cid * cs) / cs;
    float h = hash12(cid);
    vec2 px2uv = 1.0 / max(size, vec2(1.0));

    // the pixel, and the cell's tone from four samples across it
    vec4 sPx = texture(source, uv);
    vec4 s00 = texture(source, (cid + vec2(0.25, 0.25)) * cs * px2uv);
    vec4 s10 = texture(source, (cid + vec2(0.75, 0.25)) * cs * px2uv);
    vec4 s01 = texture(source, (cid + vec2(0.25, 0.75)) * cs * px2uv);
    vec4 s11 = texture(source, (cid + vec2(0.75, 0.75)) * cs * px2uv);
    vec4 sC = (s00 + s10 + s01 + s11) * 0.25;
    float matte = sC.a;
    float gate = step(0.5, matte);
    float inkIsLight = step(0.5, dot(ink.rgb, LUMA));
    float lumC = level(unpremulLum(sC));
    float tone = mix(1.0 - lumC, lumC, inkIsLight);

    // the cell's gradient from the same four samples (y grows downward); an off-matte
    // sample reads black, so the silhouette draws as an edge too
    float l00 = level(unpremulLum(s00)), l10 = level(unpremulLum(s10));
    float l01 = level(unpremulLum(s01)), l11 = level(unpremulLum(s11));
    vec2 grad = vec2((l10 + l11) - (l00 + l01), (l01 + l11) - (l00 + l10)) * 0.5;
    float edge = smoothstep(0.08, 0.25, length(grad));
    float isEdge = step(0.5, edge);
    // the edge runs across the gradient: its angle in [0, pi) is binned to 0, 45, 90 and
    // 135 degrees; the atlas carries the edge glyphs after the ramp in the order
    // dash, slash, bar, backslash (indices 0..3)
    float theta = atan(grad.x, -grad.y);
    float bin = mod(floor(mod(theta + 3.14159265 / 8.0, 3.14159265) / (3.14159265 / 4.0)), 4.0);
    float dir = bin < 0.5 ? 0.0 : bin < 1.5 ? 3.0 : bin < 2.5 ? 2.0 : 1.0;

    // ascii: the cell's own progress; unsettled cells flicker a random glyph at ~16 Hz;
    // cells darker than the cutoff stay blank so the shadows read as space
    float n = max(glyphs, 1.0);
    float q = reveal * 1.4 - h * 0.4;
    float settled = step(1.0, q);
    float lit = max(step(0.07, tone), isEdge);
    float tick = floor(mod(scramble * 16.0, 4096.0));
    float rnd = hash12(cid + tick * vec2(7.13, 3.71));
    float idxTone = clamp(floor(tone * n), min(1.0, n - 1.0), n - 1.0);
    float idxFinal = isEdge > 0.5 ? n + dir : idxTone;
    float idxRnd = 1.0 + min(floor(rnd * (n - 1.0)), n - 2.0);
    float idx = settled > 0.5 ? idxFinal : max(idxRnd, 0.0);
    vec2 grid = max(atlasGrid, vec2(1.0));
    vec2 tile = vec2(mod(idx, grid.x), floor(idx / grid.x));
    vec2 inTile = clamp(f, vec2(0.02), vec2(0.98));
    float glyphA = texture(atlas, (tile + inTile) / grid).a;

    // the hash front shared by photo and dither, its leading cells lit in the accent
    float vis = reveal > h ? 1.0 : 0.0;
    float settle = 1.0 - smoothstep(0.88, 1.0, reveal);
    float flash = vis * (1.0 - smoothstep(0.0, 0.08, reveal - h)) * settle;

    // 0 photo
    vec3 photoRgb = mix(stone(level(unpremulLum(sPx))), accent.rgb, flash * 0.55);
    vec4 photo = vec4(photoRgb, 1.0) * sPx.a * vis;

    // 1 dither, one bit per cell
    float on = step(bayer8(cid), clamp((tone - 0.5) * 1.25 + 0.5, 0.0, 1.0));
    vec3 ditherRgb = mix(ink.rgb, accent.rgb, flash);
    vec4 dither = vec4(ditherRgb, 1.0) * on * gate * vis * ink.a;

    // 2 ascii
    float pc = clamp(q, 0.0, 1.0);
    float appear = smoothstep(0.0, 0.08, q);
    float tint = settled * (1.0 - smoothstep(0.0, 0.12, q - 1.0)) * settle;
    vec3 asciiRgb = mix(ink.rgb, accent.rgb, tint);
    float bright = settled > 0.5 && isEdge > 0.5 ? 1.0 : mix(0.4, 1.0, tone);
    vec4 ascii = vec4(asciiRgb, 1.0) * glyphA * bright * mix(0.35, 1.0, pc)
               * appear * gate * lit * ink.a;

    // 3 dots, round with a soft lit core, growing in as the figure resolves
    float lp = clamp(reveal * 1.3 - h * 0.3, 0.0, 1.0);
    lp = lp * lp * (3.0 - 2.0 * lp);
    float r = mix(0.08, 0.46, sqrt(tone)) * cs * lp;
    float d = length((f - 0.5) * cs);
    float cov = 1.0 - smoothstep(r - 0.75, r + 0.75, d);
    float core = 0.8 + 0.2 * (1.0 - clamp(d / max(r, 0.001), 0.0, 1.0));
    vec3 dotRgb = mix(ink.rgb * core, accent.rgb, lp * (1.0 - lp) * 2.0);
    vec4 dots = vec4(dotRgb, 1.0) * cov * gate * ink.a;

    vec4 shaded = mode < 0.5 ? photo : mode < 1.5 ? dither : mode < 2.5 ? ascii : dots;
    vec4 inLens = lensMode < 0.5 ? photo : lensMode < 1.5 ? dither : lensMode < 2.5 ? ascii : dots;

    // the build-up scan: rows above the scan line show lensMode, the rest mode; the line
    // sits on a whole pixel, 2 px tall, drawn in the accent over the figure only
    float scanOn = step(0.0001, scan) * (1.0 - step(1.0, scan));
    float scanY = floor(clamp(scan, 0.0, 1.0) * size.y + 0.5);
    float above = scan >= 1.0 ? 1.0 : step(p.y, scanY) * scanOn;
    vec4 base = mix(shaded, inLens, above);
    float scanLine = scanOn * step(scanY - 1.0, p.y) * step(p.y, scanY + 1.0) * sPx.a;

    // the pointer lens: its own look inside, a 1 px accent ring, a faint fill off the stone
    float lensOn = step(0.5, lensRadius) * smoothstep(0.0, 0.35, reveal);
    float dl = length(p - pointer);
    float inner = lensOn * (1.0 - smoothstep(lensRadius - 0.75, lensRadius + 0.75, dl));
    float ring = lensOn * (1.0 - smoothstep(0.5, 1.25, abs(dl - lensRadius)));

    vec4 col = mix(base, inLens, inner);
    float fillA = 0.06 * inner * (1.0 - sPx.a) * accent.a;
    col += vec4(accent.rgb, 1.0) * fillA * (1.0 - col.a);
    float ra = ring * accent.a;
    col = col * (1.0 - ra) + vec4(accent.rgb, 1.0) * ra;
    float sa = scanLine * accent.a;
    col = col * (1.0 - sa) + vec4(accent.rgb, 1.0) * sa;

    fragColor = col * qt_Opacity;
}
