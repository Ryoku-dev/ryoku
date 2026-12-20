function build(kit) {
    const { box, light, random, night } = kit;
    const warm = night ? "#ff4f8d" : "#ff6345";
    const cool = night ? "#42e2ff" : "#53edcd";
    const yellow = "#ffe398";
    const dark = night ? "#120f25" : "#2e1c34";
    const pink = night ? "#cb6cff" : "#ff479a";

    // Three banks of distant apartment towers leave room for the broadcast mast.
    for (let side of [-1,1]) {
        for (let i=0;i<18;i++) {
            const x=side*(112+i%6*157+random()*46), z=-745-Math.floor(i/6)*310;
            const w=76+random()*122,h=148+random()*315+Math.abs(x)*.17;
            box(x,h/2,z,w,h,w, i<6 ? "#3e2853" : "#644063");
            box(x,h+12,z,w*.66,24,w*.77,dark);
            light(x,h+2,z,w+3,3,w+3,i%3 ? cool : warm);
            for(let j=0;j<8;j++){
                if(random()<.25)continue;
                const dx=(random()-.5)*w*.65;
                light(x+dx,h-23-j*14,z+w*.5,random()*w*.28+7,4,3,j%3 ? "#9074b7" : yellow);
            }
        }
    }
    for(let i=0;i<11;i++){
        const half=84-7*i,y=i*40+61;
        for(let side of [-1,1]) {
            box(side*half,y,-645,9,44,10,warm,0,0,side*10);
            light(side*half,y,-638,2.6,45,3,yellow,0,0,side*10);
            box(0,y,-642,Math.sqrt(half*half*4+1520),3,4,dark,0,0,side*Math.atan2(39,2*half)*180/Math.PI);
        }
        box(0,y+22,-645,half*2.31,4,10,dark);
    }
    for(let h of [261,398,495]) {
        const w=(530-h)*.29+36;
        box(0,h,-645,w,27,45,dark);
        light(0,h,-645,w+2,13,46,warm);
        light(0,h+19,-645,w+12,3,52,yellow);
    }
    box(0,563,-645,6,120,6,dark);
    for(let j=0;j<4;j++)
        light(0,533+j*29,-645,7,17,7,warm);

    for(let side of [-1,1]){
        box(side*200,-11,0,195,30,1900,dark);
        light(side*105,3,0,3,3,1900,side>0?cool:warm);
        for(let j=0;j<19;j++){
            box(side*144,5,-655+64*j,74,3,60,"#413149");
            light(side*91,.9,-660+j*59,2,.6,27,"#f6b66a");
        }
        for(let j=0;j<6;j++){
            const h=245+random()*220,z=-540+j*206,x=side*(236-j*5);
            const glow=(j+(side>0?1:0))%2 ? warm : cool;
            const neon=j%3===0 ? yellow : pink;
            box(x,h*.5,z,156,h,195,dark);
            box(x,h+11,z,116,22,131,"#28183b");
            for(let k=0;k<6;k++){
                const cy=108+k*46;
                if (cy+31>h)break;
                box(x-side*6,cy,z+2,150,32,199,"#201633");
                for(let b=-1;b<=1;b++) {
                    if(random()<.42)continue;
                    light(x-side*83,cy,z+b*53,5,18,26,random()<.33?glow:yellow);
                    light(x+b*41,cy,z+103,21,17,4,k%2?"#8164bb":neon);
                }
                box(x,cy-19,z,182,4,208,"#48213c");
                if(k%3===0)light(x,cy-18,z,184,1.8,210,glow);
            }
            // Cantilevered lanterns and awnings carry abstract neon signs.
            for(let k=-2;k<=2;k++){
                light(x-side*81,37,z+k*33,8,49,24,k%2?neon:glow);
                box(x-side*89,37,z+k*33,5,52,2,dark);
            }
            box(x-side*95,72,z,39,10,188,"#73204d",0,0,side*17);
            light(x-side*116,69,z,3,4,188,glow);
            const sx=x-side*102,sz=z+66;
            const offset=side*(j%3===1?47:-19);
            box(sx,186+offset,sz,41,136,12,glow);
            box(sx,186+offset,sz+5,36,131,8,dark);
            for(let k=0;k<4;k++) {
                let y=143+29*k+offset;
                if (k===1) {
                    light(sx,y,sz+11,13,13,2,glow,0,0,45);
                    light(sx,y,sz+13,5,5,2,neon,0,0,45);
                } else {
                    light(sx,y,sz+11,22,3,2,glow);
                    light(sx-3,y+6,sz+11,16,2,2,glow);
                    light(sx+4,y-6,sz+11,14,2,2,neon);
                }
            }
        }
        for(let j=0;j<6;j++){
            const z=-480+j*162;
            box(side*117,65,z,4,126,4,dark);
            box(side*107,131,z,26,4,4,dark,0,0,side*-8);
            light(side*96,128,z,17,4,10,yellow);
        }
    }
    // Sagging overhead power lines join the buildings at different depths.
    for(let i=0;i<5;i++) {
        const z=i*116-275,h=264+i*21;
        for(let k=-7;k<=7;k++){
            const x=k*22, y=h+x*x*.0017+(i%2?-.18:.21)*x;
            box(x,y,z,25,.96,1.5,"#0e0a20",0,0,x*.18+(i%2?-10:12));
            if(i%2===0||k%3!==0)continue;
            light(x,y-12,z,8,16,8,i===3?warm:yellow);
            box(x,y-4,z,10,3,10,dark);
        }
    }
}
