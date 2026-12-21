# Aurora, pond and city

`pond/`, `city/` and `aurora/` are World presets (`../_world/README.md`). City needs no part, pond adds
Koi.qml's five fish, aurora adds Aurora.qml. Ported at `1f47947a0`.

What the aurora part measured against Qt 6.12.1 (the questions `_world/README.md` left open):

- `PlaneGeometry.meshResolution` 176 x 176 counts quads: `new PlaneGeometry(1500, 1500, 176, 176)` built in
  the XZ plane (Field.vert reads `VERTEX.xz`).
- Qt cuts each quad along the other diagonal than three.js. With the same triangles the grid lines agree
  (mean error 0.27); with three's diagonal the lines drift (1.25).
- `TorusGeometry` lies flat in XZ, three's in XY: the halos take `rotateX(PI / 2)`.
