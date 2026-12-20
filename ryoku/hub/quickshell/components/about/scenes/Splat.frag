VARYING vec2 kernel;
VARYING vec3 radiance;
void MAIN() {
    FRAGCOLOR = vec4(radiance * exp(-.5*dot(kernel,kernel)),0.);
}
