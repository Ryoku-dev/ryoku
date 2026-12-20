VARYING vec2 coords;

// Flow through the four keyframed pigments. Distances use card-space units
// so a ring spreads at the same speed horizontally and vertically.
const vec2 ratio = vec2(.716,1.);
float weight(vec2 p,vec2 key) {
    vec2 delta = (p-key)*ratio;
    float falloff = .033 + dot(delta,delta);
    return 1./(falloff*falloff);
}
void MAIN() {
    vec2 uv = coords;
    vec2 d = (uv-target)*ratio;
    float wave = impact * exp(-14.*abs(length(d)-(1.-impact)*.78));
    float angle = phase * (wind < 0. ? -1. : 1.);
    float flow = .057 + .139*amplitude;
    vec2 p = (uv - .5)*ratio;
    float ribbon = p.y + p.x*.71 + .17*sin(p.x*6.+angle) - .085*cos(p.y*6.-angle+wind);
    float bend = sin(7.*ribbon + angle + .7*sin(15.*ribbon-angle));
    vec2 warp = vec2(bend,cos(ribbon*7.-angle)) * flow;
    uv += warp + d*wave*.62;
    vec4 w = vec4(weight(uv,p0),weight(uv,p1),weight(uv,p2),weight(uv,p3));
    w /= dot(w,vec4(1.));
    vec3 ink = w.x*c0.rgb + w.y*c1.rgb + w.z*c2.rgb + w.w*c3.rgb;
    vec3 pigment = pow(ink,vec3(.59));
    float ridge = .12*sin(phase*2.+p.x*6.) - .055*cos(p.y*8.+angle);
    float band = ribbon + ridge;
    float sheen = exp(-abs(band)*30.) + .44*exp(-abs(band+.26)*19.);
    float velvet = .76+.25*cos(band*19.-.8);
    vec3 color = pigment * (night ? velvet*velvet : .38+.64*velvet);
    color += (.4*sheen+wave*.54)*mix(pigment,vec3(1.),.52);
    color += .085*exp(-abs(band-.009)*220.);
    color *= 1.08-.34*dot(p,p);
    FRAGCOLOR = vec4(color,1.);
}
