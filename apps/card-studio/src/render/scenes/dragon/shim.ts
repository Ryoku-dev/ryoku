// The Qt Quick 3D names Dragon.vert and Dragon.frag use, from three's vertex
// and camera inputs, and DragonWorld.qml's material properties. rig.test.ts
// fails when the Hub's shaders use a built-in that has no line here.
export const vertexNames = `
#define VARYING varying
#define MAIN main
#define VERTEX position
#define POSITION gl_Position
#define NORMAL normal
#define COLOR color
#define CAMERA_POSITION cameraPosition
#define MODELVIEWPROJECTION_MATRIX (projectionMatrix * viewMatrix)
#define rigMatrix modelMatrix
`;

export const fragmentNames = `
#define VARYING varying
#define MAIN main
#define FRAGCOLOR gl_FragColor
uniform bool bank;
uniform bool luminous;
uniform float tide;
`;
