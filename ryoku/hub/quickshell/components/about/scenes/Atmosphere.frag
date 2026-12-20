VARYING vec2 coords;
float seed(vec2 p) {
    vec3 n = fract(p.xyx * vec3(.1031,.1030,.0973));
    n += dot(n,n.yzx+33.33);
    return fract((n.x+n.y)*n.z);
}
void MAIN() {
    vec3 light=vec3(0.);
    for (int i=0;i<3;i++) {
        float layer=float(i);
        float size=1.-layer*.23;
        if (rain) {
            vec2 p=vec2(91.*size,7.*size)*vec2(coords.x+coords.y*(.19-.37*wind),coords.y);
            p.y-=clock*(2.+layer);
            float identity=seed(mod(floor(p),vec2(128.,6.*(2.+layer))));
            vec2 d=fract(p)-.5;
            d.x-=identity*.6-.3;
            float mask=(1.-smoothstep(.01,.076,abs(d.x)))*(1.-smoothstep(.025,.38,abs(d.y)));
            light+=mask*step(.64,identity)*vec3(.38,.69,.94)*.55;
        } else {
            vec2 p=vec2(8.,11.)*size*coords;
            p.x-=wind*coords.y*4.;
            p.x+=.33*sin(phase+3.*coords.y)+clock;
            p.y-=clock;
            float identity=seed(mod(floor(vec2(p.x+p.y,p.y)),vec2(128.,6.)));
            vec2 d=fract(p)-.5;
            d.y+=.24*sin(phase*2.+identity*20.);
            d.x+=.23*cos(phase+identity*15.);
            if (identity>.57) {
                float a=phase*2.+identity*52.;
                vec2 q=mat2(cos(a),sin(a),-sin(a),cos(a))*d;
                float petal=length(q*vec2(1.,1.2+2.2*abs(sin(a))));
                light+=(1.-smoothstep(.033,.054,petal))*vec3(1.,.5,.46);
            } else {
                light+=exp(-23.*length(d))*vec3(1.,.7,.29)*(.5+.5*cos(phase+identity*102.));
            }
        }
    }
    vec2 d=coords-vec2(.5,.67);
    if (rain) {
        light+=vec3(.22,.37,.78)*impact*exp(-8.*length(d));
        float halo=exp(-26.*abs(d.y+.17));
        light+=vec3(.39,.23,.65)*halo*.38;
    }
    FRAGCOLOR=vec4(light*amount,0.);
}
