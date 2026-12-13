#version 440
#extension GL_GOOGLE_include_directive : require
// Adapted from skwd-paper beta.29 sand_base_gl.frag (MIT, see NOTICE).
layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;
layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    float progress;
    int sandStyle;
    vec2 grid;
    vec4 paper;
};
layout(binding = 1) uniform sampler2D oldTex;
layout(binding = 2) uniform sampler2D newTex;

#include "sand-noise.glsl"

void main() {
    vec2 uv = qt_TexCoord0;
    vec2 cell = min(floor(uv * grid), grid - 1.0);
    vec2 home = (cell + 0.5) / grid;
    float id = float(cell.y * grid.x + cell.x);
    float h = hp(id, 1.0);
    vec2 dc = home - 0.5;
    float rim = pow(mix(clamp(max(abs(dc.x), abs(dc.y)) * 2.0, 0.0, 1.0),
                        clamp(length(dc) * 1.4142136, 0.0, 1.0), 0.25), 1.5);
    float lift = (rim * 0.8 + h * 0.2) * 0.6;
    float land = lift + 0.4;
    if (sandStyle == 11) {
        lift = mix(rim, h, 0.35) * 0.16;
        land = 0.80 + 0.16 * hp(id, 2.0);
    } else if (sandStyle < 8) {
        float dep = sandStyle == 7 ? home.x : 1.0 - rim;
        lift = (dep * 0.65 + h * 0.20) * 0.55 / 1.9;
        float arrival = sandStyle == 7 ? home.x : rim;
        land = 0.20 + 0.62 * (0.04 + (1.0 + arrival * 0.65 + hp(id + 7919.0, 1.0) * 0.20) / 2.3);
    }
    vec4 base = paper;
    if (progress <= lift) base = texture(oldTex, uv);
    else if (progress >= land) base = texture(newTex, uv);
    fragColor = base * qt_Opacity;
}
