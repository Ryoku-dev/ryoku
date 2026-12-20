VARYING vec2 coords;
void MAIN() {
    coords = vec2(UV0.x, 1.0 - UV0.y);
    POSITION = MODELVIEWPROJECTION_MATRIX * vec4(VERTEX, 1.0);
}
