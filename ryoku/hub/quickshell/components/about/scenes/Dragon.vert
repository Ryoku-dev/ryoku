VARYING vec3 pigment;
VARYING vec3 norm;
VARYING vec3 eye;
VARYING vec3 bone;
void MAIN() {
    vec4 p = rigMatrix * vec4(VERTEX, 1.);
    pigment = COLOR.rgb;
    bone = VERTEX;
    norm = (rigMatrix * vec4(NORMAL, 0.)).xyz;
    eye = CAMERA_POSITION - p.xyz;
    POSITION = MODELVIEWPROJECTION_MATRIX * p;
}
