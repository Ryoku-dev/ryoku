// The base and the mesh must agree on each grain's departure and arrival.
// Split the index so the hash also works on GLES without bit operations.
float hp(float id, float salt) {
    vec2 cell = vec2(mod(id, 251.0), floor(id / 251.0));
    vec2 p = fract(cell * vec2(0.1031, 0.11369) + salt * vec2(0.13787, 0.1973));
    p += dot(p, p.yx + 19.19);
    return fract(p.x * p.y);
}
