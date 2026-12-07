#version 440
// a social card's face: a `grid` x `grid` dot matrix. At `morph` 0 it is the platform glyph
// as lit LED dots (sized by the glyph's cover in each cell, unlit cells a faint ink dot);
// at `morph` 1 it is the QR code, crisp square modules in ink on an opaque paper plate,
// one module of quiet zone each side. Each cell morphs on its own stagger and passes
// through a bright accent state on the way; a foil sheen slides with `tilt`.
// Taps per pixel: 4 glyph, 1 qr.
layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;
layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    vec2 size;
    float grid;
    float morph;
    vec4 ink;
    vec4 accent;
    vec4 paper;
    float time;
    vec2 tilt;
};
layout(binding = 1) uniform sampler2D glyph;
layout(binding = 2) uniform sampler2D qr;

float hash12(vec2 p) {
    vec3 p3 = fract(vec3(p.xyx) * 0.1031);
    p3 += dot(p3, p3.yzx + 33.33);
    return fract((p3.x + p3.y) * p3.z);
}

// a rounded box centred in the cell, half size `hs`, corner radius `cr`, in cell units
float boxSdf(vec2 f, float hs, float cr) {
    vec2 q = abs(f - 0.5) - vec2(hs - cr);
    return length(max(q, 0.0)) + min(max(q.x, q.y), 0.0) - cr;
}

void main() {
    vec2 uv = qt_TexCoord0;
    float g = max(floor(grid + 0.5), 3.0);
    vec2 cid = floor(uv * g);
    vec2 f = uv * g - cid;
    float h = hash12(cid);
    vec2 cellPx = max(size / g, vec2(1.0));
    float aa = 0.75 / min(cellPx.x, cellPx.y);

    // the glyph's cover in this cell, from four samples across it
    float cover = (texture(glyph, (cid + vec2(0.3, 0.3)) / g).a
                 + texture(glyph, (cid + vec2(0.7, 0.3)) / g).a
                 + texture(glyph, (cid + vec2(0.3, 0.7)) / g).a
                 + texture(glyph, (cid + vec2(0.7, 0.7)) / g).a) * 0.25;

    // the module: the qr texture is (grid - 2) modules a side inside one quiet module
    float mods = g - 2.0;
    vec2 m = cid - 1.0;
    float inside = step(0.0, m.x) * step(0.0, m.y) * step(m.x, mods - 1.0) * step(m.y, mods - 1.0);
    float dark = step(0.5, texture(qr, (clamp(m, vec2(0.0), vec2(mods - 1.0)) + 0.5) / mods).r) * inside;

    // this cell's own progress
    float p = smoothstep(0.0, 1.0, morph * 1.6 - h * 0.6);
    float transit = p * (1.0 - p) * 4.0;

    // glyph dot: lit cells sized by cover, unlit cells a small faint dot of the panel
    float lit = smoothstep(0.08, 0.6, cover);
    float rg = mix(0.14, 0.45, lit);
    // module: dark modules overlap a hair so neighbours join without seams
    float target = dark * (0.5 + aa * 1.5);
    float hs = mix(rg, target, p);
    float cr = mix(rg, 0.0, p);
    float sd = boxSdf(f, hs, min(cr, hs));
    float cov = 1.0 - smoothstep(-aa, aa, sd);

    // brightness: unlit panel dots are faint and fade out as the cell morphs; lit dots
    // twinkle a little with time; modules are full ink
    float twinkle = 0.92 + 0.08 * sin(time * 2.1 + h * 6.2832);
    float glyphAlpha = mix(0.10, twinkle, lit);
    float alpha = mix(glyphAlpha, 1.0, p * dark) * mix(1.0, dark, p);
    vec3 col = mix(ink.rgb, accent.rgb, clamp(transit * 0.9 + lit * (1.0 - p) * 0.12, 0.0, 1.0));

    // foil sheen across the dots, held back once the code must scan
    float along = uv.x * 0.75 + uv.y * 0.35 - (0.55 + tilt.x * 0.6 + tilt.y * 0.25);
    float sheen = exp(-along * along / 0.012) * mix(0.45, 0.12, morph);
    col = mix(col, accent.rgb, sheen);

    vec4 dot_ = vec4(col, 1.0) * cov * alpha * ink.a;

    // the paper plate fades in with the morph
    float paperA = smoothstep(0.0, 1.0, morph) * paper.a;
    vec3 paperRgb = mix(paper.rgb, accent.rgb, sheen * 0.15);
    vec4 plate = vec4(paperRgb, 1.0) * paperA;

    fragColor = (dot_ + plate * (1.0 - dot_.a)) * qt_Opacity;
}
