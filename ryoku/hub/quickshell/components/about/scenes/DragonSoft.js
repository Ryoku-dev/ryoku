.pragma library

// Pack each immutable joint once. A vertex Map is expensive in Qt's JS engine,
// so store three consecutive positions per face and keep projection buffers
// local to each card.
const geometry = {};
// Deterministic stipple and seven cel tones. Index 64 represents black
// so the dither still has room to shade it without spilling into sky (0).
const palette = new Uint32Array(384);
const grain = new Int8Array(4096);
for (let i = 0; i < palette.length; ++i) {
    const g = i - 64;
    palette[i] = g < 26 ? 0x020711 : g < 61 ? 0x0c1e33 : g < 97 ? 0x193c57
        : g < 135 ? 0x386481 : g < 176 ? 0x659bb0 : g < 219 ? 0x9dd2d9 : 0xe3efde;
}
let seed = 317;
for (let i = 0; i < grain.length; ++i) {
    seed ^= seed << 13;
    seed ^= seed >>> 17;
    seed ^= seed << 5;
    const salt = seed & 255;
    grain[i] = salt < 9 ? -51 : salt < 19 ? -26 : ((salt >> 4) - 8);
}

// Zero is sky. Warm eyes and lanterns retain the artist's original pigment.
function pigment(hex) {
    const rgb = parseInt(hex.slice(1), 16);
    const green = (rgb >> 8) & 255;
    if ((rgb >> 16) > green + 15)
        return rgb;
    return green;
}

function pack(part) {
    if (geometry[part.name])
        return geometry[part.name];
    const triangles = part.triangles;
    const vertices = new Float32Array(triangles.length * 9);
    const faces = new Uint32Array(triangles.length);
    let offset = 0;
    for (let i = 0; i < triangles.length; ++i) {
        const face = triangles[i];
        for (let j = 0; j < 3; ++j) {
            const p = face[j];
            vertices[offset++] = p[0];
            vertices[offset++] = p[1];
            vertices[offset++] = p[2];
        }
        faces[i] = pigment(face[3]);
    }
    const mesh = { vertices, faces };
    geometry[part.name] = mesh;
    return mesh;
}

function prepare(ctx, width, height, parts) {
    const joints = parts.map(part => {
        const mesh = pack(part);
        return { vertices: mesh.vertices, faces: mesh.faces, projected: new Float32Array(mesh.vertices.length) };
    });
    return { width, height, parts: joints,
             depth: new Float32Array(width * height), colors: new Uint32Array(width * height),
             previous: new Uint32Array(width * height), image: ctx.createImageData(width, height) };
}

// Apply the joint's world transform and the inverse camera rotation around
// the island. Larger depth is closer. Place samples at pixel centres.
function project(part, m, cx, cy, scale, sinY, cosY, sinE, cosE) {
    const a = m.m11, b = m.m12, c = m.m13, d = m.m14;
    const e = m.m21, f = m.m22, g = m.m23, h = m.m24 - 105;
    const i = m.m31, j = m.m32, k = m.m33, l = m.m34;
    const v = part.vertices, out = part.projected;
    for (let n = 0; n < v.length; n += 3) {
        const x = v[n], y = v[n+1], z = v[n+2];
        const wx = a*x + b*y + c*z + d;
        const wy = e*x + f*y + g*z + h;
        const wz = i*x + j*y + k*z + l;
        const forward = sinY*wx + cosY*wz;
        out[n] = cx + scale*(cosY*wx - sinY*wz);
        out[n+1] = cy - scale*(cosE*wy - sinE*forward);
        out[n+2] = sinE*wy + cosE*forward;
    }
}

// Sort vertices by y, then step across the two halves of the triangle.
// Depth varies linearly along each scanline in an orthographic projection.
function rasterize(part, frame) {
    const w = frame.width, h = frame.height, depth = frame.depth, colors = frame.colors;
    const faces = part.faces, p = part.projected;
    for (let n = 0; n < faces.length; ++n) {
        let a = n*9, b = a+3, c = a+6, tmp;
        if (p[a+1] > p[b+1]) { tmp = a; a = b; b = tmp; }
        if (p[b+1] > p[c+1]) { tmp = b; b = c; c = tmp; }
        if (p[a+1] > p[b+1]) { tmp = a; a = b; b = tmp; }
        const ax = p[a], ay = p[a+1], az = p[a+2];
        const bx = p[b], by = p[b+1], cx = p[c], cy = p[c+1];
        const top = Math.max(0, Math.ceil(ay)), bottom = Math.min(h, Math.ceil(cy));
        if (top >= bottom)
            continue;
        const slope = (cx-ax)/(cy-ay);
        const rise = (p[c+2]-az)/(cy-ay);
        const spread = bx-ax-(by-ay)*slope;
        if (Math.abs(spread) < 0.00001)
            continue;
        const dz = (p[b+2]-az-(by-ay)*rise)/spread;
        const upper = (bx-ax)/(by-ay), lower = (cx-bx)/(cy-by);
        // The projected triangle's depth derivatives give the normal
        // (-dz, dy, 1) in view space. Quantize after applying the light.
        let color = faces[n];
        if (color < 256) {
            const dy = rise - slope*dz;
            const light = .51 + (.51 - .11*dz + .41*dy) / Math.sqrt(1 + dz*dz + dy*dy);
            color = light <= 0 ? 64 : (64 + color*light) | 0;
        }
        for (let y = top; y < bottom; ++y) {
            const x1 = ax + (y-ay)*slope;
            const x2 = y < by ? ax + (y-ay)*upper : bx + (y-by)*lower;
            const start = x1 < x2 ? x1 : x2;
            const left = start <= 0 ? 0 : Math.ceil(start);
            const stop = x1 < x2 ? x2 : x1;
            const right = stop >= w ? w : Math.ceil(stop);
            let z = az + (y-ay)*rise + (left-x1)*dz;
            const end = y*w + right;
            // Qt JS needs integer indices on the hot path for typed arrays.
            for (let i = (y*w + left) | 0; i < end; ++i) {
                if (z > depth[i]) {
                    depth[i] = z;
                    colors[i] = color;
                }
                z += dz;
            }
        }
    }
}

function paint(ctx, frame, matrices, azimuth, elevation, span) {
    const yaw = azimuth * Math.PI/180, pitch = elevation * Math.PI/180;
    const w = frame.width, h = frame.height, colors = frame.colors;
    frame.depth.fill(-Infinity);
    colors.fill(0);
    for (let i = 0; i < frame.parts.length; ++i) {
        const part = frame.parts[i];
        project(part, matrices[i], (w-1)/2, (h-1)/2, w/span,
                Math.sin(yaw), Math.cos(yaw), Math.sin(pitch), Math.cos(pitch));
        rasterize(part, frame);
    }

    // Only cross the Qt pixel-array boundary for pixels that actually moved.
    const pixels = frame.image.data, previous = frame.previous;
    const depth = frame.depth;
    for (let n = 0; n < colors.length; ++n) {
        let rgb = colors[n];
        if (rgb > 0 && rgb < 384) {
            // Ink only the far side of overlaps to preserve single-pixel teeth.
            const edge = depth[n] + 8;
            if (edge < depth[n-1] || edge < depth[(n-w) | 0] ||
                    edge < depth[n+1] || edge < depth[(n+w) | 0])
                rgb = rgb > 226 ? rgb - 59 : 64;
            rgb = palette[rgb + grain[n & 4095]];
        }
        if (rgb === previous[n])
            continue;
        previous[n] = rgb;
        pixels[4*n] = (rgb >> 16) & 255;
        pixels[4*n+1] = (rgb >> 8) & 255;
        pixels[4*n+2] = rgb & 255;
        pixels[4*n+3] = rgb ? 255 : 0;
    }
    ctx.clearRect(0, 0, w, h);
    // Qt Canvas expects the source rectangle even for a full image.
    ctx.putImageData(frame.image, 0, 0, 0, 0, w, h);
}
