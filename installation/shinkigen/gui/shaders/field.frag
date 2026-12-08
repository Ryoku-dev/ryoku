#version 440
// the ground of the film: an LED dot matrix of `ink` at 5 % over an opaque `ground`. Dots
// near the pointer swell toward 0.45 of the pitch and brighten to 18 %, with a smooth
// falloff; `reveal` (0..1) is a radial front from the centre that lights the matrix for the
// intro, its leading edge a little brighter than the rest; `time` only drives a faint
// per-dot shimmer (the frame passes 0 when not ambient)
layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;
layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    vec2 size;
    float pitch;
    vec2 pointer;
    float radius;
    float time;
    vec4 ink;
    vec4 ground;
    float reveal;
};

float hash12(vec2 p) {
    vec3 p3 = fract(vec3(p.xyx) * 0.1031);
    p3 += dot(p3, p3.yzx + 33.33);
    return fract((p3.x + p3.y) * p3.z);
}

void main() {
    vec2 p = qt_TexCoord0 * size;
    float pt = max(pitch, 2.0);
    vec2 cid = floor(p / pt);
    vec2 centre = (cid + 0.5) * pt;
    float h = hash12(cid);

    // the pointer's pull: a smooth bell over `radius`
    float k = 0.0;
    if (radius > 0.5) {
        float dp = length(centre - pointer) / radius;
        k = 1.0 - smoothstep(0.0, 1.0, dp);
        k *= k;
    }

    // the intro front: each dot lights as the ring from the centre passes it
    vec2 half_ = max(size * 0.5, vec2(1.0));
    float rd = length(centre - half_) / length(half_);
    float lp = clamp((reveal * 1.2 - rd - h * 0.08) / 0.12, 0.0, 1.0);
    float edge = lp * (1.0 - lp) * 4.0;

    float r = mix(0.12, 0.45, k) * pt * (0.35 + 0.65 * lp);
    float d = length(p - centre);
    float cov = 1.0 - smoothstep(r - 0.75, r + 0.75, d);

    float shimmer = 1.0 + 0.16 * sin(time * 1.7 + h * 6.2832);
    float a = mix(0.05, 0.18, k) * shimmer + 0.10 * edge;
    a *= lp * cov * ink.a;

    vec3 col = mix(ground.rgb, ink.rgb, clamp(a, 0.0, 1.0));
    fragColor = vec4(col, 1.0) * qt_Opacity;
}
