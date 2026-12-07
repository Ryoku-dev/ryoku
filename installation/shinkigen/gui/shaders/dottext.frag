#version 440
// text as a dot matrix: `source` is the text set white on transparent at the item's size;
// each `pitch` px cell becomes one round dot whose size follows the text's cover of that
// cell (four samples across it). `reveal` (0..1) grows the dots from 0.05 to 0.86 of the
// pitch, each on its own hashed delay, and the dots still growing are lit in the accent;
// `time` gives the lit dots a faint shimmer (pass 0 when not ambient). Taps: 4 source.
layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;
layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    vec2 size;
    float pitch;
    vec4 ink;
    vec4 accent;
    float reveal;
    float time;
};
layout(binding = 1) uniform sampler2D source;

float hash12(vec2 p) {
    vec3 p3 = fract(vec3(p.xyx) * 0.1031);
    p3 += dot(p3, p3.yzx + 33.33);
    return fract((p3.x + p3.y) * p3.z);
}

void main() {
    vec2 p = qt_TexCoord0 * size;
    float pt = max(pitch, 1.5);
    vec2 cid = floor(p / pt);
    vec2 centre = (cid + 0.5) * pt;
    vec2 px2uv = 1.0 / max(size, vec2(1.0));
    float h = hash12(cid);

    // the text's cover of this cell
    float cover = (texture(source, (cid + vec2(0.25, 0.25)) * pt * px2uv).a
                 + texture(source, (cid + vec2(0.75, 0.25)) * pt * px2uv).a
                 + texture(source, (cid + vec2(0.25, 0.75)) * pt * px2uv).a
                 + texture(source, (cid + vec2(0.75, 0.75)) * pt * px2uv).a) * 0.25;
    float body = smoothstep(0.06, 0.55, cover);

    // this dot's own growth, staggered by its hash; 1 everywhere at reveal 1
    float g = clamp((reveal * 1.5 - h * 0.5) / 1.0, 0.0, 1.0);
    g = g * g * (3.0 - 2.0 * g);
    float diameter = mix(0.05, 0.86, g) * pt * sqrt(body);
    float r = diameter * 0.5;
    float d = length(p - centre);
    float cov = 1.0 - smoothstep(r - 0.6, r + 0.6, d);
    float appear = smoothstep(0.0, 0.12, reveal * 1.5 - h * 0.5);

    float growing = g * (1.0 - g) * 4.0;
    vec3 col = mix(ink.rgb, accent.rgb, clamp(growing * 1.2, 0.0, 1.0));
    float shimmer = 1.0 - 0.06 * (0.5 + 0.5 * sin(time * 1.9 + h * 6.2832));
    float a = cov * appear * step(0.0001, body) * shimmer;

    fragColor = vec4(col, 1.0) * a * ink.a * qt_Opacity;
}
