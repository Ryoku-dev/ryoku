// ryoku/hub/quickshell/shaders/foil.frag (sha256 f4418a1ed4d9) at desktop 1f47947a0, in GLSL ES
// 3.00: its uniform block as plain uniforms of the same names (src/render/fx/pass.ts sets them).
precision highp float;
// a holo foil as a trading card has it: a soft wash of the palette's four state colours in
// broad diagonal bands, and one sheen of light across it, both sliding as the card tilts
// (`shift`). Smooth, never dotted, and held to a low opacity so what lies on it stays read
in vec2 qt_TexCoord0;
out vec4 fragColor;
uniform float qt_Opacity;
uniform vec4 c1;
uniform vec4 c2;
uniform vec4 c3;
uniform vec4 c4;
uniform vec2 size;
uniform vec2 shift;
uniform float strength;
uniform float cut;
uniform float etch;

vec3 band(float t) {
    float f = fract(t) * 4.0;
    vec3 a = f < 1.0 ? c1.rgb : f < 2.0 ? c2.rgb : f < 3.0 ? c3.rgb : c4.rgb;
    vec3 b = f < 1.0 ? c2.rgb : f < 2.0 ? c3.rgb : f < 3.0 ? c4.rgb : c1.rgb;
    return mix(a, b, smoothstep(0.0, 1.0, fract(f)));
}

void main() {
    vec2 uv = qt_TexCoord0;
    // a cut corner stays clear, so the foil keeps the card's shape
    vec2 p = uv * size;
    vec2 q = min(p, size - p);
    float inside = step(cut, q.x + q.y);

    float t = uv.x * 0.7 + uv.y * 0.4 + shift.x * 0.35 + shift.y * 0.2;
    vec3 wash = band(t * 0.9);
    float swell = 0.6 + 0.4 * sin(t * 7.0);

    // the sheen: one soft line of light that crosses as the card turns
    float along = uv.x * 0.75 + uv.y * 0.35 - (0.55 + shift.x * 0.6 + shift.y * 0.25);
    float sheen = exp(-along * along / 0.012);

    // an etched card has fine raised lines that catch the wash
    float lines = 0.5 + 0.5 * sin((uv.x * 0.6 - uv.y) * size.y * 0.9);
    swell *= mix(1.0, 0.35 + 0.9 * lines, etch);
    float a = strength * (0.22 * swell + 0.55 * sheen);
    vec3 col = mix(wash, vec3(1.0), sheen * 0.45);
    fragColor = vec4(col, 1.0) * clamp(a, 0.0, 0.6) * inside * qt_Opacity;
}
