// ryoku/hub/quickshell/shaders/rim.frag (sha256 620f27ed6d58) at desktop 1f47947a0, in GLSL ES
// 3.00: its uniform block as plain uniforms of the same names (src/render/fx/pass.ts sets them).
// tex() reads a texture from its top left, as the scene graph's start there.
precision highp float;
// light on the figure from where the pointer stands: the edges that face it catch a rim
// of the accent, and the side towards it lifts a little, so the figure reads as a solid
in vec2 qt_TexCoord0;
out vec4 fragColor;
uniform float qt_Opacity;
uniform vec4 tint;
uniform vec2 texel;
uniform vec2 lightDir;
uniform float strength;
uniform sampler2D source;
vec4 tex(sampler2D s, vec2 c) { return texture(s, vec2(c.x, 1.0 - c.y)); }

void main() {
    vec2 uv = qt_TexCoord0;
    vec4 c = tex(source, uv);
    vec2 off = lightDir * texel;
    float edge = c.a * (1.0 - 0.6 * tex(source, uv + off * 2.0).a - 0.4 * tex(source, uv + off * 5.0).a);
    float side = clamp(dot(uv - 0.5, lightDir) * 1.6 + 0.5, 0.0, 1.0);
    vec3 col = c.rgb * (1.0 + 0.16 * strength * side) + tint.rgb * c.a * edge * strength * 0.55;
    fragColor = vec4(min(col, vec3(c.a)), c.a) * qt_Opacity;
}
