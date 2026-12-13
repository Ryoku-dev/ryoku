#version 440
#extension GL_GOOGLE_include_directive : require
#include "sandgrain.glsl"

layout(location = 0) in vec2 v_uv;
layout(location = 1) in float v_alpha;
layout(location = 2) in float v_bright;
layout(location = 3) in float v_mix;
layout(binding = 1) uniform sampler2D oldTex;
layout(binding = 2) uniform sampler2D newTex;
layout(location = 0) out vec4 fragColor;

vec3 grain(sampler2D frame, vec2 uv) {
    vec3 center = texture(frame, uv).rgb;
    if (sharpen == 0) return center;
    vec2 d = 0.5 / grid;
    vec3 sides = texture(frame, uv + vec2(d.x, 0)).rgb + texture(frame, uv - vec2(d.x, 0)).rgb
               + texture(frame, uv + vec2(0, d.y)).rgb + texture(frame, uv - vec2(0, d.y)).rgb;
    return clamp(center + 0.35 * (center - 0.25 * sides), 0.0, 1.0);
}

void main() {
    vec2 uv = clamp(v_uv, 0.0, 1.0);
    vec3 rgb;
    if (v_mix <= 0.001) rgb = grain(oldTex, uv);
    else if (v_mix >= 0.999) rgb = grain(newTex, uv);
    else rgb = mix(grain(oldTex, uv), grain(newTex, uv), v_mix);
    fragColor = vec4(min(rgb * v_bright, vec3(1.0)), 1.0) * (v_alpha * qt_Opacity);
}
