VARYING vec3 terrain;
void MAIN() {
    vec3 normal=normalize(cross(dFdx(terrain),dFdy(terrain)));
    float depth = smoothstep(-570.,-134.,terrain.z);
    float tint=.5+.5*cos(phase+terrain.x*.014+terrain.z*.011);
    float tone=clamp((terrain.y+69.)/131.,0.,1.);
    vec3 low=night?vec3(.045,.029,.137):vec3(.018,.063,.215);
    vec3 high=night?vec3(1.,.204,.68):vec3(.12,.89,.82);
    vec3 mid=mix(vec3(.13,.21,.68),vec3(.87,.28,.92),tint);
    vec3 color=mix(low,mid,tone);
    color=mix(color,high,tone*tone)*(.44+.6*abs(normal.y));
    vec2 cells=terrain.xz/16.;
    vec2 gap=abs(fract(cells+.5)-.5)/max(fwidth(cells),vec2(.001));
    vec2 lines=1.-smoothstep(vec2(.12),vec2(.83),gap);
    color+=max(lines.x,lines.y)*mix(high,vec3(1.),.27)*(.34+.26*tone);
    color+=high*exp(-abs(terrain.y+12.*sin(phase))*.58);
    FRAGCOLOR=vec4(mix(low,color,depth*.93+.07),1.);
}
