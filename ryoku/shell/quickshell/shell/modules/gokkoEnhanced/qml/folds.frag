#version 440
layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;
layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    vec4 base;
    vec4 accent;
    vec4 light;
    float phase;
    float aspect;
} ub;

void main() {
    vec2 uv = qt_TexCoord0;
    vec2 p = (uv - .5) * vec2(ub.aspect,1.);
    float t = ub.phase;
    float x = p.x + .21 * p.y;
    float y = p.y + .18 * sin(2.35*x + t) - .09 * cos(3.7*x - t*.9);
    float v = atan(y+1.12,x-.54) + 2.1;
    float field = y + .32*x + .11*sin(x*4.3+t) + .048*sin(v*3.+t);
    float grain = fract(sin(dot(floor(gl_FragCoord.xy),vec2(19.23,58.71)))*15731.);
    vec3 base = ub.base.rgb;
    vec3 lit = mix(ub.accent.rgb,ub.light.rgb,.34);
    vec3 col = mix(base,lit,.045 + .095*smoothstep(-.36,.48,field));
    for (int i=0;i<5;i++) {
        float f = float(i);
        float d = field + .38 - f*.184 + .077*sin(2.8*x+f*.91-t);
        float line = exp(-abs(d)*135.);
        float sheet = exp(-abs(d)*9.)*smoothstep(-.002,.003,d);
        float sheen = .5+.5*cos(x*4.4+f*1.7+t);
        vec3 dye = mix(ub.accent.rgb,lit,sheen);
        col = mix(col,dye,(sheet*.42+line*.14)*(.24+.76*sheen));
        col = mix(col,base,.42*exp(-abs(d)*12.)*step(d,0.));
    }
    col = mix(col,base,.44*exp(-dot(p,p)*3.1));
    fragColor = vec4(col+(grain-.5)*.022,1.)*ub.qt_Opacity;
}
