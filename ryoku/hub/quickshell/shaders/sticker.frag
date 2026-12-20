#version 440

// The same ink map drives both finishes. Sample at cell centres so the
// decorative edges never decide a bit, even on fractional scale displays.
layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;
layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    vec4 tint;
    float prism;
    float sweep;
};
layout(binding = 1) uniform sampler2D source;

float bright(vec2 cell) {
    return step(0.5, texture(source, (cell + 0.5) / 37.0).r);
}

void main() {
    vec2 uv = qt_TexCoord0;
    vec2 p = uv * 37.0;
    vec2 cell = floor(p);
    vec2 q = fract(p) - 0.5;
    vec2 sides = min(p, 37.0 - p);
    float edge = min(sides.x, sides.y);

    // Light moves over enamel and metal without swapping their luminance.
    float u = uv.x * 0.71 + uv.y * 0.43;
    float glint = exp(-180.0 * (u - sweep) * (u - sweep));
    float polish = 0.5 + 0.5 * cos(24.0 * u - sweep * 2.0);
    vec3 rainbow = 0.5 + 0.5 * cos(9.0 * u + vec3(0.0, 2.1, 4.2) - 2.5 * sweep);
    vec3 hue = mix(tint.rgb, rainbow, prism);
    vec3 metal = mix(hue, vec3(1.0), 0.05 + 0.38 * polish + 0.50 * glint);
    float luma = dot(metal, vec3(0.299, 0.587, 0.114));
    metal = mix(metal, vec3(1.0), max(0.0, 0.76 - luma) / max(0.01, 1.0 - luma));
    vec3 enamel = vec3(0.026, 0.030, 0.052) + hue * (0.055 + glint * 0.13);

    float mask;
    if (edge < 4.0) {
        // The reader locates a continuous dark line between two bright
        // bands. Keep their widths at the original cell pitch.
        mask = step(0.92, edge) - step(2.0, edge) + step(3.0, edge);
        float bevel = abs(edge - 0.36);
        mask += (1.0 - smoothstep(0.06, 0.20, bevel)) * 0.71;
    } else {
        // Foil joins neighbouring lights into rounded bars. Prism uses
        // individual studs. Both leave a solid centre for the scanner.
        float join = (1.0 - prism) * bright(cell + vec2(sign(q.x), 0.0));
        vec2 v = vec2(q.x * (1.0 - join), q.y);
        float distance = length(v);
        mask = bright(cell) * (1.0 - smoothstep(0.405, 0.535, distance));
        metal = mix(metal, vec3(1.0), 0.33 * (0.5 - q.y));
    }
    fragColor = vec4(mix(enamel, metal, mask), 1.0) * qt_Opacity;
}
