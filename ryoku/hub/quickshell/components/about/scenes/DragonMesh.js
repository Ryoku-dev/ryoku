.pragma library

// The same immutable joints are shared by every preview and Binder opening.
const joints = {};
const geometry = {};

// A part is a collection of coloured facets in joint-local coordinates.
// Both renderers consume the same topology. Rings are parallel transported
// along the curve to keep the seams of bent horns and limbs from twisting.
function cross(a,b) {
    return [a[1]*b[2]-a[2]*b[1], a[2]*b[0]-a[0]*b[2], a[0]*b[1]-a[1]*b[0]];
}
function sub(a,b) {
    return [a[0]-b[0],a[1]-b[1],a[2]-b[2]];
}
function unit(v) {
    const l = Math.hypot(v[0],v[1],v[2]) || 1;
    return [v[0]/l,v[1]/l,v[2]/l];
}

function part(name, build) {
    if (joints[name])
        return joints[name];
    const triangles = [];
    function tri(a,b,c,color) {
        triangles.push([a,b,c,color]);
    }
    function quad(a,b,c,d,color) {
        tri(a,b,c,color);
        tri(c,d,a,color);
    }
    function bridge(previous, ring, color) {
        for (let k=0; k<ring.length; ++k) {
            const n=(k+1)%ring.length;
            quad(previous[k],previous[n],ring[n],ring[k],color);
        }
    }
    function ell(center,size,color,sides=10,rings=6) {
        let previous;
        for (let j=0;j<=rings;++j) {
            const ring = [], b = Math.PI*(j/rings-.5), f = Math.cos(b);
            for (let i=0;i<sides;++i) {
                const a=i*2*Math.PI/sides;
                const v=[center[0]+size[0]*f*Math.cos(a),center[1]+size[1]*Math.sin(b),center[2]+size[2]*f*Math.sin(a)];
                v.normal=unit([f*Math.cos(a)/size[0],Math.sin(b)/size[1],f*Math.sin(a)/size[2]]);
                ring.push(v);
            }
            if (j)
                bridge(previous,ring,color);
            previous = ring;
        }
    }
    function tube(path,color,sides=10) {
        let normal, previous;
        for (let j=0;j<path.length;++j) {
            const p=path[j], tangent=unit(sub(path[j+1] || p,path[j-1] || p));
            const ref=normal || (Math.abs(tangent[0])>.9 ? [0,1,0] : [1,0,0]);
            const bitangent=unit(cross(tangent,ref));
            normal=unit(cross(bitangent,tangent));
            const ring=[];
            for (let i=0;i<sides;++i) {
                const a=2*Math.PI*i/sides, s=Math.sin(a), co=Math.cos(a);
                const dir=[normal[0]*co+bitangent[0]*s, normal[1]*co+bitangent[1]*s, normal[2]*co+bitangent[2]*s];
                const v=[p[0]+p[3]*dir[0],p[1]+p[3]*dir[1],p[2]+p[3]*dir[2]];
                v.normal=dir;
                ring.push(v);
            }
            if (j)
                bridge(previous,ring,color);
            if ((j===0 || j===path.length-1) && p[3]>0)
                for (let i=1;i<sides-1;++i)
                    tri(ring[0],ring[i],ring[i+1],color);
            previous=ring;
        }
    }
    build({tri,quad,ell,tube});
    joints[name] = {name, triangles};
    return joints[name];
}

// Preserve smooth bone contours across the small pixel grid. Hand-built
// planes without a radial normal get a face normal at the cut instead.
function buffers(part) {
    if (geometry[part.name])
        return geometry[part.name];
    const positions=[], normals=[], colors=[], palette={};
    for (const [a,b,c,key] of part.triangles) {
        if (!palette[key]) {
            const rgb=parseInt(key.slice(1),16);
            palette[key]=Qt.vector4d((rgb>>16)/255,((rgb>>8)&255)/255,(rgb&255)/255,1);
        }
        const face=a.normal && b.normal && c.normal ? null : unit(cross(sub(b,a),sub(c,a)));
        for (const v of [a,b,c]) {
            const n=v.normal || face;
            positions.push(Qt.vector3d(v[0],v[1],v[2]));
            normals.push(Qt.vector3d(n[0],n[1],n[2]));
            colors.push(palette[key]);
        }
    }
    geometry[part.name] = {positions,normals,colors};
    return geometry[part.name];
}
