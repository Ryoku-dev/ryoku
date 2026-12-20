// Moonfang. The sky is painted on a fixed pixel grid behind the articulated rig.
const ink = "#050d20", deep = "#0c1d37", slate = "#1c3c5c", denim = "#315d7d";
const blue = "#518ba6", ice = "#8ac2cf", pearl = "#c6eded", ivory = "#fff5d9";
const coral = "#fc9451", fire = "#ffdaa2";

function box(c, color, x, y, w, h) {
    c.fillStyle = color;
    c.fillRect(Math.round(x), Math.round(y), w, h);
}

function sky(c, night) {
    const fade = c.createLinearGradient(0,0,0,352);
    fade.addColorStop(0, night ? "#010507" : "#172f4b");
    fade.addColorStop(.55, night ? "#02070d" : "#285067");
    fade.addColorStop(.78, night ? "#0a1526" : "#192f49");
    fade.addColorStop(1, "#020611");
    box(c,fade,0,0,252,352);
}

// An idle scan has two holds, a brief blink on the return, and a jaw
// hinged to the skull. No camera or pointer input can drive these joints.
function pose(t) {
    const breath = Math.sin(2*t+.82);
    const gaze = Math.tanh(2.2*Math.sin(t-.24));
    const side = Math.tanh(1.38*Math.sin(t-.55));
    const blink = Math.pow((1+Math.cos(t-3.71))*.5,185);
    return {
        gaze, breath, lid:1-.95*blink,
        yaw:19*side + 3*Math.sin(3*t),
        nod:13+6*Math.sin(2*t-.35)-3*Math.cos(t),
        roll:4*Math.sin(t-.7),
        rise:2.4*breath+Math.sin(t),
        gape:5.5+3.2*breath+7*Math.pow((1+Math.cos(t-4.8))*.5,10)
    };
}

// A long single nasal bone widens towards the orbits. Carry smooth normals
// along the bridge and break the light abruptly under the tooth line.
function skull(g) {
    let prev;
    for (const [z,r,y,top,tilt] of [[-21,8,-8,14,-.7],[-14,22,-12,23,-.35],[0,28,-12,28,0],
            [15,25,-12,28,.15],[27,22,-13,24,.27],[37,20,-12,21,.34],[51,16,-11,16,.21],
            [66,14,-12,14,.16],[77,15,-14,11,.37],[85,13,-15,6,.61],[89,9,-14,-1,1.3],[91,4,-13,-7,2.4]]) {
        const ring=[];
        for (let i=0;i<16;++i) {
            const a=i*Math.PI/8, x=Math.sin(a), h=Math.cos(a);
            const v=[x*r, y+(top-y)*(.5+.5*h),z];
            v.normal=[x,h,tilt];
            ring.push(v);
        }
        if (prev)
            for (let i=0;i<ring.length;++i) {
                const n=(i+1)%ring.length;
                g.quad(prev[i],prev[n],ring[n],ring[i],z<0 ? blue : z<27 ? ice : pearl);
            }
        prev=ring;
    }
    g.ell([0,-10,89],[6,4,3],pearl,8,5);
    g.ell([0,2,-12],[19,15,13],denim);
    for(let i=0;i<5;++i)
        g.tube([[0,23,10-i*7,5],[0,31-i,6-i*8,3],[0,36-i,-2-i*9,0]],blue,6);
    for (const s of [-1,1]) {
        const v=(x,y,z)=>[s*x,y,z];
        const ridge=(p,color,count=8)=>g.tube(p.map(a=>[s*a[0],a[1],a[2],a[3]]),color,count);
        // Long swept horns with a darker growth ring and chipped edges.
        ridge([[14,15,4,13],[19,28,-7,12],[23,43,-21,9],[27,54,-30,6.5],
            [30,65,-36,4],[33,71,-39,2],[34,78,-40,0]],ice,12);
        ridge([[18,24,-4,12.6],[19,26,-6,12.4]],blue,12);
        ridge([[21,35,-14,11],[21,36,-15,10.6]],denim,12);
        ridge([[21,18,-6,7],[30,26,-20,5],[36,35,-37,2],[39,44,-48,0]],denim);
        ridge([[20,12,-8,8],[34,13,-30,4],[40,18,-52,0]],blue);
        ridge([[18,5,-8,6],[31,3,-29,3],[35,3,-48,0]],slate);
        // A void between the brow and zygomatic arch holds the ember.
        g.ell(v(23.5,7,25),[7.9,13,15.5],ink,14,8);
        g.ell(v(25,5,5),[5.6,8.5,8.1],slate);
        ridge([[13,10,49,4],[19,12,40,6],[27,13,31,6],[30,19,20,7],[25,20,8,8],[18,19,1,7]],ice,10);
        ridge([[17,9,42,1.2],[27,8,32,2],[31,14,20,2],[28,16,11,.5]],deep);
        ridge([[16,-3,42,5],[23,-6,29,5],[28,-5,16,5.5],[31,-1,6,4],[35,3,-6,0]],ice);
        ridge([[20,0,9,4.5],[26,-6,8,4],[30,-10,2,3],[37,-14,-9,0]],denim);
        ridge([[15,10,44,2.4],[17,7,49,2],[15,3,55,0]],blue);
        // Open nostrils. The shadow just below the bridge separates the
        // upper teeth from the gap between the two mandibular branches.
        ridge([[10,8,68,1],[12.6,6,72,3.1],[14,3,76,3.5],[15,-1,79,1.6],[14,-4,83,0]],ink);
        ridge([[10,10,68,1],[12,9,72,1.7],[14,6,76,.8],[15,2,80,0]],pearl);
        ridge([[5,-11,88,4],[10,-11,80,5],[12,-9,64,5],[14,-8,47,5],[19,-8,33,5],[21,-9,22,3]],pearl);
        for(let i=0;i<10;++i) {
            const z=83-i*6.1, x=9.1+i*1.1, y=i<2?-13:-10;
            const h=[27,17,10,14,12,11,9,12,9,8][i], r=i<2?3.25:2.7;
            ridge([[x,y,z,r],[x+.7,y-h*.5,z+.7,r*.78],[x+.6,y-h*.8,z,r*.44],[x,y-h,z-1.5,0]],ivory,6);
        }
        ridge([[4,-12,87,2.6],[4,-22,88,2],[4,-28,87,0]],pearl);
    }
}

function jaw(g) {
    for (const s of [-1,1]) {
        // Two curved branches, with the open floor of the mouth visible
        // from underneath and a shared join at the tip of the lower jaw.
        g.ell([16*s,-11,5],[8,9,10],blue);
        g.tube([[16*s,-11,4,7.8],[19*s,-17,21,6],[17*s,-20,36,5],[13*s,-23,58,4.5],
            [9*s,-23,73,4],[6*s,-21,78,3.8],[0,-21,80,3.6]],pearl,10);
        for(let i=0;i<9;++i) {
            const z=75-i*6, x=s*(7.5+i*1.2), h=i===0?10:6+1.8*(i%3);
            g.tube([[x,-21,z,2.3],[x,-17,z,1.9],[x,-21+h,z+1,0]],ice,6);
        }
    }
}

function iris(g) {
    for (const s of [-1,1])
        g.ell([s*30.5,0,0],[2.55,6.8,7.7],coral,12,8);
}

function pupil(g) {
    for (const s of [-1,1])
        g.ell([s*31.5,0,.5],[2,5.7,6.6],fire,12,7);
}

function noise(i) {
    const v = Math.sin(i*38.857+91.1)*34927.15;
    return v-Math.floor(v);
}

function sparks(c,t,amount,wind) {
    c.clearRect(0,0,252,352);
    for (let i=0;i<32*amount;++i) {
        const f = (noise(i)+t/(2*Math.PI))%1;
        const x = 252*noise(i+800)+Math.sin(t*2+i)*5+wind*38*f;
        const y = 339-114*f-noise(i+64)*70;
        c.globalAlpha = Math.sin(f*Math.PI);
        box(c,i%4?ice:ivory,x,y,1+i%2,1);
    }
    c.globalAlpha = 1;
}
