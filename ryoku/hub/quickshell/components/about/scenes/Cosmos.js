// An inclined two-arm galaxy. The three radii of each splat are standard
// deviations, measured in the same world coordinates as the camera.
function build({ light, random, night }) {
    const gas = night ? ["#543ac0","#2359cb","#34d5aa"] : ["#992b69","#d54535","#fb834e"];
    const ice = night ? ["#4c30cc","#13a7a6","#684dbf"] : ["#4931d0","#3569e7","#209dcf"];
    for (let i=0; i<2180; ++i) {
        const radius = 24 + random()*272;
        const cloud = i % 3 === 0;
        const scatter = (random()+random()+random()-1.5);
        const angle = radius * .016 + (i%2)*Math.PI + scatter*(.17+20/radius);
        const x = radius * Math.sin(angle);
        const z = radius * Math.cos(angle);
        const y = (random()+random()-1) * (10+radius*.13) + 12*Math.sin(2*angle);
        const palette = i%2 ? gas : ice;
        const tint = random() < .12 && !cloud ? "#fff0c9" : palette[i%5%3];
        const size = cloud ? 3 + random()*9 : .44 + random() * 1.45;
        light(x,y,z,cloud ? size*3 : size, size*.82,size,tint,0,angle*180/Math.PI - 14,0);
    }
    for (let j=0; j<160; ++j) {
        const t = random() * 2 * Math.PI;
        const r = random()*51;
        const size = 1 + random()*4;
        light(r*Math.cos(t),(random()-.5)*r,r*Math.sin(t),size*2,size,size,night?"#74d2ff":"#ffb478");
    }
}

// The CLI strips headers and quantizes coordinates. Decode each eight ASCII
// characters directly to six bytes, without a Unicode or filesystem round trip.
function cloud({light}, data) {
    if (typeof data !== "string" || data.length < 8 || data.length > 4096*8
            || data.length%8 || /[^A-Za-z0-9+/]/.test(data))
        return;
    const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
    function read(i) {
        return (alphabet.indexOf(data[i])<<18) | (alphabet.indexOf(data[i+1])<<12)
            | (alphabet.indexOf(data[i+2])<<6) | alphabet.indexOf(data[i+3]);
    }
    const size = Math.min(12, 2.1*Math.sqrt(4096*8/data.length));
    for (let i=0; i<data.length; i+=8) {
        const xyz=read(i), tint="#"+read(i+4).toString(16).padStart(6,"0");
        const x=(xyz>>16)-127.5, y=((xyz>>8)&255)-127.5, z=(xyz&255)-127.5;
        light(x*1.76,y*1.76,z*1.76,size,size,size,tint);
    }
}
