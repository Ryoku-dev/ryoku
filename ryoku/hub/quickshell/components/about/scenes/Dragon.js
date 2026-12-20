// Moonfang. All shapes are in native pixel coordinates. The silhouette
// separates at the skull and jaw joints, with the neck pinned to the bank.
const ink = "#050d20", deep = "#0c1d37", slate = "#1c3c5c", denim = "#315d7d";
const blue = "#518ba6", ice = "#8ac2cf", pearl = "#c6eded", ivory = "#fff5d9";
const rust = "#a34137", coral = "#f07846", honey = "#ffb476", fire = "#ffe8ad";

function poly(c, color, a) {
    c.fillStyle = color;
    c.beginPath();
    c.moveTo(a[0], a[1]);
    for (let i = 2; i < a.length; i += 2)
        c.lineTo(a[i], a[i+1]);
    c.closePath();
    c.fill();
}

function box(c, color, x, y, w, h) {
    c.fillStyle = color;
    c.fillRect(Math.round(x), Math.round(y), w, h);
}

function oval(c, color, x, y, w, h) {
    c.fillStyle = color;
    c.beginPath();
    c.ellipse(x-w, y-h, w*2, h*2);
    c.fill();
}

function thread(c, color, width, a) {
    c.strokeStyle = color;
    c.lineWidth = width;
    c.beginPath();
    c.moveTo(a[0], a[1]);
    for (let i=2; i<a.length; i+=6)
        c.bezierCurveTo(a[i], a[i+1], a[i+2], a[i+3], a[i+4], a[i+5]);
    c.stroke();
}

function glow(c, color, x, y, r, strength) {
    const g = c.createRadialGradient(x,y,0,x,y,r);
    g.addColorStop(0, color);
    g.addColorStop(1, "transparent");
    c.globalAlpha = strength;
    box(c, g, x-r, y-r, r*2, r*2);
    c.globalAlpha = 1;
}

function glint(c, x, y, color) {
    box(c, color, x-2,y,5,1);
    box(c, color, x,y-3,1,7);
    box(c, ivory, x,y,1,1);
}

// Stable dust and facets. No randomness in exported frames.
function noise(i) {
    const v = Math.sin(i*38.857+91.1)*34927.15;
    return v-Math.floor(v);
}

function sky(c, night) {
    const g = c.createLinearGradient(0,0,0,270);
    g.addColorStop(0, night ? "#02071a" : "#254069");
    g.addColorStop(.32, night ? "#103457" : "#678ca5");
    g.addColorStop(.56, night ? "#235576" : "#ffc399");
    g.addColorStop(.8, "#112339");
    g.addColorStop(1, ink);
    box(c,g,0,0,252,352);
    for (let i=0; i<260; ++i)
        box(c,i%8 ? denim : ice,noise(i)*251,noise(i+253)*135,1,1);

    // An uneven terminator, etched craters and a thin atmospheric halo.
    glow(c,night ? "#50ccfd" : honey,59,65,102,.55);
    oval(c,night ? "#528dad" : coral,59,65,39,39);
    oval(c,night ? "#b2e7e5" : fire,59,65,37,37);
    oval(c,night ? "#d4f5eb" : ivory,56,63,34,34);
    c.globalAlpha = .26;
    for (let i=0; i<94; ++i) {
        const r = 32*Math.sqrt(noise(824+i));
        const x = 57+r*Math.sin(i*7), y = 64+r*Math.cos(i*7);
        oval(c,night ? ice : honey,x,y,i%4+1,i%3+1);
    }
    c.globalAlpha = 1;
    for (let j=0; j<4; ++j) {
        const color = ["#224664","#162e4c","#0d203a","#08152a"][j];
        for (let x=0; x<252; x++) {
            const y = Math.floor(118+j*25 + Math.sin(x*.05+j*1.3)*14
                + Math.sin(x*.105+j*3)*7 + noise(x>>1)*3 + x*.07);
            box(c,color,x,y,1,280-y);
        }
        for (let i=0; i<52; ++i) {
            const x = Math.floor(noise(i+j*61)*260);
            const y = 121+j*25 + Math.sin(x*.05+j*1.3)*14 + Math.sin(x*.105+j*3)*7 + x*.07;
            const h = 4+noise(i+512)*12;
            poly(c,color,[x-3,y+5,x,y-h,x+3,y+5]);
        }
    }
    // The far bank, just visible through the arch of the spine.
    for (let i=0; i<43; ++i) {
        const x = i*6+noise(i)*4, y = 216+noise(i+49)*16;
        box(c,slate,x,y,2,44);
        for (let j=0; j<3; j++)
            poly(c,deep,[x-6-j*2,y+j*6+9,x,y-3+j*6,x+5+j*2,y+j*6+7]);
    }
    box(c,ink,0,246,252,106);
    for (let x=0; x<252; x+=3)
        box(c,slate,x,249+noise(x)*5,3,2);
}

// Yaw and pitch draw the gaze and skull in the direction of a drag.
// Each independent idle track meets itself at the six-second seam.
function pose(t, yaw, pitch, zoom, wind, amount, ripple, x, y) {
    const sweep = Math.sin(t), breath = Math.sin(t*2+.8);
    const wake = Math.sin(Math.PI * ripple) * ripple * 1.54;
    const urge = wake * (y < .72 ? 1 : .32);
    const look = Math.tanh(yaw/45);
    const blink = Math.pow((1+Math.cos(t-4.48))*.5, 195);
    return { t, wind, amount, ripple, wake, x:x*252, y:y*352, look,
        zoom: .4 + .6 * zoom, dx: sweep*4-look*14+(x-.5)*wake*21,
        dy: breath*3.5+Math.sin(t-.68)*4+pitch*.51-urge*11,
        tilt: .043*sweep-.038*breath+urge*.085+pitch*.0015,
        gape: .08+.056*breath+.18*urge,
        lid: 1-blink*.985, flare: urge+.5+breath*.24 };
}

function horn(c, x,y,scale, spin) {
    c.save();
    c.translate(x,y);
    c.rotate(spin);
    c.scale(scale,scale);
    poly(c,ink,[-15,2,-5,-24,16,-54,29,-80,33,-106,37,-86,38,-72,31,-52,24,-26,9,-2,-3,7]);
    poly(c,denim,[-13,0,-3,-23,18,-54,30,-80,33,-100,36,-76,32,-61,27,-51,22,-26,10,-5,-2,5]);
    poly(c,blue,[-13,0,-3,-22,19,-55,30,-80,33,-96,33,-77,24,-52,13,-25,0,-7,-1,3]);
    poly(c,ice,[-12,-2,-3,-22,15,-49,11,-38,2,-24,10,-31,-3,-14,-7,0]);
    poly(c,pearl,[-11,-7,-6,-18,-8,-9,-3,-11,-6,-4]);
    poly(c,slate,[3,3,19,-25,15,-16,24,-32,22,-24,10,-5]);
    for (let i=1;i<=4;i++) {
        const X=[0,-4,5,17,25][i], Y=-i*16;
        poly(c,denim,[X,Y,X+5,Y-1,X+13,Y+5,X+6,Y+2]);
        box(c,ice,X+1,Y-1,2,1);
    }
    c.restore();
}

function fangs(c) {
    for (let i=0;i<11;i++) {
        const x = 42+i*8.6, y = 202-i*4.2;
        const h = [36,23,15,18,14,12,20,12,13,16,9][i];
        poly(c,ink,[x-3,y-4,x+11,y-7,x+9,y+8,x+4,y+h+2,x,y+h*.7]);
        poly(c,denim,[x-2,y-4,x+10,y-6,x+7,y+5,x+4,y+h,x+1,y+h*.64]);
        poly(c,ice,[x-1,y-4,x+7,y-5,x+4,y+h-2,x+1,y+h*.63]);
        poly(c,ivory,[x-1,y-1,x+4,y-3,x+3,y+h*.8,x+1,y+h*.63]);
        if(i===0) poly(c,honey,[x+1,y+18,x+4,y+28,x+3,y+34]);
    }
}

function hinge(m, x, y) {
    const cs=Math.cos(m.gape), sn=Math.sin(m.gape);
    return [157+(x-157)*cs+(y-162)*sn,162-(x-157)*sn+(y-162)*cs];
}

function jaw(c, m) {
    const chin=hinge(m,55,217), cheek=hinge(m,137,180), tongue=hinge(m,90,204);
    poly(c,ink,[40,201,121,151,163,156,165,169,cheek[0],cheek[1],
        tongue[0],tongue[1],chin[0],chin[1],47,216]);
    poly(c,"#44142a",[50,201,105,173,148,161,cheek[0],cheek[1]-1,
        tongue[0],tongue[1]-1,chin[0],chin[1]-4]);
    poly(c,"#8d2430",[79,192,140,162,cheek[0],cheek[1]-4,108,182,96,190]);
    glow(c,"#ff4b14",101,188,27,.16+m.wake*.76);
    c.save();
    c.translate(157,162);
    c.rotate(-m.gape);
    c.translate(-157,-162);
    poly(c,ink,[159,149,178,170,152,178,105,209,55,228,49,220,50,209,92,184,128,167]);
    poly(c,"#963043",[53,213,79,196,100,193,130,172,140,172,111,196,64,216]);
    poly(c,coral,[67,206,80,198,97,195,77,202]);
    for (let i=0;i<8;i++) {
        const x=56+i*10, y=216-i*5, tip=y-[15,10,12,9,11,12,8,9][i];
        poly(c,denim,[x-1,y,x+1,tip,x+6,y-3,x+10,y-5,x+10,y]);
        poly(c,ice,[x,y-1,x+1,tip,x+4,y-4]);
        poly(c,fire,[x+1,tip,x+3,y-6,x+1,y-4]);
    }
    poly(c,denim,[53,213,94,197,135,175,159,155,173,168,146,179,105,205,59,225,51,221]);
    poly(c,ice,[56,214,86,202,112,193,143,176,154,175,103,205,57,225,52,221]);
    poly(c,pearl,[53,214,61,212,59,215,104,197,125,193,106,203,57,225,52,221]);
    poly(c,ivory,[54,218,61,215,59,219,90,209,79,215,57,224,53,221]);
    poly(c,blue,[95,205,132,185,121,193,107,201]);
    poly(c,denim,[113,194,145,170,165,167,136,181,140,181,119,194,100,208]);
    poly(c,slate,[98,208,138,180,160,175,143,184,150,185,136,192,125,201,125,196]);
    poly(c,ice,[125,194,148,177,156,176,140,184]);
    poly(c,pearl,[51,213,53,203,60,215,70,219,59,226,52,224,49,220]);
    poly(c,honey,[49,219,51,210,52,221,64,223,57,226,51,223]);
    c.restore();
}

function skull(c, m) {
    // A scalloped crown behind the two long temple horns.
    poly(c,ink,[167,161,185,126,218,105,207,122,246,109,210,140,222,145,191,158]);
    poly(c,slate,[174,148,191,126,217,107,203,128,233,115,204,137,215,143,194,146]);
    poly(c,blue,[187,134,194,124,214,109,207,119]);
    poly(c,denim,[211,132,239,112,232,121]);
    horn(c,130,122,.86,-.08);
    horn(c,166,128,1.1,.23);

    poly(c,ink,[24,196,30,173,40,164,44,145,49,161,68,147,98,123,116,120,139,107,
        146,116,157,110,170,125,184,119,193,132,224,112,213,135,194,151,175,153,
        166,167,184,176,152,177,129,163,114,168,88,181,49,204,34,209,31,229,24,216]);
    poly(c,slate,[28,191,35,173,42,166,45,153,48,163,69,149,99,125,119,122,
        137,111,145,119,155,113,165,126,177,127,189,126,188,139,205,128,
        219,117,211,133,192,149,173,148,163,164,173,172,144,161,112,165,112,159,67,186]);
    // Temple, cheek spines and the ridge of the nose.
    poly(c,denim,[29,183,45,164,64,157,99,126,127,119,136,113,147,125,158,125,
        165,134,155,133,142,143,125,135,90,155,76,165,52,177]);
    poly(c,blue,[35,176,46,166,58,166,67,155,99,127,131,117,141,125,146,127,125,133,
        105,138,89,155,56,171,31,190]);
    poly(c,ice,[48,170,63,162,89,136,128,120,118,128,100,131,86,144,94,144,76,155,49,185]);
    poly(c,pearl,[62,164,94,134,112,128,96,136,78,152,72,160]);
    poly(c,blue,[165,137,187,134,205,131,217,120,211,133,193,146,165,147]);
    poly(c,ice,[162,137,191,132,207,130,202,137,180,142]);
    poly(c,pearl,[172,137,190,133,189,138,179,140]);

    // Negative space around the eye, a nasal fracture and two broken teeth.
    poly(c,deep,[99,143,112,132,147,132,155,142,174,145,160,159,134,165,112,163,93,153]);
    poly(c,"#030718",[112,140,131,132,143,136,144,148,135,158,114,166,103,158,104,149]);
    poly(c,ink,[150,149,156,141,168,140,161,153,148,157]);
    poly(c,ice,[25,193,34,177,46,170,59,170,84,146,91,140,96,151,110,158,106,170,87,180,
        56,195,47,204,33,207,31,226,27,213]);
    poly(c,pearl,[27,192,40,187,52,186,75,170,86,166,90,172,105,169,102,173,87,180,
        56,195,47,204,33,207,31,226,27,213]);
    poly(c,ivory,[26,194,35,198,54,192,70,183,91,176,70,188,55,196,45,204,31,206]);
    poly(c,denim,[30,193,33,182,41,176,48,175,46,179,39,186]);
    poly(c,ink,[33,187,35,181,44,177,42,181,37,186]);
    poly(c,blue,[85,156,90,162,102,166,104,171,95,168,87,163]);
    poly(c,slate,[68,157,64,164,67,169,62,166,61,162]);
    poly(c,denim,[92,147,104,137,130,132,115,140,105,148,100,150]);
    poly(c,pearl,[89,146,99,137,118,133,111,138,104,140,104,145,97,147]);
    poly(c,ivory,[89,143,104,138,101,143,95,145]);
    poly(c,blue,[101,166,114,161,133,160,147,153,161,152,166,164,180,174,147,170,132,166,111,168]);
    poly(c,ice,[108,163,130,161,142,157,154,156,151,163,159,168,141,166,119,168]);
    poly(c,pearl,[109,163,133,163,146,166,133,168,111,168]);
    poly(c,ivory,[110,164,120,164,128,168,113,168]);
    poly(c,denim,[134,161,141,161,146,165,141,164]);
    poly(c,slate,[151,162,156,155,155,161,151,168]);
    poly(c,blue,[27,206,30,209,31,223,35,232,30,230,26,218]);
    // Old fractures catch the reflected torchlight along the cheek.
    poly(c,denim,[54,164,52,174,56,170,58,180,55,175,51,177]);
    poly(c,blue,[68,169,72,179,68,178,69,183,64,178,69,177]);
    poly(c,ink,[94,133,102,127,118,116,109,125,122,124,113,131,103,130]);
    poly(c,ice,[85,140,103,124,116,118,109,124,100,127,97,133]);
    for(let i=0;i<50;i++) {
        const x=49+noise(i)*42;
        box(c,i%3 ? blue : pearl,x,179-(x-49)*.57-11*noise(i+70),i%3===0 ? 2:1,1);
    }
    for(let i=0;i<22;i++)
        box(c,i%3 ? slate : ice,116+noise(i)*34,115+noise(i+156)*13,1+i%2,1);

    // A raked orbit under a projecting brow. The upper eyelid cuts across
    // the iris as the dragon blinks, while the slit tracks the pointer.
    const cx=122-m.look*3+m.wake*(m.x/252-.5)*6;
    const lid = m.lid, h = (6.3 + m.flare)*lid;
    poly(c,"#020616",[96,143,108,136,147,124,164,126,141,146,132,155,110,159,100,154]);
    glow(c,"#ff481b",cx,149,26,(.34+.38*m.flare)*lid);
    if (lid > .05) {
        poly(c,"#db3216",[104,154,118,149-h,140,135,134,145+h*.55,125,149+h,113,154+h*.49]);
        poly(c,coral,[105,154,116,151-h,137,137,131,145+h*.53,123,149+h*.86,114,154+h*.33]);
        poly(c,"#ffcd67",[107,154,118,150-h*.83,135,138,127,149+h*.34,121,150+h*.58,112,155]);
        poly(c,ivory,[110,154,120,149-h*.47,129,144,125,150,117,153]);
        const cy = 149-(cx-122)*.39;
        poly(c,"#270b15",[cx-2,cy-h,cx+1,cy-h*.8,cx+2,cy,cx+1,cy+h*.89,cx-2,cy+h*.25]);
        box(c,fire,cx+3,cy-h*.67,2,1);
    }
    poly(c,ink,[94,139,118,131,155,119,137,137,119,146,102,155,93,152]);
    poly(c,denim,[88,137,99,131,118,134,142,121,163,109,139,134,117,144,102,152,96,150]);
    poly(c,blue,[82,139,100,131,120,134,152,117,127,136,109,144,98,143]);
    poly(c,ice,[90,135,99,128,105,135,121,134,137,127,125,135,104,142,97,140]);
    poly(c,pearl,[76,149,95,131,99,134,105,138,97,139,96,136]);
    poly(c,slate,[101,155,109,158,123,157,112,162,103,163]);
    poly(c,blue,[122,158,138,149,146,136,143,148,157,142,139,155]);
    poly(c,ice,[137,149,151,133,145,144]);
    if (m.lid<.35)
        thread(c,blue,1,[103,154,114,154,130,147,136,139]);
}

function whiskers(c,m) {
    const wind = m.wind*5;
    for (let i=0;i<3;i++) {
        const y=Math.sin(m.t+i*1.2)*5+wind;
        thread(c,i===1 ? blue : denim,1,[109,127,84,110-i*5,97+y,94,64+y,71-i*8]);
        thread(c,i===1 ? ice : blue,1,[176,140,210,133-i*8,218+y,112,238+y,72-i*6]);
    }
    // A pair of trailing blades behind the jaw.
    poly(c,ink,[140,162,165,151,181,171,212,192,177,185,195,200,163,187,147,176]);
    poly(c,slate,[145,166,158,156,183,176,204,189,171,177,184,194,161,181]);
    poly(c,blue,[142,166,157,159,178,176,196,186,169,176,158,172]);
    poly(c,ice,[139,165,149,162,161,171,174,177,154,173]);
    poly(c,denim,[155,175,173,186,184,194,167,187]);
}

// The nape follows the skull, the breast stays braced on the bank. Weight
// each vertex by height so every plate shares the same moving silhouette.
function neckPoint(m, x, y) {
    const a = Math.max(0, Math.min(1, (253-y)/101));
    const w = a*a*(3 - 2*a);
    const swell = Math.sin(m.t*2+.4)*2.5 * Math.sin(a*Math.PI);
    return [x + (m.dx - (y-150)*m.tilt)*w - swell,
            y + (m.dy + (x-168)*m.tilt)*w];
}

function spine(c,m) {
    function scale(color, pts) {
        for (let i = 0; i < pts.length; i += 2) {
            const p = neckPoint(m,pts[i],pts[i+1]);
            pts[i] = p[0];
            pts[i+1] = p[1];
        }
        poly(c,color,pts);
    }

    // Broad, foreshortened shoulders behind the talons.
    poly(c,ink,[-24,177,5,198,24,217,32,241,62,254,4,272,-21,271]);
    poly(c,slate,[-15,191,12,213,23,235,12,230,22,249,-12,260]);
    poly(c,denim,[-9,197,12,215,16,227,5,218,8,231,-7,226]);
    scale(ink,[144,132,183,115,213,119,238,106,232,128,269,111,259,139,289,136,
        282,251,245,267,131,263,134,245,166,223,183,203,185,185,172,175,145,166]);
    scale(deep,[166,132,210,126,231,120,225,137,262,123,249,145,275,142,278,244,
        217,244,157,243,183,215,195,193,182,171]);
    // A narrow strip of moonlight grazes the back. Overlapping dark scales
    // break up the edge rather than crossing the throat in parallel bands.
    scale(slate,[177,131,224,124,217,138,257,119,240,147,270,134,270,179,233,188,217,171]);
    scale(blue,[206,136,233,117,221,138,258,118,237,144,224,146,244,129,218,142]);
    scale(ice,[222,134,250,121,233,132,218,143]);
    scale(denim,[227,159,265,135,251,158,233,178,255,168,236,194,219,198,231,182,231,169]);
    scale(blue,[226,170,244,147,262,143,244,153,235,172,232,162]);
    scale(denim,[240,188,265,168,266,192,244,215,219,225,232,209,222,210]);
    scale(slate,[227,220,256,194,245,218,266,211,264,233,212,243,199,236]);
    scale(ink,[158,149,218,142,227,153,215,165,229,167,213,199,220,194,214,209,
        183,238,167,235,189,205,195,185,174,167]);
    // Lobed throat scutes widen where the neck sweeps into the chest.
    scale(denim,[151,161,176,158,207,170,213,182,195,178,206,194,196,211,172,239,
        131,254,123,244,157,225,177,205,183,188,177,177]);
    scale(blue,[148,161,171,160,199,174,188,172,198,181,205,195,188,183,181,174]);
    scale(ice,[148,163,164,163,187,173,197,185,174,172]);
    scale(deep,[171,175,196,182,206,198,186,190,183,183]);
    scale(ice,[176,175,193,182,196,189,181,185]);
    scale(blue,[183,188,197,193,203,203,195,202,180,196]);
    scale(pearl,[182,187,191,191,195,197,180,193]);
    scale(deep,[180,196,194,201,200,211,178,204]);
    scale(blue,[178,197,193,204,194,209,172,204]);
    scale(ice,[180,195,187,201,174,201]);
    scale(slate,[170,206,185,211,194,224,166,216]);
    scale(ice,[172,204,186,210,190,217,172,212,164,214]);
    scale(pearl,[171,203,178,208,168,209,161,216]);
    scale(ink,[171,214,190,224,168,218,151,221]);
    scale(blue,[163,213,179,222,184,229,160,223,143,232]);
    scale(ice,[160,213,172,221,157,219,143,229]);
    scale(blue,[146,227,170,229,150,233,125,245]);
    scale(honey,[173,203,164,213,147,226,137,231,154,216]);
    scale(ink,[127,244,153,237,171,236,195,224,185,240,215,235,231,247,115,254]);
    scale(slate,[159,238,202,211,223,202,202,228,224,220,214,230,184,241,198,226]);
    scale(deep,[153,232,190,236,218,219,265,206,280,260,191,269,134,256,111,251]);
    scale(denim,[122,244,153,231,169,232,146,240,154,242,139,250]);
    scale(slate,[142,250,177,231,213,225,183,243,201,240,171,251]);
    scale(blue,[130,240,143,234,157,232,137,240]);
    scale(rust,[123,244,143,230,158,226,141,235,152,233,139,242]);
    scale(honey,[126,241,152,224,144,233]);
    scale(denim,[175,244,186,232,205,218,226,215,207,219,191,237,190,230]);
    scale(blue,[186,233,201,219,216,217,203,221]);
    scale(slate,[211,234,237,214,264,200,247,222,248,214,235,224,240,217]);
    scale(denim,[219,230,239,212,258,207,242,214]);
    for (let i=0; i<34; ++i) {
        const p=neckPoint(m,222+noise(i+57)*38,152+noise(i+20)*81);
        box(c,i%6 ? slate : blue,p[0],p[1],i%3+1,1);
    }
}

function claw(c, x, y, size, side) {
    c.save();
    c.translate(x,y);
    c.scale(size*side,size);
    poly(c,ink,[-46,-16,-12,-23,20,-14,38,-3,31,14,5,4,-34,11]);
    for(let i=0; i<4; i++) {
        c.save();
        c.translate(i*17-27,Math.abs(i-1.6)*6);
        c.rotate(.3-i*.22);
        c.scale(1,[.82,1.08,1,.88][i]);
        poly(c,ink,[-12,3,-14,-9,-6,-17,5,-17,11,-9,9,10,4,29,-2,41,-7,21]);
        poly(c,denim,[-11,-6,-8,-13,2,-16,8,-10,8,9,3,27,-2,37,-5,23]);
        poly(c,blue,[-8,-7,-8,-12,2,-15,6,-11,3,16,-2,35,-4,17]);
        poly(c,ice,[-6,-4,-7,-9,-2,-13,4,-12,0,-6,1,5,-2,30]);
        poly(c,pearl,[-5,-8,-3,-11,1,-10,-2,1,-2,17]);
        poly(c,slate,[-12,-6,-8,-4,-7,11]);
        if(i===3) poly(c,honey,[-2,34,3,6,7,-7,7,6,3,26]);
        c.restore();
    }
    c.restore();
}

function lantern(c,x,y,k,t) {
    c.save();
    c.translate(x,y);
    c.scale(k,k);
    glow(c,coral,0,0,25,.43+.18*Math.sin(t*3));
    poly(c,ink,[-5,25,-3,7,-9,4,-8,1,-3,0,3,1,8,2,7,5,3,7,6,25]);
    box(c,denim,-3,8,2,16);
    box(c,coral,-6,2,13,2);
    poly(c,coral,[-4,2,-6,-2,-1,-11,Math.sin(t*3)*3,-17,4,-6,6,-3,5,2]);
    poly(c,honey,[-4,1,-3,-5,1,-11,2,-6,4,-2,3,2]);
    oval(c,ivory,0,0,3,3);
    for(let i=0;i<4;i++) {
        const a = (i*.25+t/Math.PI)%1;
        box(c,i%2 ? honey:coral,Math.sin(i+t*2)*6,-4-a*24,1,2);
    }
    c.restore();
}

function pool(c,m) {
    const t=m.t;
    oval(c,deep,125,315,178,66);
    oval(c,slate,126,301,123,40);
    oval(c,"#174b67",122,298,100,36);
    glow(c,"#2ec6cf",122,301,46,.56);
    for(let i=0;i<142;i++) {
        const a = i*4.89, r = Math.sqrt(noise(i+6));
        const x = 123+123*Math.sin(a)*r+Math.sin(t*2+i)*3;
        const y = 300+37*Math.cos(a)*r+Math.sin(t+i)*2;
        box(c,i%5 ? deep:blue,x,y,1+i%13,1);
    }
    // Broken reflection of the moon and both lanterns.
    for(let i=0;i<38;i++) {
        const h = Math.sin(i*3+t*3);
        box(c,i%4 === 0 ? pearl : ice,119+h*8,275+i*1.5,3+i%8,1);
        if (i%3) {
            box(c,i%4 ? coral:honey,74+h*4,289+i,2+i%6,1);
            box(c,i%4 ? coral:honey,167-h*4,295+i,2+i%6,1);
        }
    }
    const tx=m.ripple ? Math.max(32,Math.min(220,m.x)) : 122;
    const ty=m.y>255 ? Math.min(m.y,325) : 298;
    for(let i=0;i<5;i++) {
        const a = i<3 ? (i/3+t/Math.PI)%1 : 1-m.ripple+(i-3)*.15;
        if (a>=1) continue;
        const x = i<3 ? 122:tx, y=i<3 ? 298:ty, w=(i<3 ? 54:78)*a;
        c.globalAlpha=1-a;
        thread(c,i<3 ? pearl:fire,1.5,[x-w,y,x-w,y+w*.31,x+w,y+w*.31,x+w,y]);
        thread(c,i<3 ? ice:honey,1,[x-w*.93,y-2,x-w*.9,y-w*.23,x+w*.9,y-w*.23,x+w*.93,y-2]);
    }
    c.globalAlpha=1;
    for (let i=0;i<12;i++) {
        const f = 1-m.ripple;
        if(f<.66) box(c,i%2 ? ivory:ice,tx+Math.sin(i*51)*f*84,ty-f*(.66-f)*(168+96*noise(i)),2,2);
    }
    const drop = (t/Math.PI+.85)%1;
    box(c,pearl,122,267+drop*drop*32,2,3);
    glow(c,ice,123,296,14,1-drop);

    // Two uneven ridges, rocks in the foreground and pearl-tipped talons.
    for (let side=0; side<2; side++) {
        for (let i=0;i<11;i++) {
            const x = side ? 253-i*10 : i*10;
            const y = 250+noise(i+side*27)*11;
            poly(c,ink,[x-15,y+14,x-7,y-8,x+4,y-11,x+14,y-4,x+14,y+10,x,y+17]);
            poly(c,denim,[x-12,y+5,x-5,y-8,x+4,y-9,x+10,y-3,x+5,y+3]);
            poly(c,slate,[x-8,y+9,x+5,y+3,x+9,y-2,x+12,y+8]);
            box(c,blue,x-4,y-7,6,1);
        }
    }
    claw(c,25,257,.94,1);
    claw(c,225,264,1.09,-1);
    lantern(c,75,268,.96,t);
    lantern(c,169,275,1.08,t+3);
    for(let i=0;i<24;i++) {
        const x = i*11-4,y=329+20*Math.sin(i/24*Math.PI)+noise(i)*8;
        poly(c,ink,[x-12,356,x-10,y+3,x-3,y-5,x+5,y-4,x+13,356]);
        if (i%3!==0) {
            poly(c,slate,[x-10,y+3,x-3,y-5,x+5,y-4,x,y-2,x+3,y+1,x-4,y]);
            box(c,denim,x-4,y-5,5,1);
        }
    }
}

function draw(c,m) {
    c.clearRect(0,0,252,352);
    const t = m.t;
    for (let i=0;i<13;i++) {
        const x=8+noise(i+58)*80+7*Math.sin(t+i*.8)+m.wind*14;
        const y=38+Math.floor(noise(i+5)*68);
        c.globalAlpha=i%2 ? .55 : .35;
        const length=29+i%4*6;
        poly(c,slate,[x-40,y+1,x-14,y-1,x,y-1,x+4,y-3,x+8,y-3,
            x+14,y,x+length-8,y,x+length,y+1,x-33,y+2]);
        box(c,ice,x-7,y+2,20+i%4*4,1);
    }
    c.globalAlpha=1;
    glint(c,107,38+2*Math.sin(t),ice);
    glint(c,129+Math.sin(t)*3,73,pearl);
    glint(c,24,27,blue);
    c.save();
    c.translate(126,246);
    c.scale(m.zoom,m.zoom);
    c.translate(-126,-246);
    spine(c,m);
    c.save();
    c.translate(168+m.dx,150+m.dy);
    c.rotate(m.tilt);
    c.translate(-168,-150);
    jaw(c,m);
    fangs(c);
    skull(c,m);
    whiskers(c,m);
    // Sparks rising from the nostril come in two bursts per breath.
    const exhale = (1-Math.cos(t*2))*.5;
    for(let i=0;i<14;i++) {
        const a=(i/14+t/Math.PI)%1;
        const x=37-26*a+Math.sin(t*3+i)*4;
        const y=181-a*(31+noise(i)*24);
        c.globalAlpha=(1-a)*Math.min(1,exhale+m.wake);
        box(c,i%3 ? ice : honey,x,y,1+i%2,1+i%2);
    }
    c.globalAlpha=1;
    if (m.wake>.01) {
        // A tap pulls a short-lived trail of warm sparks out of the mouth.
        const f=1-m.ripple;
        for (let i=0;i<22;i++) {
            const a=(f*2+noise(i))%1, x=67-a*68, y=208+Math.sin(i*13+t*5)*a*15;
            if(i%3===0) glow(c,coral,x,y,11,m.wake*(1-a)*.6);
            c.globalAlpha=m.wake*(1-a);
            box(c,i%3 ? honey:ivory,x,y,1+i%4,1+i%2);
        }
        c.globalAlpha=1;
    }
    c.restore();
    c.restore();
    pool(c,m);
    for(let i=0;i<m.amount*85;i++) {
        const a = (noise(i+170)+t/(2*Math.PI))%1;
        const x = noise(i+20)*252+Math.sin(i*83+t*2)*5 + m.wind*19*(a-.5);
        const y = 315-a*171;
        const heat = Math.sin(a*Math.PI)*(.6+.39*Math.sin(i+t*3));
        if(i%9===0)glow(c,honey,x,y,6,heat*.34);
        c.globalAlpha=heat;
        box(c,i%3 ? ice : honey,x,y,1+(i%11===0),1+(i%8===0));
    }
    c.globalAlpha=1;
}
