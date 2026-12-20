// River stones and two bronze lamps at the edge of Moonfang's pool.
// Position all the flecks in world space so they turn with the model.
const black = "#03070c", shadow = "#080f19", deep = "#101d2b", slate = "#192d40";
const dusk = "#26435a", blue = "#41637a", mist = "#6f93a4", ice = "#acd0d5";
const bronze = "#693f31", copper = "#bf7247", gold = "#f2ac69", glow = "#ffe3aa";
const tau = Math.PI * 2;
const lampX = 26, lampZ = 73;

function wick(side) {
    return [lampX*side,29,lampZ];
}

function noise(i) {
    const v = Math.sin(38.857 * i + 91.1) * 34927.15;
    return v - Math.floor(v);
}

function ring(n, point) {
    const out = [];
    for (let i = 0; i < n; ++i) {
        const a = tau * i / n;
        out.push(point(Math.cos(a), Math.sin(a), i));
    }
    return out;
}

function band(g, lower, upper, tint) {
    for (let i = 0; i < lower.length; ++i) {
        const j = (i + 1) % lower.length;
        g.quad(lower[i], upper[i], upper[j], lower[j], tint(i));
    }
}

function crown(g, rim, peak, tint) {
    for (let i = 0; i < rim.length; ++i)
        g.tri(rim[i], peak, rim[(i + 1) % rim.length], tint(i));
}

function boulder(g, x, z, w, h, seed, large) {
    const sides = large ? 9 : 6;
    const depth = w*(.66 + .36*noise(seed+3));
    const edge = (r,y) => ring(sides, (u,v,i) => {
        const k = r*(.95+.1*noise(i+seed));
        return [x+w*(u*k+.09*y),h*(y+.08*u-.04*v),z+depth*v*k];
    });
    const base = edge(.97,large ? -.62 : -.55), waist = edge(1,.24), cap = edge(.68,.83);
    const warm = Math.hypot(Math.abs(x)-lampX,z-lampZ) < 15;
    const top = warm ? "#795447" : noise(seed+2) > .38 ? dusk : slate;
    if (large) {
        const bottom = edge(.7,-1.5);
        band(g,bottom,base,() => black);
        band(g,base,waist,() => shadow);
    }
    band(g,large ? waist : base,cap,i => i < sides*.36 ? slate : deep);
    crown(g,cap,[x+.12*w,h,z-.09*depth],i => i === 1 ? (warm ? copper : blue) : top);
}

function bank(g) {
    const layer = (r,y) => ring(44,(u,v,i) => {
        const radius = r*(1 + .028*Math.cos(i*tau*3/44) + .017*Math.sin(i*tau*7/44));
        return [u*radius,y,v*radius];
    });
    const top = layer(76,0), lip = layer(85,-2), rim = layer(87,-8), foot = layer(77,-18);
    crown(g,top,[0,.2,0],() => deep);
    band(g,lip,top,() => deep);
    band(g,rim,lip,() => shadow);
    band(g,foot,rim,() => black);
    crown(g,foot.slice().reverse(),[0,-20,0],() => black);

    for (let i = 0; i < 20; ++i) {
        const t = tau*(i+.16*noise(i))/20, r = 75+noise(30+i)*4;
        const x = Math.cos(t)*r, z = Math.sin(t)*r;
        if (Math.hypot(Math.abs(x)-lampX,z-lampZ) < 11)
            continue;
        const height = (6+noise(i+5)*6)*(z>25 ? .56 : 1);
        boulder(g,x,z,11+noise(i+16)*5,height,70+i,true);
    }
    for (let i = 0; i < 28; ++i) {
        const t = tau*i/28, r = 61+noise(105+i)*19;
        const x = Math.cos(t)*r, z = Math.sin(t)*r;
        if (Math.hypot(x,z-48)>36 && Math.hypot(Math.abs(x)-lampX,z-lampZ)>7)
            boulder(g,x,z,3+noise(230+i)*5,2+noise(94+i)*4,i+128,false);
    }
}

function pool(g) {
    const edge = (r,y) => ring(32,(u,v,i) => {
        const k = r*(.97+.04*noise(i+61));
        return [34*u*k,y,48+30*v*k];
    });
    const water = edge(.97,1);
    band(g,edge(1.04,0),water,i => i%4 ? shadow : slate);
    crown(g,water,[0,1,48],() => "#203d53");
    for (let i = 0; i < 18; ++i) {
        const x = 35*Math.cos(2.4*i), z = 48+31*Math.sin(2.4*i);
        if (Math.hypot(Math.abs(x)-lampX,z-lampZ)>7)
            boulder(g,x,z,2+noise(i+28)*3,1.5+noise(i+57)*2,340+i,false);
    }
    // Little rings under the dragon's muzzle.
    for (let n=0; n<3; ++n) {
        const r = 3+n*5, y = 1.18+n*.03;
        const arc = radius => ring(18,(u,v) => [u*radius,y,53+v*radius]);
        const a = arc(r), b = arc(r+1.1);
        for (let i = 0; i < a.length; ++i) {
            if (noise(i+40*n) < n*.17) continue;
            const j = (i+1)%a.length;
            g.quad(a[i],a[j],b[j],b[i],n===0 ? ice : i%3 ? mist : blue);
        }
    }
    // Flecks on the shallows catch the moon. Lantern light breaks up at the banks.
    for (let i = 0; i < 216; ++i) {
        const r = .92*Math.sqrt(noise(i+249)), t = 2.4*i;
        const x = 34*r*Math.cos(t), z = 48+30*r*Math.sin(t);
        const warm = Math.abs(x)>20 && z>54;
        const tint = warm ? i%4 ? copper : glow : i%16===0 ? ice : i%5 ? blue : shadow;
        const y = 1.05+noise(i)*.09, w = .45 + noise(i+412)*1.6;
        g.tri([x-w,y,z+.62],[x+w,y,z-.8],[x+.27,y,z+1.1],tint);
    }
}

function lantern(g,x) {
    const hoop = (radius,y) => ring(8,(u,v) => [x+u*radius,y,lampZ+v*radius]);
    let last = hoop(4.4,-1);
    // Cast iron foot, brass ferrules, wick pan and rolled lip.
    for (const [r,y,tint] of [[4,2,deep],[2,4,dusk],[1.45,6,slate],[1.25,21,deep],
        [1.8,22,bronze],[1.8,23,copper],[1.1,24,deep],[4.8,26,shadow],
        [5.2,27,bronze],[5.2,28,copper],[4.4,28.8,gold]]) {
        const next = hoop(r,y);
        band(g,last,next,i => i===1 && tint===deep ? dusk : tint);
        last = next;
    }
    crown(g,last,[x,29,lampZ],i => i%2 ? glow : gold);
    const hood = hoop(5.6,38.6);
    for (let i=0; i<4; i+=1) {
        const a = last[i*2];
        const post = y => ring(4,(u,v) => [a[0]+.48*u,y,a[2]+.48*v]);
        band(g,post(28.6),post(39),j => j===1 ? bronze : deep);
    }
    crown(g,hood.slice().reverse(),[x,38,lampZ],() => bronze);
    const eave = hoop(5.9,39.5), cap = hoop(2.6,42.3);
    band(g,hood,eave,() => shadow);
    band(g,eave,cap,i => i<3 ? blue : dusk);
    crown(g,cap,[x,45.4,lampZ],i => i<3 ? dusk : deep);
    band(g,hoop(1.25,44),hoop(.55,45.9),() => copper);
    crown(g,hoop(.55,45.9),[x,46.6,lampZ],() => glow);
}

function island(g) {
    bank(g);
    pool(g);
    lantern(g,-lampX);
    lantern(g,lampX);
}

// Each flame moves independently inside a stationary cage.
function flame(g) {
    const ringAt = (r,y,dx) => ring(8,(u,v) => [u*r+dx,y,v*r]);
    const base = ringAt(2.35,0,0), body = ringAt(2.8,1.8,0), tip = ringAt(1.55,4.6,-.38);
    band(g,base,body,() => "#ffc17e");
    band(g,body,tip,i => i%4 ? glow : "#ffcf91");
    crown(g,tip,[.52,7.65,.25],() => "#fff2c9");
}
