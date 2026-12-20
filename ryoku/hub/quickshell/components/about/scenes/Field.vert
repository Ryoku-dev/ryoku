VARYING vec3 terrain;
void MAIN() {
    vec2 u = VERTEX.xz;
    float t = phase;
    float d = length(u - target);
    float shock = 74. * impact * sin(d*.08 - (1.-impact)*6.28) *
                  exp(-.0002*pow(abs(d-360.*(1.-impact)),2.));
    float crosswind = u.x - 72.*wind*sin(t);
    float swell = 22. * sin(crosswind*.018+t+cos(u.y*.021-t))
                + 19. * cos(u.y*.023+t*2.+sin(crosswind*.012))
                + 6. * sin(u.y*.044 + t*3.);
    float bank = min(1.,abs(u.x)/290.);
    float lift = (swell + bank*73.) * (.47+.64*amplitude);
    terrain = vec3(u.x,lift + shock - 36.,u.y);
    POSITION = MODELVIEWPROJECTION_MATRIX * vec4(terrain, 1.);
}
