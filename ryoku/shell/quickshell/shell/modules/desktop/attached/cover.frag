#version 440

// `source` is the look, `over` what the desktop paints on top of it. The desktop
// under this window already carries `over`, so it is laid only where the look
// is: the blend then equals painting look and cover on one surface.

layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;

layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
};

layout(binding = 1) uniform sampler2D source;
layout(binding = 2) uniform sampler2D over;

void main() {
    vec4 look = texture(source, qt_TexCoord0);
    vec4 top = texture(over, qt_TexCoord0);
    fragColor = vec4(top.rgb * look.a + look.rgb * (1.0 - top.a), look.a) * qt_Opacity;
}
