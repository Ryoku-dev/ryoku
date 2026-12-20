// Voxel terraces, a winding stream and a lantern hut.
function build(kit) {
    const { box, light, random, night, lantern } = kit;
    const grass = night ? ["#387681","#376978","#418184"] : ["#69a156","#8cbb54","#a7bb61"];
    const water = ["#30c3d1","#4ed8d8","#99e8de"];
    for(let row=-7;row<=7;row++) {
        const cx=Math.round(2*Math.sin(row*.54));
        for(let col=-7;col<=7;col++) {
            if(Math.hypot(col,row)>7.45)continue;
            const x=col*31,z=row*31;
            const h=32+Math.round(random()*4)*14;
            box(x,-h/2-11,z,31.1,h,31.1,(col+row)%2?"#472f46":"#644052");
            if(Math.abs(col-cx)<=1 && row>=-2 || row===-3&&Math.abs(col-cx)===0) {
                light(x,-5,z,31.1,10,31.1,water[Math.floor(random()*2)]);
                if(random()<.42)light(x,1,z,15,1.4,4,water[2]);
                continue;
            }
            const y=row<-3?12:0;
            box(x,y/2-4,z,31.1,17+y,31.1,grass[Math.floor(random()*3)]);
            if(y===0 && Math.abs(row+1)>1 && random()<.55) {
                for(let j=0;j<3;j++){
                    let dy=3+Math.floor(random()*4)*3,dx=x+random()*18-9;
                    box(dx,5+dy/2,z,3,dy,3,"#63a552");
                    if(!j)light(dx,5+dy,z,6,5,6,col>1?"#ffbd2f":"#ffeae4");
                }
            }
        }
    }
    // An old footpath, with a short bridge where the river runs across it.
    for(let i=-8;i<=8;i++){
        box(i*15,10,83,13,i%2?8:10,39,i%2?"#975440":"#af614d");
        if(i%3===0)box(i*15,21,100,6,33,6,"#613940");
    }
    for(let x of [-94,88])lantern(x,10,63,20);
    box(0,39,-134,117,57,74,"#d49a60");
    box(0,36,-95,21,46,7,"#74403b");
    for(let side of [-1,1]){
        light(side*33,44,-96,31,25,6,"#ffe573");
        box(side*33,42,-91,3,25,3,"#b35338");
        box(side*33,44,-91,34,3,3,"#783631");
        box(side*56,43,-95,8,55,9,"#923e3d");
    }
    for(let j=0;j<8;j++){
        const w=154-16*j;
        box(0,68+8*j,-134,w,8,109,"#4e2141");
        box(0,71+8*j,-134,w+4,5,113,j%2?"#bf364a":"#e64447");
    }
    box(31,111,-156,17,46,20,"#572f3d");
    box(31,134,-156,23,8,26,"#77353e");
    for(let i=0;i<13;i++){
        const x=(i-6)*33;
        const h=40+Math.floor(random()*8)*10;
        box(x,h*.5,-193,12,h,12,"#59333a");
        for(let j=0;j<4;j++)
            box(x,h-j*13,-193,18+j*11,17,18+j*11,night ? "#274256" : "#255a46");
    }
}

// Each array is in joint-local coordinates, so the whole crown bends as one.
function crown(id, night) {
    const colors=night ? ["#5e3a90","#b652b2","#dd78cb","#f99bcd"] :
        id<4 ? ["#bc4056","#ee6875","#ff96a1","#ffc3a4"] : ["#c74224","#f16124","#fe9b30","#ffd154"];
    let blocks=[];
    for(let i=-3;i<=3;i++){
        for(let j=-3;j<=3;j++){
            const n=(i+4)*17+(j+4)*9+id*41;
            const radius=Math.hypot(i,j);
            if(radius>3.48||radius>2.9&&n%3===0)continue;
            const h=14+Math.round((3.5-radius)*2)*6+n%3*5;
            blocks.push([i*14,h*.4,j*14,14.1,h,14.1,colors[n%3],0,0,0]);
            if(n%4===1)blocks.push([i*14,h,14*j,11,8,13,colors[3],0,0,0]);
        }
    }
    return blocks;
}
