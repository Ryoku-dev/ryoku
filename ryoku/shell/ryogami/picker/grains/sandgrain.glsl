layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    float u_progress;
    vec2 u_res;
    vec2 grid;
    int u_style;
    int incoming;
    int sharpen;
};
