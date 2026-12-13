#version 440
layout(location=0) in vec2 qt_TexCoord0;
layout(location=0) out vec4 fragColor;
layout(std140,binding=0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    vec4 primary;
    vec4 secondary;
    float edgeWidth;
    float glow;
    float energy;
    vec4 bands;
    vec2 dimensions;
} u;
void main(){
    vec2 size=max(u.dimensions,vec2(1.0));
    vec2 p=qt_TexCoord0*size;
    vec4 d=vec4(p.x,p.y,size.x-p.x,size.y-p.y);
    vec4 weights=exp(-d/max(12.,u.edgeWidth*2.5));
    float b=dot(weights,u.bands)/max(.0001,dot(weights,vec4(1.)));
    float level=clamp(.55*sqrt(max(0.,u.energy))+.45*sqrt(max(0.,b)),0.,1.);
    float edge=u.edgeWidth*(.35+level*1.8);
    float distance=min(min(d.x,d.y),min(d.z,d.w));
    float rim=exp(-distance/max(1.,edge*.24));
    float soft=exp(-distance/max(2.,edge*1.6));
    vec3 rgb=mix(u.primary.rgb,u.secondary.rgb,smoothstep(0.,1.,qt_TexCoord0.y*.72+qt_TexCoord0.x*.28));
    float a=clamp((rim*.85+soft*.44)*u.glow*(.13+.87*level),0.,1.)*u.qt_Opacity;
    fragColor=vec4(rgb*a,a);
}
