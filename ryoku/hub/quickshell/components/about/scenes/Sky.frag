VARYING vec2 coords;
float hash(vec2 p) {
    vec3 v = fract(p.xyx * vec3(.1031, .1030, .0973));
    v += dot(v, v.yzx + 33.33);
    return fract((v.x + v.y) * v.z);
}
float ridge(float x) {
    float f = fract(x);
    return mix(hash(vec2(floor(x),0)), hash(vec2(floor(x)+1.,0)), f*f*(3.-2.*f));
}
void MAIN() {
    bool city = scene == 1;
    bool pixel = scene == 2;
    bool polar = scene == 3;
    vec2 p = pixel ? floor(coords * vec2(168.,235.)) / vec2(168.,235.) : coords;
    float horizon = .54 - pitch * .003;
    vec2 uv = p + vec2(yaw * .0016, pitch * .003);
    if (scene == 4 || scene == 6) {
        vec2 pos = (uv-.5)*vec2(.716,1.);
        vec3 deep = vec3(.012,.012,.066);
        vec3 cloud = night ? vec3(.02,.097,.36) : vec3(.24,.035,.22);
        vec3 sky = deep + cloud * (scene==6 ? .42 : 1.) * exp(-9.*abs(pos.x+pos.y+.13*ridge(uv.y*11.)));
        sky += vec3(.32,.08,.24)*exp(-7.*length(pos));
        for (int i=0; i<3; i++) {
            vec2 stars = uv * vec2(63.,88.) / (1.+float(i));
            float id = hash(floor(stars));
            vec2 q = fract(stars) - .2 - .6 * vec2(fract(id*9.),fract(id*56.));
            sky += (scene==6 ? .25 : 1.)*(.71+.29*sin(phase*3.+id*419.))*step(.73,id)*exp(-length(q)*17.);
        }
        FRAGCOLOR = vec4(sky,1.);
        return;
    }
    vec2 center = city ? vec2(.64,.164) : pixel ? vec2(.27,.22) : vec2(.5,.253);
    float dist = length((uv-center) * vec2(.716,1.));
    vec3 top = city ? vec3(.03,.02,.145) : pixel ? vec3(.112,.12,.42) : vec3(.16,.046,.21);
    vec3 gold = city ? vec3(.91,.196,.378) : pixel ? vec3(1.,.676,.389) : vec3(1.,.36,.13);
    vec3 edge = night ? vec3(.086,.4,.58) : gold;
    if (night || polar)
        top = vec3(.008,.025,.12);
    if (polar)
        edge = night ? vec3(.52,.18,.81) : vec3(.18,.74,.8);
    float focus = 1. - min(1., abs(horizon - .19 - p.y) * 2.65);
    vec3 sky = mix(top, edge, pow(focus,.86));
    vec3 sun = night ? vec3(.74,.98,1.) : vec3(1.,.88,.5);
    if (city && !night)
        sun = vec3(1.,.36,.52);
    float radius = polar ? -.42 : night ? .086 : city ? .098 : .132;
    sky += (polar ? .03 : .65) * sun * exp(-11.*dist);
    float rim = 1. - smoothstep(.0002,.0014,abs(dist-radius-.012));
    sky += rim * sun * .45;
    sky = mix(sky, sun*(.96+.04*cos(p.y*43.)), 1. - smoothstep(radius-.001,radius,dist));
    // Small constellations flicker on a loop without a texture dependency.
    vec2 stars = uv * vec2(43.,60.);
    float id = hash(floor(stars));
    vec2 pos = fract(stars) - vec2(fract(id*9.),fract(id*56.));
    sky += (.75+.25*sin(phase*3.+id*419.))*step(.91,id)*exp(-length(pos)*14.)*smoothstep(.01,.035,dist-radius);
    if (polar) {
        uv.x -= wind * .14 * sin(phase);
        for (int i=0;i<3;i++) {
            float n=float(i);
            float t = n + uv.x*4.2 + phase;
            float band = .067 + n*.092 + .062*sin(t) + .045*cos(uv.x*11.+n-.5*sin(phase));
            float dye = exp(-19.*abs(uv.y-band)) * (.49+.51*ridge(uv.x*113.+3.*cos(phase)));
            sky += .82 * dye * mix(vec3(.32,1.,.79),vec3(.92,.27,.97),.5+.5*sin(t*2.));
        }
    } else {
        vec2 cloud = vec2(uv.x*4.6, uv.y*66.);
        cloud.x += .26*sin(phase+floor(cloud.y));
        float haze = smoothstep(.72,.86,ridge(cloud.x+floor(cloud.y)*27.));
        sky = mix(sky, edge, (.2+.45*hash(vec2(0,floor(cloud.y))))*haze*step(.27,fract(cloud.y)));
    }
    for(int i=0;i<4;i++){
        float n=float(i);
        float x = p.x + yaw * (.002+.0005*n);
        float land = horizon-.1+n*.064-.107*ridge(6.*x+n*29.)-.034*ridge(26.*x)-.007*ridge(180.*x);
        vec3 tint=mix(top,edge,.62-.148*n);
        sky=mix(sky,tint,smoothstep(land,land+.0015,p.y));
    }
    float edgeShade = min(1.,pow(length((p-.5)*vec2(.87,1.)),2.) * 1.4);
    sky = mix(sky,top*.35,smoothstep(.6,1.,p.y));
    FRAGCOLOR=vec4(sky*(1.-.64*edgeShade),1.);
}
