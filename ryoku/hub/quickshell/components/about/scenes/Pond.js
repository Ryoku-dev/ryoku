function build(kit) {
    const { box, drum, light, random, island, lantern, night } = kit;
    const vermilion = night ? "#b42b41" : "#ee3622";
    const gold = "#ffd26e", dark = "#2f1530";
    island(493);

    // The stairs climb out of the water to a three-storey pavilion.
    for (let i=0; i<8; i++)
        box(0,i*4,-24-13*i,115,8,17,i%2 ? "#815566" : "#694555");
    for (const s of [-1,1]) {
        box(s*62,14,-70,7,10,124,dark,17);
        for (let i=0;i<3;i++)
            lantern(s*(83+34*i),4,-45+i*28,39-9*i);
    }
    box(0,17,-147,192,36,105,"#5a3748");
    for (let floor=0; floor<3; floor++) {
        const y=36+floor*52, r=86-floor*20;
        box(0,y+18,-143,r*1.78,36,r*1.28,"#682238");
        for (let j=-3;j<=3;j++) {
            const x=j*r*.255;
            light(x,y+20,-142+r*.64,r*.19,22,3,j%2 ? "#ffbd46" : "#ffde8b");
            box(x,y+20,-140+r*.64,1.8,23,2,dark);
        }
        box(0,y+20,-140+r*.64,1.8*r,2.7,4,dark);
        for (const s of [-1,1]) {
            box(s*r*.82,y+19,-141+r*.65,6,39,7,vermilion);
            light(s*r*.9,y+19,-143,1.5,21,r*.93,gold);
        }
        for(let j=0;j<5;j++){
            const size=r*2.54-(r*.28)*j;
            box(0,y+39+j*4,-143,size,5,size*.77,j%2?"#35263d":"#302135");
        }
        light(0,y+36,-143,r*2.55,1.6,r*1.96,gold);
        for (const s of [-1,1]){
            box(s*r*1.19,y+43,-143,r*.43,5,r*1.98,dark,0,0,s*22);
            light(s*r*1.19,y+40,-143,r*.43,1.7,r*1.98,gold,0,0,s*22);
        }
    }
    for(let j=0;j<7;j++)drum(0,203+j*5,-143,17-j*2,4,17-j*2,"#c37b38");
    light(0,245,-143,2,33,2,gold);

    // Shore rocks and maple canopies. The layered leaves hold their silhouette
    // when the camera orbits over the pond.
    for (let i=0;i<67;i++){
        const a=(random()-.5)*3.92, r=164+random()*58, sz=13+random()*23;
        const x=Math.sin(a)*r, z=-Math.cos(a)*r;
        box(x,4,z,sz*1.5,sz,sz*1.4,i%2?"#3c4756":"#35243b",12,random()*180,18);
        if(i%2)box(x,sz*.66,z,sz*1.23,6,sz*1.3,"#345144",4,random()*180,8);
    }
    const pink = night ? ["#743d83","#fa6b91","#b83276","#e44f87","#f78ca0"]
                       : ["#c12c50","#ee5145","#ff9963","#e33739","#ff7462"];
    for (const s of [-1,1]) {
        const x=s*174, z=s*47, h=s>0?130:161;
        box(x,h*.33,z,21,h*.74,16,dark,0,-13,s*9);
        for(let k=0;k<7;k++){
            const tx=x+Math.cos(k*2.7)*37, tz=z+Math.sin(k*2.7)*30, ty=h-44+k*12;
            box((x+tx)/2,(ty+67)*.5,tz,9,ty-51,9,dark,0,0,(x-tx)*.8);
            for(let j=0;j<10;j++){
                const size=14+random()*27;
                box(tx+random()*40-20,ty+random()*33-12,tz+random()*54-27,
                    size, .68*size, size, pink[(k+j)%pink.length],27,random()*180,13);
            }
        }
    }

    // The arched bridge is assembled along a rotated local axis.
    const a=.28, ca=Math.cos(a), sa=Math.sin(a);
    function part(x,y,z,w,h,d,color,angle,lit) {
        (lit?light:box)(x*ca+z*sa,y,109+z*ca-x*sa,w,h,d,color,0,16,angle);
    }
    for (let i=-18; i<=18; ++i) {
        const x=i*10, y=15+39*(1-x*x/32400), angle=-x*.136;
        part(x,y,0,10.1,5,57,i%2?"#9e4a35":"#643431",angle);
        for(let s of [-1,1]) {
            part(x,y-5,s*25,10.7,8,6,vermilion,angle);
            part(x,y+21,s*25,11.4,4,5,vermilion,angle);
            part(x,y+23,s*25,11.4,1.2,6,gold,angle,true);
            if(i%3===0) {
                part(x,y+9,s*25,5,32,5,vermilion,0);
                part(x,y+27,s*25,7,4,7,gold,0,true);
            }
            if(i%8===0)
                part(x,y*.5,s*19,6,y,7,dark,0);
        }
    }
    for(const s of [-1,1]) {
        box(s*58,74,-15,11,128,11,vermilion);
        box(s*58,27,-15,15,32,15,dark);
        light(s*58,41,-15,15,4,15,gold);
        box(s*58,138,-15,18,7,18,dark);
    }
    box(0,111,-15,166,8,11,vermilion);
    box(0,138,-15,195,13,19,vermilion);
    box(0,127,-8,16,25,6,dark);
    light(0,127,-4,5,14,2,gold);
    for(let j=-6;j<=6;j++){
        const x=j*16,y=149+.0012*x*x;
        box(x,y,-15,17,8,23,dark,0,0,x*.14);
        light(x,y+5,-15,17,2,24,gold,0,0,x*.14);
    }
}
