.import "Pond.js" as Pond
.import "City.js" as City
.import "Garden.js" as Garden
.import "Cosmos.js" as Cosmos

// One deterministic build per preset. Each batch shares a mesh and material.
// Units are world-space centimetres and rotations are degrees.
function draw(preset, night, cloud) {
    let seed = 50371;
    const parts = { blocks: [], lights: [], drums: [] };
    function random() {
        seed = seed * 16807 % 2147483647;
        return seed / 2147483647;
    }
    function add(list) {
        return (x, y, z, w, h, d, tint, rx, ry, rz) =>
            list.push([x, y, z, w, h, d, tint, rx || 0, ry || 0, rz || 0]);
    }
    const box = add(parts.blocks);
    const light = add(parts.lights);
    const drum = add(parts.drums);
    function island(width) {
        drum(0,-38,0,width * .92,17,width * .92,"#2e2234");
        drum(0,-24,0,width,20,width,"#352036");
        drum(0,-9,0,width,10,width,"#b56735");
        drum(0,-3,0,width,6,width,"#171326");
        for (let i=0; i<96; ++i) {
            const angle = i * Math.PI / 48;
            const size = i%4 ? 2.4 : 6;
            light(Math.sin(angle)*width*.5,-24,Math.cos(angle)*width*.5,size,size,2,
                i%4 ? "#b06c39" : "#ffda80",0,i*3.75,45);
        }
    }
    function lantern(x, y, z, h) {
        box(x,y+h/2,z,5,h,5,"#562333");
        box(x,y+5,z,13,10,13,"#37324b");
        box(x,y+h,z,20,3,20,"#330c28");
        light(x,y+h+10,z,13,18,13,night ? "#ffbf72" : "#ffef94");
        for (const side of [-1,1]) {
            box(x+side*7,y+h+10,z+7,1.2,19,1.2,"#7c3434");
            box(x+side*7,y+h+10,z-7,1.2,19,1.2,"#7c3434");
        }
        box(x,y+h+20,z,22,4,22,"#261428");
        box(x,y+h+24,z,13,5,13,"#383048");
        light(x,y+h+29,z,3,5,3,"#ffc466");
    }
    const kit = { box, light, drum, random, island, lantern, night };
    if (preset === "pond")
        Pond.build(kit);
    else if (preset === "city")
        City.build(kit);
    else if (preset === "garden")
        Garden.build(kit);
    else if (preset === "cosmos")
        Cosmos.build(kit);
    else if (preset === "cloud")
        Cosmos.cloud(kit, cloud);
    return parts;
}
