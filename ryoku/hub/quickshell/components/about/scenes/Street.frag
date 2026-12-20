VARYING vec2 coords;
void MAIN() {
    vec2 p=coords*2.-1.;
    float t=phase;
    float impactRadius=length((p-target)*vec2(1.,6.));
    float splash=sin(impactRadius*70.)*exp(-148.*pow(abs(impactRadius-(1.-impact)*1.7),2.))*impact;
    float w=.037*sin(p.y*880.+cos(p.x*17.+t)+t)+.018*sin(p.y*1700.-t*2.+sin(p.x*41.))+.06*splash;
    float x=p.x+w*(1.+sin(p.y*343.+t));
    vec3 water=vec3(.036,.024,.12);
    vec3 l=night?vec3(.77,.18,.76):vec3(.96,.23,.21);
    vec3 r=night?vec3(.13,.77,.93):vec3(.19,.89,.76);
    water+=mix(l,r,smoothstep(-.3,.4,x)) * pow(max(sin(x*7.5+p.y*2.),0.),2.)*(.54+w*6.);
    water+=mix(r,l,step(0.,x))*exp(-abs(abs(x)-.6)*9.)*(1.1+w*9.);
    water+=vec3(.91,.59,.36)*exp(-abs(abs(x)-.135)*16.)*(.29+4.*w);
    water+=vec3(.36,.54,.82)*max(0.,splash);
    FRAGCOLOR=vec4(water,1.);
}
