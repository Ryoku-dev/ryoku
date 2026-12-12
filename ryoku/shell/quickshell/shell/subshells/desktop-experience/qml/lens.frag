#version 440
layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;
layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    vec2 offsetUV;
    vec2 scaleUV;
    vec2 dimensions;
    float curvature;
    float strength;
} ub;
layout(binding = 1) uniform sampler2D backdrop;

void main() {
    vec2 halfSize = ub.dimensions * .5;
    vec2 pos = (qt_TexCoord0 - .5) * ub.dimensions;
    float r = min(ub.curvature, min(halfSize.x, halfSize.y));
    vec2 q = abs(pos) - halfSize + r;
    vec2 corner = max(q, vec2(0.));
    float d = length(corner) + min(max(q.x, q.y), 0.) - r;
    float coverage = 1. - smoothstep(-1.2, 0., d);
    vec2 axis = q.x > q.y ? vec2(1.,0.) : vec2(0.,1.);
    vec2 normal = sign(pos) * (length(corner) > .001 ? normalize(corner) : axis);
    float rim = exp(min(0.,d) * .11);
    vec2 offset = normal * rim * (10. + 7. * ub.strength);
    vec2 uv = ub.offsetUV + (qt_TexCoord0 - offset / ub.dimensions) * ub.scaleUV;
    vec2 stepUv = ub.scaleUV * vec2(1. + ub.strength * 14.) / ub.dimensions;
    vec3 c = texture(backdrop, uv).rgb * .20;
    c += (texture(backdrop,uv+vec2(stepUv.x,0.)).rgb + texture(backdrop,uv-vec2(stepUv.x,0.)).rgb
        + texture(backdrop,uv+vec2(0.,stepUv.y)).rgb + texture(backdrop,uv-vec2(0.,stepUv.y)).rgb) * .10;
    c += (texture(backdrop,uv+stepUv).rgb + texture(backdrop,uv-stepUv).rgb
        + texture(backdrop,uv+vec2(stepUv.x,-stepUv.y)).rgb
        + texture(backdrop,uv+vec2(-stepUv.x,stepUv.y)).rgb) * .065;
    c += (texture(backdrop,uv+vec2(stepUv.x*1.8,0.)).rgb + texture(backdrop,uv-vec2(stepUv.x*1.8,0.)).rgb
        + texture(backdrop,uv+vec2(0.,stepUv.y*1.8)).rgb + texture(backdrop,uv-vec2(0.,stepUv.y*1.8)).rgb) * .035;
    float key = dot(normal, normalize(vec2(-.42,-.91)));
    float spec = pow(abs(key), 6.) * (.42 + .22 * key);
    float grain = fract(sin(dot(floor(pos),vec2(41.3,23.1)))*43758.54);
    c += spec * (rim*.16 + pow(rim,10.)*.76) + (grain-.5)*.018;
    fragColor = vec4(c,1.) * (coverage * ub.qt_Opacity);
}
