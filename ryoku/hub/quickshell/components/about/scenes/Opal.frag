VARYING vec3 eye;
VARYING vec3 dir;
void MAIN() {
    vec3 n=normalize(dir);
    float rim=1.-max(dot(normalize(eye),n),0.);
    vec3 refl=reflect(-normalize(eye),n);
    float bend=phase+refl.x*2.+sin(4.*n.z+phase)+refl.y*3.;
    float ray=.5+.5*cos(4.*bend);
    vec3 color=.5+.5*cos(bend+vec3(2.,3.6,4.8)+(night?1.2:0.));
    color*=.56+.42*ray;
    color+=vec3(.37,.91,1.)*pow(rim,1.87);
    color+=.56*pow(ray,7.);
    color+=pow(max(0.,dot(refl,normalize(vec3(.3,.9,.19)))),71.);
    FRAGCOLOR=vec4(color,1.);
}
