// ryoku/hub/quickshell/shaders/sticker.frag (sha256 bbfbb4fdaf11) at desktop 1f47947a0, in GLSL ES
// 3.00: its uniform block as plain uniforms of the same names (src/render/fx/pass.ts sets them).
// tex() reads a texture from its top left, as the scene graph's start there.
precision highp float;

// The same ink map drives both finishes. Sample at cell centres so the
// decorative edges never decide a bit, even on fractional scale displays.
in vec2 qt_TexCoord0;
out vec4 fragColor;
uniform float qt_Opacity;
uniform vec4 tint;
uniform float prism;
uniform float sweep;
uniform float orbit;
uniform sampler2D source;
vec4 tex(sampler2D s, vec2 c) { return texture(s, vec2(c.x, 1.0 - c.y)); }

float bright(vec2 cell) {
    return step(0.5, tex(source, (cell + 0.5) / 37.0).r);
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
    if (orbit > 0.5) {
        // Keep the original 33-cell locator and every payload centre in
        // place. Extend the stippling outside it to form a circular seal.
        vec2 point = (uv - 0.5) * 49.0;
        float r = length(point);
        vec2 grid = point + 18.5;
        vec2 at = floor(grid);
        float dotMask = 1.0 - smoothstep(0.425, 0.555, length(fract(grid) - 0.5));
        float grain = fract(dot(at, vec2(0.379, 0.613)) + at.x * at.y * 0.073);
        float pattern = step(0.48, grain) * dotMask;
        if (all(greaterThanEqual(at, vec2(4.0))) && all(lessThan(at, vec2(33.0))))
            pattern = bright(at) * dotMask;

        // Only the upper edge is continuous. The other three need
        // dark centres, so leave enamel between the rows of studs.
        if (at.y == 1.0 && abs(point.x) < 1.5)
            pattern = 1.0;
        if (at.y == 2.0 && at.x >= 1.0 && at.x <= 35.0)
            pattern = at.x == 1.0 || at.x == 35.0 ? 1.0 : 0.0;
        if (at.y == 3.0 && at.x >= 3.0 && at.x <= 33.0)
            pattern = max(dotMask, 1.0 - smoothstep(0.30, 0.48, abs(fract(grid.y) - 0.5)));
        bool side = (at.x == 2.0 || at.x == 34.0) && at.y >= 3.0 && at.y <= 34.0;
        bool bottom = at.y == 34.0 && at.x >= 2.0 && at.x <= 34.0;
        if (side || bottom)
            pattern = 0.0;

        float a = atan(point.y, point.x + 0.0001);
        float ray = 0.5 + 0.5 * cos(4.0 * a - sweep * 3.0);
        float facet = pow(ray, 6.0);
        vec3 gold = mix(hue * (0.58 + 0.42 * ray), metal, facet);
        vec3 ink = mix(enamel, metal, pattern);
        // Even the corners of the locator must stay below the reader's
        // threshold when the rim catches a highlight.
        bool locator = all(greaterThanEqual(at, vec2(2.0))) && all(lessThanEqual(at, vec2(34.0)));
        if (r > 22.55 && !locator && !(at.y == 2.0 && abs(point.x) < 17.5)) {
            float ticks = smoothstep(0.40, 0.85, cos(96.0 * a));
            float rim = 1.0 - smoothstep(0.10, 0.28, abs(r - 22.8));
            rim += ticks * smoothstep(23.0, 23.1, r) * (1.0 - smoothstep(23.4, 23.5, r));
            rim += smoothstep(23.55, 23.7, r) * (1.0 - smoothstep(23.95, 24.14, r));
            ink = mix(enamel, gold, rim);
        }
        fragColor = vec4(ink, 1.0) * (1.0 - smoothstep(24.15, 24.45, r)) * qt_Opacity;
        return;
    }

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
