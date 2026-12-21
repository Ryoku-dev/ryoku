// ryoku/hub/quickshell/shaders/sweep.frag (sha256 68890f527f1d) at desktop 1f47947a0, in GLSL ES
// 3.00: its uniform block as plain uniforms of the same names (src/render/fx/pass.ts sets them).
precision highp float;
// a light that crosses the whole card now and then, as foil catches a lamp: a soft diagonal
// band at `pos` (it travels from -0.4 to 1.4), with a thin bright core
in vec2 qt_TexCoord0;
out vec4 fragColor;
uniform float qt_Opacity;
uniform vec4 tint;
uniform vec2 size;
uniform float pos;
uniform float cut;

void main() {
    vec2 uv = qt_TexCoord0;
    vec2 p = uv * size;
    vec2 q = min(p, size - p);
    float inside = step(cut, q.x + q.y);
    float d = uv.x * 0.8 + uv.y * 0.45 - pos;
    float band = exp(-d * d / 0.006) * 0.35 + exp(-d * d / 0.0004) * 0.4;
    fragColor = vec4(mix(tint.rgb, vec3(1.0), 0.5), 1.0) * band * inside * qt_Opacity;
}
