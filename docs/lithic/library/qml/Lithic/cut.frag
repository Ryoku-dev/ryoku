#version 440
// a box with its corners cut at 45 degrees, each turn an arc of 0.65 of the cut (spatial.js restEdge),
// and a line of even width inside it. With a reach in light.z the line shows only around the
// point light.xy and fades out by there. The item is 1 px larger than the box on every side.
//   qsb --glsl "100 es,120,150,300 es" --hlsl 50 --msl 12 -b -o cut.frag.qsb cut.frag
layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;
layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    float line;
    vec2 box;
    vec4 cuts;
    vec4 fill;
    vec4 ink;
    vec4 light;
};

const float DIAGONAL = 0.70710678;

// p in the quarter where both axes are positive, h half the box, c the cut
float distanceTo(vec2 p, vec2 h, float c) {
    // the sharp octagon drawn in by r and grown again by r; less r where an edge has no room for the turns
    float r = min(c * 0.65, max(0.0, min(h.x, h.y) - c) / 0.41421356);
    vec2 i = h - r;
    float k = c - r * 0.58578644;
    float d = max(max(p.x - i.x, p.y - i.y), (p.x + p.y - i.x - i.y + k) * DIAGONAL);
    vec2 a = p - vec2(i.x - k, i.y), b = p - vec2(i.x, i.y - k);
    if (a.x > 0.0 && a.x < a.y)
        d = length(a);
    else if (b.y > 0.0 && b.y < b.x)
        d = length(b);
    return d - r;
}

void main() {
    vec2 p = qt_TexCoord0 * (box + 2.0) - 1.0 - box * 0.5;
    vec2 side = p.x < 0.0 ? cuts.xw : cuts.yz;
    float d = distanceTo(abs(p), box * 0.5, p.y < 0.0 ? side.x : side.y);
    float px = max(length(vec2(dFdx(p.x), dFdy(p.x))), 1e-4);
    float whole = clamp(0.5 - d / px, 0.0, 1.0);
    float inner = line > 0.0 ? clamp(0.5 - (d + line) / px, 0.0, 1.0) : whole;
    vec4 edge = light.z > 0.0 ? ink * clamp(1.0 - distance(p + box * 0.5, light.xy) / light.z, 0.0, 1.0) : ink;
    fragColor = (fill * inner + (edge + fill * (1.0 - edge.a)) * (whole - inner)) * qt_Opacity;
}
