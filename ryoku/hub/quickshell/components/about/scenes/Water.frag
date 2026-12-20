VARYING vec2 coords;
void MAIN() {
    vec2 p=coords*2.-1.;
    if(length(p)>.997) discard;
    float t=phase;
    float tap=length((p-target)*vec2(1.,.87));
    float ripple=sin(79.*tap-4.*t)*exp(-85.*pow(abs(tap-(1.-impact)*1.5),2.))*impact;
    float w=.09*sin(p.y*53.+2.*t+cos(p.x*16.+t))+.045*sin(p.y*146.-3.*t+sin(p.x*18.+t))+.06*ripple;
    vec3 sky=night?vec3(.21,.88,1.):vec3(1.,.61,.26);
    float spec=exp(-abs(p.x+w*2.8)*4.4);
    float m=smoothstep(.065,.126,w+.02*sin(28.*p.x+6.*p.y));
    vec3 water=mix(vec3(.034,.1,.18),vec3(.033,.33,.37),.5+w*3.);
    water+=sky*spec*(.35+1.5*m)+m*vec3(.19,.69,.71);
    water+=sky*max(0.,ripple);
    water*=1.-.37*length(p);
    FRAGCOLOR=vec4(water,1.);
}
