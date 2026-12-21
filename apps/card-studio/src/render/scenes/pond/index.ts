// The pond preset: the rig draws the water, the island, the lanterns and the petals or fireflies
// (Pond.js through Diorama); this part adds the five koi of Koi.qml (1f47947a0).
import * as THREE from "three";
import { qtDefault, qtEuler, qtMesh } from "../_world/qt.ts";
import { worldScene } from "../_world/world.ts";

export default worldScene("pond", world => {
  const fish = Array.from({ length: 5 }, (_, index) => {
    const node = new THREE.Group();
    node.position.y = 2.9;
    const part = (mesh: THREE.BufferGeometry, color: string, scale: [number, number, number], x = 0, y = 0) => {
      const model = new THREE.Mesh(mesh, qtDefault(color, false));
      model.position.set(x, y, 0);
      model.scale.set(...scale);
      node.add(model);
      return model;
    };
    part(qtMesh.sphere, index % 2 ? "#ffbf4f" : "#ffe5ac", [0.24, 0.027, 0.078]);
    part(qtMesh.sphere, "#f14327", [0.083, 0.018, 0.073], 3, 1);
    const tail = part(qtMesh.cube, "#ff865a", [0.071, 0.012, 0.071], -12);
    world.scene.add(node);
    return { node, tail, index };
  });
  return {
    frame(state) {
      for (const { node, tail, index } of fish) {
        const angle = state.phase + index * 1.259;
        const speed = index % 2 ? 1 : -1;
        const radius = 117 + 16 * index + state.ripple * 18;
        node.position.x = speed * radius * Math.sin(angle);
        node.position.z = radius * Math.cos(angle);
        node.rotation.copy(qtEuler(0, (speed > 0 ? angle : Math.PI - angle) * 57.29578, 0));
        tail.rotation.copy(qtEuler(0, 45 + 31 * Math.sin(angle * 13), 0));
      }
    },
  };
});
