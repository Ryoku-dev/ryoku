#version 440
layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;
layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    vec4 camera;
    vec4 plate;
    vec2 options;
};
layout(binding = 1) uniform sampler2D source;

// Same overscan and pan as design-art.frag, on the cropped part of each
// plane. Constrain bilinear sampling to the tile even at full tilt.
vec4 samplePlane(float side, float depth) {
    const float aspect = (630.0 / 880.0) / (560.0 / 390.0);
    vec2 travel = (0.035 * depth * (1.025 + 0.12 * depth)) / vec2(aspect, 1.0);
    vec2 uv = (qt_TexCoord0 + travel * (1.0 + clamp(camera.xy, -1.0, 1.0))) / (1.0 + 2.0 * travel);
    uv.x = side + clamp(uv.x * 0.5, options.y, 0.5 - options.y);
    return texture(source, uv);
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
