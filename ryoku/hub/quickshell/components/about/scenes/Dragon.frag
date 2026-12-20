VARYING vec3 pigment;
VARYING vec3 norm;
VARYING vec3 eye;
VARYING vec3 bone;

// Seven inks, with tiny flecks fixed to the bone even when it turns.
vec3 ink(float tone) {
    if (tone < .10) return vec3(.008,.027,.055);
    if (tone < .24) return vec3(.045,.107,.191);
    if (tone < .38) return vec3(.099,.216,.326);
    if (tone < .53) return vec3(.208,.395,.510);
    if (tone < .69) return vec3(.372,.610,.704);
    if (tone < .86) return vec3(.628,.827,.851);
    return vec3(.91,.95,.874);
}
float grain(vec3 p) {
    p = fract(floor(p)*.1031);
    p += dot(p,p.yzx+33.33);
    return fract((p.x+p.y)*p.z);
}
void MAIN() {
    if (luminous || pigment.r > pigment.g + .065) {
        FRAGCOLOR = vec4(pigment,1.);
        return;
    }
    vec3 n = normalize(norm), v = normalize(eye);
    if (dot(v,n) < 0.) n = -n;
    float incidence = max(0.,dot(v,n));
    float key = dot(n, normalize(vec3(.23,.85,.75)));
    float fill = max(0.,dot(n,normalize(vec3(-.44,.63,-1.))));
    float tone = pigment.g * (.46 + .46*key + .11*incidence + .36*fill);
    if (pigment.g > .45) tone += .04 * (1.-key);
    float pattern = fract(dot(floor(gl_FragCoord.xy),vec2(.5,.75)));
    float salt = grain(bone * 1.12);
    tone += (pattern-.375)*.083 + (salt-.5)*.068;
    tone -= .19*step(.974,salt) + .095*step(.951,grain(bone*.48));
    if (bank && bone.y >= .99 && bone.y < 1.3 && bone.z > 14.) {
        float wave = cos(length(bone.xz - vec2(0.,53.))*.8 - tide*3.);
        tone += .105 + .085*wave;
    } else {
        tone *= smoothstep(.04,.30,incidence);
    }
    FRAGCOLOR = vec4(ink(tone),1.);
}
