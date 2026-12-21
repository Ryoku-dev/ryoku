// ryoku/hub/quickshell/shaders/scene-depth.frag (sha256 6a228d3bcea3) at desktop 1f47947a0,
// SceneOverlay's parallax, in GLSL ES 3.00: its uniform block as plain uniforms of the same names
// (src/render/fx/pass.ts sets them). tex() reads a texture from its top left, as the scene
// graph's start there.
precision highp float;
in vec2 qt_TexCoord0;
out vec4 fragColor;
uniform float qt_Opacity;
uniform vec4 camera;
uniform vec4 plate;
uniform vec2 options;
uniform sampler2D source;
vec4 tex(sampler2D s, vec2 c) { return texture(s, vec2(c.x, 1.0 - c.y)); }

// Same overscan and pan as design-art.frag, on the cropped part of each
// plane. Constrain bilinear sampling to the tile even at full tilt.
vec4 samplePlane(float side, float depth) {
    const float aspect = (630.0 / 880.0) / (560.0 / 390.0);
    vec2 travel = (0.035 * depth * (1.025 + 0.12 * depth)) / vec2(aspect, 1.0);
    vec2 uv = (qt_TexCoord0 + travel * (1.0 + clamp(camera.xy, -1.0, 1.0))) / (1.0 + 2.0 * travel);
    uv.x = side + clamp(uv.x * 0.5, options.y, 0.5 - options.y);
    return tex(source, uv);
}

void main() {
    vec4 back = samplePlane(0.0, camera.z);
    vec4 front = samplePlane(0.5, camera.w);
    vec3 b = back.a > 0.001 ? back.rgb / back.a : vec3(0.0);
    vec3 f = front.a > 0.001 ? front.rgb / front.a : vec3(0.0);
    vec3 mixed = options.x < 0.5 ? f : options.x < 1.5 ? 1.0 - (1.0 - b) * (1.0 - f) : min(b + f, vec3(1.0));
    vec4 art = vec4(mix(f, mixed, back.a) * front.a, front.a) + back * (1.0 - front.a);
    fragColor = (art + plate * (1.0 - art.a)) * qt_Opacity;
}
