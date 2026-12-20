// Moonfang's skeleton. +Y is up and +Z points towards the pool. Bone ends
// overlap at the joints so the eyes can follow the silhouette through a turn.
function body(g) {
    const slate="#234563", denim="#386382", blue="#518ba6";
    const frost="#76acbf", ice="#9fced7", pearl="#c6e7e6", ivory="#fff3d4";

    // A single, continuous spinal column. Leave the inside of the long
    // S-curve smooth, with the cervical processes swept towards the nape.
    const spine=[
        [0,19,-36,9],[0,31,-43,9],[0,43,-49,8],[0,56,-52,8],
        [0,68,-49,9],[0,78,-42,10],[0,89,-39,10],[0,100,-42,9],
        [0,110,-45,8],[0,120,-45,8],[0,130,-41,8],[0,139,-33,8],
        [0,146,-22,8.5],[0,151,-9,10],[0,153,5,12]
    ];
    g.tube(spine,blue,9);
    for (let i=1;i<spine.length-1;i++) {
        const [,y,z,r]=spine[i];
        const dy=spine[i+1][1]-spine[i-1][1], dz=spine[i+1][2]-spine[i-1][2];
        const len=Math.hypot(dy,dz), u=dy/len, v=dz/len;
        // Local axial, dorsal and lateral offsets, in the plane of the bend.
        const at=(a,d,x,w)=>[x,y+a*u+d*v,z+a*v-d*u,w];
        g.tube([at(-4,0,0,r*.94),at(-1,.7,0,r+2.3),
                at(4,0,0,r*.91)],i<6 ? denim : frost,7);
        const spur=[0,11,14,16,19,17,13,15,18,21,24,20,16,12][i];
        g.tube([at(0,4,0,5),at(2,r+spur*.5,0,2.7),
                at(8,r+spur,0,0)],i>9 ? denim : slate,5);
        if (i>=5) {
            for (const s of [-1,1]) {
                g.tube([at(0,0,s*5,3.6),at(-1,3,s*(r+4),2.6),
                        at(-7,9,s*(r+7),0)],i%3 ? denim : blue,5);
            }
        }
    }
    // The atlas sits inside the skull even at the top of the breathing cycle.
    g.ell([0,152,2],[15,13,13],denim,8,4);
    // A slim ivory keel picks up the upward light from the water.
    g.tube([[0,80,-35,3],[0,90,-31,3.6],[0,104,-35,3.2],[0,116,-38,3],
            [0,126,-36,3],[0,136,-28,3],[0,142,-17,3.7],[0,144,-4,3]],ice,7);

    // Thorax. The top three ribs meet the sternum. Each of the lower
    // floating ribs stops a little earlier, leaving dark windows between.
    g.tube([[0,34,-3,2],[0,46,0,4.3],[0,59,1,5],[0,71,-5,6],[0,79,-14,4]],blue,8);
    for (const side of [-1,1]) {
        const p=(x,y,z,r)=>[side*x,y,z,r];
        for (let i=0;i<5;i++) {
            const [,y,z]=spine[i+2];
            const w=[28,33,37,36,31][i];
            const cut=[12,6,1,0,1][i];
            const tip=[-18,-9,-1,-3,-9][i];
            g.tube([p(3,y,z,3.5),p(w*.64,y+1,z+2,3.6),
                p(w*.94,y-3,z+10,3.2),p(w,y-9,-25,2.85),
                p(w*.84,y-14,-14,2.55),p(w*.52,y-17,tip-2,2.25),
                p(cut,y-18,tip,i<2 ? .3 : 2.3)],i<2 ? denim : i===4 ? frost : blue,6);
        }
        // Paired scapula and clavicle bridge the shoulder to the spine.
        g.tube([p(4,74,-47,5),p(17,77,-40,6.5),p(28,75,-29,6),
                p(32,70,-16,6.5),p(22,70,-9,4),p(6,71,-6,3),p(0,73,-8,4)],frost,8);
        g.tube([p(12,64,-48,3.7),p(25,70,-41,5.5),p(33,72,-29,5),
                p(34,70,-18,4)],denim,7);
        g.ell([side*33,69,-17],[8.5,8,9],blue,8,4);

        // Humerus, ulna and radius. The two shafts diverge at the elbow.
        g.tube([p(32,70,-18,6),p(37,66,-17,7.6),p(43,56,-16,5),
                p(51,47,-14,4.5),p(59,42,-9,7),p(60,41,-6,6)],frost,9);
        g.tube([p(62,44,-17,.5),p(62,42,-11,5.5),p(61,39,-5,6.4),
                p(59,32,7,3.7),p(55,25,19,3.4),p(51,21,31,5.2)],blue,8);
        g.tube([p(55,43,-6,5.4),p(52,40,0,4.6),p(48,33,11,3.6),
                p(47,27,22,3.4),p(48,22,32,5.5)],ice,8);
        g.ell([side*49,21,32],[8,5.8,7.5],frost,8,4);

        // Knuckles fan out over the bank. The short inner digit curls in
        // beside the brazier while three long talons rake down to the rock.
        for(let i=0;i<4;i++) {
            const x=[34,44,54,64][i], y=[21,24,23,20][i];
            const z=[43,50,49,45][i], reach=[10,18,19,16][i];
            const drift=[-5,0,2,5][i];
            g.tube([p(45+i*3,21,31,3.7),p((x+48)/2,y+1,z-9,3.25),
                    p(x,y+1,z,4.45)],ice,7);
            g.tube([p(x,y+1,z,4),p(x+drift*.4,y-1,z+reach*.39,4.25),
                    p(x+drift*.83,y-5,z+reach*.78,3.8),
                    p(x+drift,y-10,z+reach,2.9),p(x+drift,6,z+reach+1,1.8),
                    p(x+drift*.83,1,z+reach-1,.1)],i<2 ? ivory : pearl,7);
        }

        // Hollow pelvic arch, folded back legs and much smaller hind feet.
        g.tube([p(1,23,-38,7),p(13,28,-41,6),p(25,31,-39,6),
            p(31,26,-30,7.3),p(25,19,-24,5),p(13,16,-25,4),p(0,18,-32,4)],denim,6);
        g.tube([p(28,28,-30,7),p(33,30,-24,6),p(40,30,-15,4.1),
            p(48,28,-9,5.2),p(51,27,-6,6.7)],blue,8);
        g.tube([p(52,27,-7,5.6),p(56,21,-14,3.5),p(60,14,-24,3.4),
            p(61,9,-30,4.8),p(60,6,-16,4.3),p(60,6,-4,5.6)],denim,7);
        for(let i=0;i<3;i++) {
            const x=54+i*6;
            g.tube([p(60,7,-6,2.9),p(x,9,1,3.4),p(x,7,7,2.9),
                    p(x+i-1,1,12,0)],frost,5);
        }
    }

    // The caudal vertebrae diminish into a hook along the far side.
    const tail=[
        [0,21,-39,8],[-12,17,-55,7.5],[-28,15,-67,7],[-45,14,-70,6.5],
        [-63,13,-61,6],[-78,12,-43,5.5],[-85,11,-21,5.3],[-86,10,0,5],
        [-82,9,22,4.75],[-73,9,40,4.5],[-64,12,49,4],[-57,18,49,3.5],
        [-57,24,43,3],[-62,27,37,2.6],[-71,28,35,2],[-76,30,31,1.5],
        [-78,34,26,0]
    ];
    g.tube(tail,denim,7);
    for(let i=1;i<tail.length-1;i+=2) {
        const [x,y,z,r]=tail[i], p=tail[i-1], q=tail[i+1];
        const dx=(q[0]-p[0])*.12, dz=(q[2]-p[2])*.12;
        g.tube([[x-dx,y,z-dz,r*.9],[x,y,z,r*1.26],[x+dx,y,z+dz,r*.81]],blue,6);
        g.tube([[x,y+r*.5,z,r*.55],[x,y+r*1.38,z,r*.4],[x-dx*1.3,y+r*2.25,z-dz*1.3,0]],slate,5);
    }
}
