#version 440
// the reaching hands as a 1-bit ordered dither: square cells of `cell` px, each lit when the
// ink under it beats a 4x4 Bayer threshold (plus a faint per-cell shimmer). A wave of `sel`
// leaves the mark and climbs both arms: two fronts half a 4 s loop apart, each easing out
// and widening as it travels, a warm wake behind its crest, fading in at the mark and out
// near the wrist. The crest lights a few more cells as it passes.
// Taps per pixel: 4 per hand.
layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;
layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    vec2 size;
    vec4 humanRect;
    vec4 cyborgRect;
    vec2 mark;
    float reach;
    float cell;
    float time;
    float wave;
    float shimmer;
    vec4 ink;
    vec4 sel;
};
layout(binding = 1) uniform sampler2D human;
layout(binding = 2) uniform sampler2D cyborg;

float hash12(vec2 p) {
    vec3 p3 = fract(vec3(p.xyx) * 0.1031);
    p3 += dot(p3, p3.yzx + 33.33);
    return fract((p3.x + p3.y) * p3.z);
}

float bayer2(vec2 a) {
    a = floor(a);
    return fract(a.x / 2.0 + a.y * a.y * 0.75);
}

float bayer4(vec2 a) {
    return bayer2(0.5 * a) * 0.25 + bayer2(a);
}

// the hand's ink at item point `c`, averaged over the cell
float cover(sampler2D tex, vec4 r, vec2 c, float h) {
    vec2 uv = (c - r.xy) / r.zw;
    if (uv.x < 0.0 || uv.y < 0.0 || uv.x > 1.0 || uv.y > 1.0)
        return 0.0;
    vec2 d = vec2(h) / r.zw;
    return (texture(tex, uv + vec2(-d.x, -d.y)).a + texture(tex, uv + vec2(d.x, -d.y)).a
          + texture(tex, uv + vec2(-d.x, d.y)).a + texture(tex, uv + vec2(d.x, d.y)).a) * 0.25;
}

void main() {
    vec2 p = qt_TexCoord0 * size;
    vec2 cid = floor(p / cell);
    vec2 c = (cid + 0.5) * cell;
    float a = max(cover(human, humanRect, c, cell * 0.25), cover(cyborg, cyborgRect, c, cell * 0.25));
    if (a < 0.05) {
        fragColor = vec4(0.0);
        return;
    }

    // distance along the arms: the vertical leads, so each front is a soft arc up the arm
    float dist = length(vec2((c.x - mark.x) * 0.45, c.y - mark.y));
    float w = 0.0;
    for (int k = 0; k < 2; k++) {
        float ph = fract(time / 4.0 + float(k) * 0.5);
        float front = (1.0 - pow(1.0 - ph, 1.6)) * reach * 1.08;
        float width = (0.05 + 0.13 * ph) * reach;
        float d = dist - front;
        float crest = exp(-(d / width) * (d / width));
        float wake = d < 0.0 ? exp(d / (width * 2.2)) * 0.35 : 0.0;
        float amp = smoothstep(0.0, 0.08, ph) * (1.0 - smoothstep(0.55, 1.0, ph));
        w = max(w, (crest + wake) * amp);
    }
    w = clamp(w, 0.0, 1.0) * wave;

    float sh = 0.05 * shimmer * sin(6.2832 * (time * 0.5 + hash12(cid)));
    float lum = pow(a, 0.8) * (1.0 + 0.35 * w);
    float on = step(bayer4(cid) + sh, lum);
    vec3 col = mix(ink.rgb, sel.rgb, 0.9 * w);
    fragColor = vec4(col, 1.0) * on * ink.a * qt_Opacity;
}
