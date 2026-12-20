VARYING vec2 kernel;
VARYING vec3 radiance;

// Differential of the perspective divide at the center of a 3D Gaussian.
vec2 projectAxis(vec4 center, vec4 axis) {
    return (axis.xy - center.xy * (axis.w/center.w)) / center.w;
}
void MAIN() {
    mat4 m = INSTANCE_MODELVIEWPROJECTION_MATRIX;
    vec4 center = m[3];
    vec2 x = projectAxis(center, m[0]*100.);
    vec2 y = projectAxis(center, m[1]*100.);
    vec2 z = projectAxis(center, m[2]*100.);
    // J * covariance * transpose(J), factored into a screen-space ellipse.
    mat2 cov = outerProduct(x,x) + outerProduct(y,y) + outerProduct(z,z);
    float a = sqrt(max(cov[0][0],.000001));
    float b = cov[0][1]/a;
    float c = sqrt(max(cov[1][1]-b*b,.000001));
    kernel = VERTEX.xy * .06;
    vec2 offset = mat2(a,b,0.,c)*kernel;
    vec2 d = center.xy / center.w - target;
    float shock = impact * exp(-16.*abs(length(d) - (1.-impact)*1.8));
    POSITION = center + vec4(center.w*(offset+d*shock*.38),0.,0.);
    float pulse = sin(phase*2. + float(INSTANCE_INDEX)*18.);
    float density = imported ? .87 : (INSTANCE_INDEX%3==0) ? .072 : .74;
    vec3 color = imported ? pow(INSTANCE_COLOR.rgb, vec3(.75)) : INSTANCE_COLOR.rgb;
    radiance = color * density * (1.+pulse*.23*amount+shock*3.);
}
