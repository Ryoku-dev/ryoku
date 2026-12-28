#version 440

// Full-screen night sky rendered on the GPU in one pass: four procedural
// drifting star layers with smooth feathered radial glow, music-band flash,
// optional accent haze, one faint constellation (up to 13 nodes / 12 lines),
// and up to 5 omni-directional shooting stars. Output is premultiplied alpha.
layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;

layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    vec2 resolution;
    vec4 paramsA;       // x: time, y: veil, z: music, w: glow
    vec4 paramsB;       // x: bloom, y: density, z: drift, w: haze (0/1)
    vec4 paramsC;       // x: cAlpha, y: nodeCount, z: lineCount, w: meteorCount
    vec4 cBox;          // x: minX, y: minY, z: maxX, w: maxY (normalized)
    vec4 starColor;     // rgb
    vec4 accentColor;   // rgb
    vec4 bandsA;        // bands 0..3
    vec4 bandsB;        // bands 4..7
    vec4 bandsC;        // bands 8..11
    vec4 bandsD;        // bands 12..15
    vec4 n0;  vec4 n1;  vec4 n2;  vec4 n3;  vec4 n4;  vec4 n5;  vec4 n6;
    vec4 n7;  vec4 n8;  vec4 n9;  vec4 n10; vec4 n11; vec4 n12;
    vec4 l0;  vec4 l1;  vec4 l2;  vec4 l3;  vec4 l4;  vec4 l5;
    vec4 l6;  vec4 l7;  vec4 l8;  vec4 l9;  vec4 l10; vec4 l11;
    vec4 m0;  vec4 m1;  vec4 m2;  vec4 m3;  vec4 m4;
    vec4 mAlphaA;       // alpha for meteors 0..3
    vec4 mAlphaB;       // x: alpha for meteor 4
} u;

float hash21(vec2 p) {
    p = fract(p * vec2(127.1, 311.7));
    p += dot(p, p + 34.23);
    return fract(p.x * p.y);
}

vec2 hash22(vec2 p) {
    vec3 a = fract(p.xyx * vec3(123.34, 456.21, 789.17));
    a += dot(a, a + 45.32);
    return fract((a.xx + a.yz) * a.zy);
}

float bandAt(int idx) {
    if (idx < 4) {
        if (idx == 0) return u.bandsA.x;
        if (idx == 1) return u.bandsA.y;
        if (idx == 2) return u.bandsA.z;
        return u.bandsA.w;
    }
    if (idx < 8) {
        if (idx == 4) return u.bandsB.x;
        if (idx == 5) return u.bandsB.y;
        if (idx == 6) return u.bandsB.z;
        return u.bandsB.w;
    }
    if (idx < 12) {
        if (idx == 8) return u.bandsC.x;
        if (idx == 9) return u.bandsC.y;
        if (idx == 10) return u.bandsC.z;
        return u.bandsC.w;
    }
    if (idx == 12) return u.bandsD.x;
    if (idx == 13) return u.bandsD.y;
    if (idx == 14) return u.bandsD.z;
    return u.bandsD.w;
}

vec4 getNode(int i) {
    if (i == 0) return u.n0;
    if (i == 1) return u.n1;
    if (i == 2) return u.n2;
    if (i == 3) return u.n3;
    if (i == 4) return u.n4;
    if (i == 5) return u.n5;
    if (i == 6) return u.n6;
    if (i == 7) return u.n7;
    if (i == 8) return u.n8;
    if (i == 9) return u.n9;
    if (i == 10) return u.n10;
    if (i == 11) return u.n11;
    return u.n12;
}

vec4 getLine(int i) {
    if (i == 0) return u.l0;
    if (i == 1) return u.l1;
    if (i == 2) return u.l2;
    if (i == 3) return u.l3;
    if (i == 4) return u.l4;
    if (i == 5) return u.l5;
    if (i == 6) return u.l6;
    if (i == 7) return u.l7;
    if (i == 8) return u.l8;
    if (i == 9) return u.l9;
    if (i == 10) return u.l10;
    return u.l11;
}

vec4 getMeteor(int i) {
    if (i == 0) return u.m0;
    if (i == 1) return u.m1;
    if (i == 2) return u.m2;
    if (i == 3) return u.m3;
    return u.m4;
}

float getMeteorAlpha(int i) {
    if (i == 0) return u.mAlphaA.x;
    if (i == 1) return u.mAlphaA.y;
    if (i == 2) return u.mAlphaA.z;
    if (i == 3) return u.mAlphaA.w;
    return u.mAlphaB.x;
}

// Segment distance plus parametric position along [a, b] (0 at a, 1 at b).
vec2 segDist(vec2 p, vec2 a, vec2 b) {
    vec2 pa = p - a;
    vec2 ba = b - a;
    float denom = max(dot(ba, ba), 1e-4);
    float h = clamp(dot(pa, ba) / denom, 0.0, 1.0);
    return vec2(length(pa - ba * h), h);
}

// One procedural star layer in pixel space. Margin inside each cell keeps
// even wide halos unclipped with a single lookup per layer (no 3x3 scan).
float starLayer(vec2 px, float cellSize, float keepProb, float layerSeed,
                vec2 driftDir, float sizeScale, float baseScale,
                float t, float drift, float veil, float music, float glow,
                float starHalo) {
    vec2 shifted = px - driftDir * (t * drift * 12.0);
    vec2 cell = floor(shifted / cellSize);
    vec2 local = shifted - cell * cellSize;

    float h0 = hash21(cell + layerSeed);
    if (h0 > keepProb)
        return 0.0;

    vec2 jitter = hash22(cell + layerSeed * 1.7 + 13.37);
    vec2 center = (vec2(0.24) + jitter * 0.52) * cellSize;
    vec2 delta = local - center;
    float d = length(delta);

    float maxHalo = cellSize * 0.22;
    if (d > maxHalo)
        return 0.0;

    float h1 = hash21(cell * 1.31 + layerSeed + 41.2);
    float h2 = hash21(cell * 2.17 + layerSeed + 79.5);
    float h3 = hash21(cell * 3.07 + layerSeed + 109.1);
    int bandIdx = int(floor(h3 * 16.0));
    if (bandIdx > 15) bandIdx = 15;
    float band = bandAt(bandIdx);

    float twRate = 0.35 + h1 * 1.35;
    float twPhase = h2 * 6.28318530718;
    float tw = 0.62 + 0.38 * sin(t * twRate + twPhase);
    float base = (0.14 + h1 * 0.34) * baseScale;
    float g = max(0.0, glow);
    float react = (music * 0.55 + band * 0.75) * g;
    float a = clamp((base * tw + react) * veil, 0.0, 1.0);
    if (a < 0.004)
        return 0.0;

    float r = (0.85 + h2 * 1.65) * sizeScale
        * (0.90 + min(1.8, react) * 0.65 + music * g * 0.14);
    float haloR = min(maxHalo, r * (starHalo > 0.01 ? (2.2 + 2.1 * starHalo) : 2.0));

    // Single smooth Gaussian-like core feathered continuously into a luminous
    // music-reactive halo: no hard disc edges and no abrupt lighter ring.
    float core = exp(-(d * d) / max(0.65, r * r * 1.45));
    float halo = starHalo > 0.01
        ? exp(-d / max(1.8, haloR * 0.36))
            * min(0.85, 0.32 + 0.42 * starHalo)
            * (1.0 - smoothstep(haloR * 0.55, haloR, d))
        : 0.0;
    float edgeFade = 1.0 - smoothstep(haloR * 0.80, haloR, d);
    float lum = clamp((core + halo * (1.0 - core * 0.45)) * edgeFade, 0.0, 1.0);
    return lum * a;
}

void main() {
    vec2 res = max(u.resolution, vec2(1.0));
    vec2 px = qt_TexCoord0 * res;
    float minWH = min(res.x, res.y);
    float t = u.paramsA.x;
    float veil = max(0.0, u.paramsA.y);
    float music = clamp(u.paramsA.z, 0.0, 1.0);
    float glow = max(0.0, u.paramsA.w);
    float bloom = clamp(u.paramsB.x, 0.0, 1.0);
    float density = clamp(u.paramsB.y, 0.2, 2.5);
    float drift = max(0.0, u.paramsB.z);
    float starHalo = bloom > 0.01 ? bloom * (0.45 + 0.55 * glow) : 0.0;

    vec3 outCol = vec3(0.0);
    float outA = 0.0;

    // Optional faint accent haze near the lower horizon.
    if (u.paramsB.w > 0.5) {
        vec2 hc = vec2(res.x * 0.5, res.y * 0.78);
        float hr = max(res.x, res.y) * 0.65;
        float hd = clamp(length(px - hc) / max(1.0, hr), 0.0, 1.0);
        float ha = (1.0 - hd) * (0.025 + music * 0.03 * glow) * veil;
        outCol += u.accentColor.rgb * ha;
        outA = max(outA, ha);
    }

    // Only scale down for tiny Stage preview tiles; keep full star & halo size
    // on short desktop sky strips (e.g. starHeight: 0.26).
    float cellScale = minWH < 140.0 ? clamp(minWH / 140.0, 0.35, 1.0) : 1.0;
    float dotScale = minWH < 140.0 ? clamp(minWH / 140.0, 0.65, 1.0) : 1.0;

    // Four drifting layers covering ~35 stars at 0.2x, ~240 at 1.0x, ~620 at 2.5x.
    float s0 = starLayer(px, 148.0 * cellScale, clamp(density * 1.0, 0.0, 1.0),
                         11.3, vec2(0.86, 0.51), dotScale * 1.08, 1.05,
                         t, drift, veil, music, glow, starHalo);
    float s1 = starLayer(px, 118.0 * cellScale, clamp(density * 0.85, 0.0, 1.0),
                         37.9, vec2(-0.71, 0.70), dotScale * 0.92, 0.95,
                         t, drift, veil, music, glow, starHalo);
    float s2 = starLayer(px, 94.0 * cellScale, clamp((density - 0.52) * 0.85, 0.0, 1.0),
                         67.1, vec2(0.45, -0.89), dotScale * 0.78, 0.82,
                         t, drift, veil, music, glow, starHalo);
    float s3 = starLayer(px, 74.0 * cellScale, clamp((density - 1.2) * 0.9, 0.0, 1.0),
                         97.7, vec2(-0.92, -0.39), dotScale * 0.66, 0.72,
                         t, drift, veil, music, glow, starHalo);
    float starA = 1.0 - (1.0 - s0) * (1.0 - s1) * (1.0 - s2) * (1.0 - s3);
    if (starA > 0.001) {
        outCol += u.starColor.rgb * starA;
        outA = 1.0 - (1.0 - outA) * (1.0 - starA);
    }

    // One faint constellation at a time; skipped entirely outside its box.
    float cAlpha = u.paramsC.x;
    if (cAlpha > 0.008) {
        vec2 uv = qt_TexCoord0;
        if (uv.x >= u.cBox.x && uv.x <= u.cBox.z && uv.y >= u.cBox.y && uv.y <= u.cBox.w) {
            int nCount = int(u.paramsC.y + 0.5);
            int lCount = int(u.paramsC.z + 0.5);
            float ca = cAlpha * (0.16 + music * 0.08 * glow) * veil;
            float lineAcc = 0.0;
            for (int i = 0; i < 12; ++i) {
                if (i >= lCount) break;
                vec4 seg = getLine(i);
                float d = segDist(px, seg.xy * res, seg.zw * res).x;
                float haloLine = exp(-d / 2.2) * min(0.22, ca * 0.38);
                float coreLine = (1.0 - smoothstep(0.35, 1.2, d)) * min(0.65, ca * 1.3);
                lineAcc = max(lineAcc, max(haloLine, coreLine));
            }
            if (lineAcc > 0.001) {
                outCol = mix(outCol, u.starColor.rgb * lineAcc + outCol * (1.0 - lineAcc), 1.0);
                outCol = clamp(outCol, 0.0, 1.0);
                outA = 1.0 - (1.0 - outA) * (1.0 - lineAcc);
            }

            float na = cAlpha * (0.30 + music * 0.08 * glow) * veil;
            for (int j = 0; j < 13; ++j) {
                if (j >= nCount) break;
                vec4 nd = getNode(j);
                vec2 np = nd.xy * res;
                float nr = max(0.8, nd.z) * dotScale;
                float d = length(px - np);
                float haloR = nr * 5.5;
                if (d > haloR) continue;

                float nh = exp(-d / max(1.0, nr * 1.9)) * min(0.55, na * 0.6)
                    * (1.0 - smoothstep(haloR * 0.55, haloR, d));
                float nc = exp(-(d * d) / max(0.4, nr * nr * 0.85)) * min(1.0, na * 1.5);
                if (nh > 0.001) {
                    outCol += u.accentColor.rgb * nh;
                    outA = 1.0 - (1.0 - outA) * (1.0 - nh);
                }
                if (nc > 0.001) {
                    outCol += u.starColor.rgb * nc;
                    outA = 1.0 - (1.0 - outA) * (1.0 - nc);
                }
                if (nd.z > 1.5) {
                    float flare = nr * 3.2;
                    vec2 df = abs(px - np);
                    float fx = (1.0 - smoothstep(0.35, 1.05, df.y)) * (1.0 - smoothstep(0.0, flare, df.x));
                    float fy = (1.0 - smoothstep(0.35, 1.05, df.x)) * (1.0 - smoothstep(0.0, flare, df.y));
                    float fa = max(fx, fy) * min(0.5, na * 0.55);
                    if (fa > 0.001) {
                        outCol += u.starColor.rgb * fa;
                        outA = 1.0 - (1.0 - outA) * (1.0 - fa);
                    }
                }
            }
        }
    }

    // Up to 5 shooting stars with tapered tails and bright heads.
    int mCount = int(u.paramsC.w + 0.5);
    if (mCount > 0) {
        for (int k = 0; k < 5; ++k) {
            if (k >= mCount) break;
            float ma = getMeteorAlpha(k);
            if (ma <= 0.004) continue;
            vec4 seg = getMeteor(k);
            vec2 head = seg.xy * res;
            vec2 tail = seg.zw * res;
            vec2 sh = segDist(px, head, tail);
            float d = sh.x;
            if (d > 6.0) continue;
            float taper = (1.0 - sh.y);
            float tailA = (1.0 - smoothstep(0.5, 1.9, d)) * taper * ma;
            float tailGlow = exp(-d / 2.2) * taper * ma * 0.35;
            float hd = length(px - head);
            float headA = exp(-(hd * hd) / 2.8) * min(1.0, ma * 1.2);
            float sa = clamp(max(max(tailA, tailGlow), headA), 0.0, 1.0);
            if (sa > 0.001) {
                outCol += u.starColor.rgb * sa;
                outA = 1.0 - (1.0 - outA) * (1.0 - sa);
            }
        }
    }

    outA = clamp(outA, 0.0, 1.0) * u.qt_Opacity;
    if (outA <= 0.002) {
        fragColor = vec4(0.0);
        return;
    }
    vec3 premul = clamp(outCol, 0.0, 1.0) * u.qt_Opacity;
    // Clamp RGB <= A for valid premultiplied alpha blending.
    premul = min(premul, vec3(outA));
    fragColor = vec4(premul, outA);
}
