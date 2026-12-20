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
        gape: .033+.047*breath+.17*urge,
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
        const h = i === 0 ? 35 : i<3 ? 15 : i%3 === 0 ? 11 : 8;
        poly(c,denim,[x-2,y-4,x+10,y-6,x+7,y+5,x+4,y+h,x+1,y+h*.64]);
        poly(c,ice,[x-1,y-4,x+7,y-5,x+4,y+h-2,x+1,y+h*.63]);
        poly(c,ivory,[x-1,y-1,x+4,y-3,x+3,y+h*.8,x+1,y+h*.63]);
        if(i===0) poly(c,honey,[x+1,y+18,x+4,y+28,x+3,y+34]);
    }
}

function jaw(c, m) {
    c.save();
    c.translate(157,162);
    c.rotate(-m.gape);
    c.translate(-157,-162);
    poly(c,ink,[159,149,178,170,152,178,105,209,55,228,49,220,50,209,92,184,128,167]);
    for (let i=0;i<8;i++) {
        const x=56+i*10, y=216-i*5, tip=y-9-i%3;
        poly(c,denim,[x-1,y,x+1,tip,x+6,y-3,x+10,y-5,x+10,y]);
        poly(c,ice,[x,y-1,x+1,tip,x+4,y-4]);
    }
    poly(c,denim,[53,213,94,197,135,175,159,155,173,168,146,179,105,205,59,225,51,221]);
    poly(c,ice,[56,214,86,202,112,193,143,176,154,175,103,205,57,225,52,221]);
    poly(c,pearl,[53,214,61,212,59,215,104,197,125,193,106,203,57,225,52,221]);
    poly(c,ivory,[54,218,61,215,59,219,90,209,79,215,57,224,53,221]);
    poly(c,blue,[95,205,132,185,121,193,107,201]);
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
    for(let i=0;i<50;i++) {
        const x=49+noise(i)*42;
        box(c,i%3 ? blue : pearl,x,179-(x-49)*.57-11*noise(i+70),i%3===0 ? 2:1,1);
    }
    for(let i=0;i<22;i++)
        box(c,i%3 ? slate : ice,116+noise(i)*34,115+noise(i+156)*13,1+i%2,1);

    // Keep the iris centred in its socket as the lid closes.
    const cx = 122-m.look*3+m.wake*(m.x/252-.5)*6, cy=149+Math.sin(m.t)*1.6;
    glow(c,coral,cx,cy,24,(.16+m.flare*.22)*m.lid);
    const r=8+m.flare*.6;
    oval(c,rust,cx,cy,r+1,(r+1)*m.lid);
    oval(c,honey,cx,cy,r,r*m.lid);
    oval(c,fire,cx-1,cy-1,r-2,(r-2)*m.lid);
    if (m.lid>.17) {
        poly(c,"#90402e",[cx-2,cy-6*m.lid,cx,cy,cx-1,cy+6*m.lid,cx-3,cy]);
        box(c,ivory,cx+2,cy-4*m.lid,2,2);
    }
    if (m.lid<.5) thread(c,ice,1,[109,148,114,151,126,150,135,146]);
}

function whiskers(c,m) {
    for (let i=0;i<3;i++) {
        const y=Math.sin(m.t+i*1.2)*6+m.wind*7;
        thread(c,i===1 ? blue : denim,1,[108,128,76,94-i*5,102+y,81,60+y*2,56-i*6]);
        thread(c,i===1 ? ice : blue,1,[176,144,199,144-i*8,239+y,120,217+y*2,74-i*9]);
    }
    // Long barbel, with a second filament that lags its motion.
    for(let i=0; i<2; i++) {
        const f=7*Math.sin(m.t*2-i*.7)+m.wind*12;
        thread(c,i ? blue : ice,1,[57,181,24,184,7,153+f,18,139+f,
            26,128+f,27,140+f,21,143+f]);
        thread(c,i ? denim : ice,1,[85,175,123,207,191,187,194,217+f,
            197,242+f,166,235+f,175,221+f]);
    }
}

function spine(c,m) {
    const x = 170+m.dx, y = 141+m.dy;
    const arc = [207,270,205,234,304+4*m.look,158,x,y];
    thread(c,ink,37,arc);
    thread(c,slate,32,arc);
    thread(c,blue,25,arc);
    thread(c,ice,15,arc);
    thread(c,pearl,7,arc);
    // The vertebrae follow the same cubic as the silhouette.
    for(let i=1;i<13;i++) {
        const u=i/13,v=1-u;
        const px=207*v*v*v+3*205*u*v*v+3*arc[4]*u*u*v+x*u*u*u;
        const py=270*v*v*v+3*234*u*v*v+3*158*u*u*v+y*u*u*u;
        const angle=Math.atan2(-36*v*v-152*u*v+(y-158)*u*u,-2*v*v+2*(arc[4]-205)*u*v+(x-arc[4])*u*u);
        c.save();
        c.translate(px,py);
        c.rotate(angle);
        poly(c,slate,[-4,14,2,8,5,-15,6,-15,5,5,2,13]);
        poly(c,denim,[-10,13,-3,14,-20,28,-16,18]);
        poly(c,ice,[-10,13,-7,14,-18,23]);
        poly(c,ivory,[-6,-1,1,-6,-2,0]);
        c.restore();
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
