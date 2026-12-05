#version 440

// The desktop spectrum: every look is one analytic pass. Levels arrive as packed
// mat4 uniforms, the palette as eight ramp stops, and each look reduces to a
// signed distance, so glow, reflection and peak caps cost instructions instead
// of an offscreen blur or six hundred rectangles.
//
// `along` runs 0..1 down the spectrum axis, `across` is px from the baseline,
// negative under it where the reflection lives. Polar looks work from `origin`.
//
// Integer maths is arithmetic only: qsb also emits a GLSL 120 translation, which
// has no bitwise operators and would compile clean then draw nothing.

layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;

layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;

    // 128 levels, 16 to a matrix. Qt fills matrix4x4 row major and GLSL indexes
    // columns, so element n reads m[n - 4*(n/4)][n/4].
    mat4 lv0; mat4 lv1; mat4 lv2; mat4 lv3;
    mat4 lv4; mat4 lv5; mat4 lv6; mat4 lv7;
    mat4 pk0; mat4 pk1; mat4 pk2; mat4 pk3;
    mat4 pk4; mat4 pk5; mat4 pk6; mat4 pk7;

    vec4 c0; vec4 c1; vec4 c2; vec4 c3;
    vec4 c4; vec4 c5; vec4 c6; vec4 c7;

    vec2 res;
    vec2 origin;

    float style;     // 0 bars 1 split 2 dots 3 segments 4 wave 5 ribbon
                     // 6 curtain 7 line 8 helix 9 sparks 10 frame
                     // 11 radial 12 orb 13 spiral 14 petals
    float posMode;   // 0 bottom 1 top 2 center 3 left 4 right
    float bands;
    float maxLen;
    float minLen;
    float thickness;
    float shapeW;    // width of one band's shape, px
    float capR;
    float segN;
    float segGap;
    float gapPx;
    float glowAmt;
    float glowPx;
    float reflectPx;
    float pad;       // bloom room around the box, px
    float peakOn;
    float r0;
    float rMax;
    float spinRad;
    float energy;
    float fade;
    float aa;
    float phase;
};

const float TAU = 6.28318530718;
const float PI = 3.14159265359;

float lvAt(int i) {
    int m = i / 16;
    int j = i - 16 * m;
    int r = j / 4;
    int c = j - 4 * r;
    if (m == 0) return lv0[c][r];
    if (m == 1) return lv1[c][r];
    if (m == 2) return lv2[c][r];
    if (m == 3) return lv3[c][r];
    if (m == 4) return lv4[c][r];
    if (m == 5) return lv5[c][r];
    if (m == 6) return lv6[c][r];
    return lv7[c][r];
}

float pkAt(int i) {
    int m = i / 16;
    int j = i - 16 * m;
    int r = j / 4;
    int c = j - 4 * r;
    if (m == 0) return pk0[c][r];
    if (m == 1) return pk1[c][r];
    if (m == 2) return pk2[c][r];
    if (m == 3) return pk3[c][r];
    if (m == 4) return pk4[c][r];
    if (m == 5) return pk5[c][r];
    if (m == 6) return pk6[c][r];
    return pk7[c][r];
}

int bandAt(float t) {
    return int(clamp(floor(t * bands), 0.0, bands - 1.0));
}

// Catmull-Rom, so the smooth looks read as one curve rather than a fan of steps.
float lvSmooth(float t) {
    float x = clamp(t, 0.0, 1.0) * (bands - 1.0);
    float i1 = floor(x);
    float f = x - i1;
    float p0 = lvAt(int(max(i1 - 1.0, 0.0)));
    float p1 = lvAt(int(i1));
    float p2 = lvAt(int(min(i1 + 1.0, bands - 1.0)));
    float p3 = lvAt(int(min(i1 + 2.0, bands - 1.0)));
    float f2 = f * f;
    float f3 = f2 * f;
    return max(0.0, 0.5 * ((2.0 * p1) + (-p0 + p2) * f
        + (2.0 * p0 - 5.0 * p1 + 4.0 * p2 - p3) * f2
        + (-p0 + 3.0 * p1 - 3.0 * p2 + p3) * f3));
}

vec3 rampAt(float t) {
    float x = clamp(t, 0.0, 0.99999) * 7.0;
    float i = floor(x);
    float f = x - i;
    vec3 a = i < 0.5 ? c0.rgb : (i < 1.5 ? c1.rgb : (i < 2.5 ? c2.rgb : (i < 3.5 ? c3.rgb
           : (i < 4.5 ? c4.rgb : (i < 5.5 ? c5.rgb : (i < 6.5 ? c6.rgb : c7.rgb))))));
    vec3 b = i < 0.5 ? c1.rgb : (i < 1.5 ? c2.rgb : (i < 2.5 ? c3.rgb : (i < 3.5 ? c4.rgb
           : (i < 4.5 ? c5.rgb : (i < 5.5 ? c6.rgb : c7.rgb)))));
    return mix(a, b, f);
}

float roundBox(vec2 p, vec2 b, float r) {
    r = min(r, min(b.x, b.y));
    vec2 q = abs(p) - b + r;
    return min(max(q.x, q.y), 0.0) + length(max(q, 0.0)) - r;
}

float segDist(vec2 p, vec2 a, vec2 b) {
    vec2 pa = p - a;
    vec2 ba = b - a;
    float h = clamp(dot(pa, ba) / max(dot(ba, ba), 1e-4), 0.0, 1.0);
    return length(pa - ba * h);
}

// The scope keeps its trace in the level slots, centred on 0.5.
float scopeAt(float t) {
    return (lvSmooth(t) - 0.5) * 2.0;
}

float hash12(vec2 p) {
    return fract(sin(dot(p, vec2(12.9898, 78.233))) * 43758.5453);
}

void main() {
    vec2 px = qt_TexCoord0 * res;
    int st = int(style + 0.5);
    int pm = int(posMode + 0.5);

    float along;
    float across;
    float axisLen;
    // The pass is the look's box plus `pad` on every side for the bloom to fall
    // off in, so the geometry works in box-local pixels.
    vec2 cpx = px - vec2(pad);
    float cw = max(1.0, res.x - 2.0 * pad);
    float ch = max(1.0, res.y - 2.0 * pad);
    if (pm == 3) {
        along = cpx.y / ch;
        across = cpx.x;
        axisLen = ch;
    } else if (pm == 4) {
        along = cpx.y / ch;
        across = cw - cpx.x;
        axisLen = ch;
    } else if (pm == 1) {
        along = cpx.x / cw;
        across = cpx.y;
        axisLen = cw;
    } else {
        along = cpx.x / cw;
        across = ch - reflectPx - cpx.y;
        axisLen = cw;
    }

    bool polar = st >= 11;
    bool frame = st == 10;
    bool centred = (pm == 2 && st != 6) || st == 1;
    float signedAcross = polar ? 0.0
        : ((pm == 3 || pm == 4) ? cpx.x - cw * 0.5 : ch * 0.5 - cpx.y);
    if (pm == 4) signedAcross = -signedAcross;
    if (centred) across = abs(signedAcross);

    float mirrorFade = 1.0;
    if (!polar && !frame && !centred && across < 0.0) {
        if (reflectPx <= 0.0) {
            fragColor = vec4(0.0);
            return;
        }
        across = -across;
        mirrorFade = 0.42 * max(0.0, 1.0 - across / reflectPx);
    }

    float slot = axisLen / max(bands, 1.0);
    float barW = max(1.5, slot * thickness);
    float alongPx = along * axisLen;

    float sd = 1e9;
    float extraA = 0.0;   // accents: crests, stems, caps, rings
    float tRamp = along;
    float lift = 0.0;     // 0 at the root of the shape, 1 at its tip
    float hot = 0.0;      // how hard this band is hitting, for the tip highlight
    float fillA = 1.0;    // how solid the body reads; a rimmed look wants less

    if (st == 0 || st == 1) {
        int i = bandAt(along);
        float lvv = lvAt(i);
        float len = max(minLen, maxLen * lvv);
        float ci = (float(i) + 0.5) * slot;
        tRamp = float(i) / max(bands - 1.0, 1.0);
        hot = lvv;
        if (st == 1) {
            float arm = max(minLen, len * 0.5);
            float base = gapPx * 0.5;
            sd = roundBox(vec2(alongPx - ci, across - (base + arm * 0.5)),
                          vec2(barW * 0.5, arm * 0.5), capR);
            lift = clamp((across - base) / max(arm, 1.0), 0.0, 1.0);
        } else {
            sd = roundBox(vec2(alongPx - ci, across - len * 0.5),
                          vec2(barW * 0.5, len * 0.5), capR);
            lift = clamp(across / max(len, 1.0), 0.0, 1.0);
        }
        if (peakOn > 0.5) {
            float ph = maxLen * pkAt(i);
            float capH = max(2.0, min(capR * 1.1, barW * 0.34));
            float sdp = roundBox(vec2(alongPx - ci, across - (ph + capH * 1.6)),
                                 vec2(barW * 0.46, capH * 0.5), capH * 0.5);
            extraA += (1.0 - smoothstep(-aa, aa, sdp)) * 0.85;
        }
    } else if (st == 2) {
        // a disc on the band's tip over a hairline stem, so it still reads as a
        // spectrum and not as scattered pills.
        int i = bandAt(along);
        float lvv = lvAt(i);
        float len = max(minLen, maxLen * lvv);
        float ci = (float(i) + 0.5) * slot;
        float rad = max(1.2, barW * (0.30 + 0.28 * lvv));
        tRamp = float(i) / max(bands - 1.0, 1.0);
        hot = lvv;
        sd = length(vec2(alongPx - ci, across - len)) - rad;
        lift = 1.0;
        float stem = roundBox(vec2(alongPx - ci, across - len * 0.5),
                              vec2(max(0.6, barW * 0.07), len * 0.5), 0.0);
        extraA += (1.0 - smoothstep(-aa, aa, stem)) * 0.16;
    } else if (st == 3) {
        int i = bandAt(along);
        float lvv = lvAt(i);
        float len = max(minLen, maxLen * lvv);
        float ci = (float(i) + 0.5) * slot;
        float pitch = maxLen / max(segN, 1.0);
        float lit = ceil(len / max(pitch, 1.0));
        float cell = floor(across / max(pitch, 1.0));
        tRamp = float(i) / max(bands - 1.0, 1.0);
        if (cell >= 0.0 && cell < lit) {
            float ch = max(1.5, pitch - segGap);
            sd = roundBox(vec2(alongPx - ci, across - (cell + 0.5) * pitch),
                          vec2(barW * 0.5, ch * 0.5), min(capR, ch * 0.4));
            lift = lit > 1.0 ? cell / (lit - 1.0) : 1.0;
            // the topmost cell is the leading edge of the meter and runs hot.
            hot = lvv * (cell >= lit - 1.0 ? 1.0 : 0.25);
        }
        if (peakOn > 0.5) {
            float ph = maxLen * pkAt(i);
            float capH = max(2.0, pitch * 0.20);
            float sdp = roundBox(vec2(alongPx - ci, across - (ph + capH * 1.5)),
                                 vec2(barW * 0.46, capH * 0.5), capH * 0.5);
            extraA += (1.0 - smoothstep(-aa, aa, sdp)) * 0.85;
        }
    } else if (st == 4 || st == 6) {
        // wave fills up to the curve; curtain hangs from the baseline down to
        // it, so it reads as light spilling out from under the bar above.
        float lvv = lvSmooth(along);
        float h = max(minLen, maxLen * lvv);
        if (centred) h = max(minLen, h * 0.5);
        sd = across - h;
        hot = lvv;
        lift = st == 4 ? clamp(across / max(h, 1.0), 0.0, 1.0)
                       : 1.0 - clamp(across / max(h, 1.0), 0.0, 1.0);
        // a lit crest on the moving edge, and for the curtain a hairline sealing
        // it to the edge it hangs from.
        extraA += exp(-abs(sd) / max(1.5, aa * 2.5)) * 0.55;
        if (st == 6)
            extraA += (1.0 - smoothstep(-aa, aa, across - max(1.0, aa * 1.4))) * 0.5;
    } else if (st == 5) {
        // three translucent bands of light at different depths: an aurora, not
        // three stacked fills, so the wallpaper still shows between them.
        // Small phase offsets: shifting a layer far along the spectrum makes the
        // three disagree and spike, instead of drifting past each other.
        float a = 0.0;
        float front = maxLen * lvSmooth(along);
        for (int k = 0; k < 3; k++) {
            float h = maxLen * (1.0 - float(k) * 0.24) * lvSmooth(along + float(k) * 0.03);
            if (centred) h = h * 0.5;
            float bandW = max(1.5, maxLen * (0.055 - 0.010 * float(k)));
            a += (1.0 - smoothstep(-aa * 1.5, bandW * 1.1, max(abs(across - h) - bandW, 0.0)))
                 * (0.50 - 0.12 * float(k));
        }
        if (centred) front = front * 0.5;
        sd = abs(across - front) - max(1.5, maxLen * 0.055);
        extraA += a;
        hot = lvSmooth(along);
        lift = clamp(across / max(front, 1.0), 0.0, 1.0);
    } else if (st == 7) {
        // the scope: the live waveform, windowed at the ends so it melts into
        // the wallpaper instead of stopping dead.
        float amp = maxLen * 0.5;
        float base = centred ? 0.0 : amp * 1.05;
        float win = pow(sin(PI * clamp(along, 0.0, 1.0)), 0.45);
        float dt = 1.0 / max(axisLen * 0.25, 8.0);
        float y0 = base + scopeAt(along - dt) * amp * win;
        float y1 = base + scopeAt(along) * amp * win;
        float y2 = base + scopeAt(along + dt) * amp * win;
        float w = max(1.5, maxLen * 0.013);
        vec2 p = vec2(alongPx, centred ? signedAcross : across);
        sd = min(segDist(p, vec2(alongPx - dt * axisLen, y0), vec2(alongPx, y1)),
                 segDist(p, vec2(alongPx, y1), vec2(alongPx + dt * axisLen, y2))) - w;
        lift = 1.0;
        hot = abs(scopeAt(along));
        float bl = abs(p.y - base) - max(0.6, aa * 0.7);
        extraA += (1.0 - smoothstep(-aa, aa, bl)) * 0.16 * energy;
    } else if (st == 8) {
        // dual helix: two intertwined phase-shifted strands with beat-lit rungs
        float yMid = centred ? 0.0 : maxLen * 0.5;
        vec2 p = vec2(alongPx, centred ? signedAcross : across);
        float cycles = 2.5;
        float phShift = phase * 1.6;
        float dt = 1.0 / max(axisLen * 0.25, 16.0);
        float l0 = lvSmooth(along - dt);
        float l1 = lvSmooth(along);
        float l2 = lvSmooth(along + dt);
        float a0 = max(minLen * 0.6, maxLen * 0.44 * (0.20 + 0.80 * l0));
        float a1 = max(minLen * 0.6, maxLen * 0.44 * (0.20 + 0.80 * l1));
        float a2 = max(minLen * 0.6, maxLen * 0.44 * (0.20 + 0.80 * l2));
        float t0 = (along - dt) * TAU * cycles + phShift;
        float t1 = along * TAU * cycles + phShift;
        float t2 = (along + dt) * TAU * cycles + phShift;
        float wStrand = max(1.4, maxLen * (0.012 + 0.022 * thickness));
        float x0 = (along - dt) * axisLen;
        float x2 = (along + dt) * axisLen;
        float dA = min(segDist(p, vec2(x0, yMid + a0 * sin(t0)), vec2(alongPx, yMid + a1 * sin(t1))),
                       segDist(p, vec2(alongPx, yMid + a1 * sin(t1)), vec2(x2, yMid + a2 * sin(t2)))) - wStrand;
        float dB = min(segDist(p, vec2(x0, yMid - a0 * sin(t0)), vec2(alongPx, yMid - a1 * sin(t1))),
                       segDist(p, vec2(alongPx, yMid - a1 * sin(t1)), vec2(x2, yMid - a2 * sin(t2)))) - wStrand;
        float rungs = clamp(floor(bands * 0.5), 8.0, 64.0);
        float ri = clamp(floor(along * rungs), 0.0, rungs - 1.0);
        float xr = (ri + 0.5) / rungs;
        float lvR = lvAt(bandAt(xr));
        float ampR = max(minLen * 0.6, maxLen * 0.44 * (0.20 + 0.80 * lvR));
        float thR = xr * TAU * cycles + phShift;
        float yRA = yMid + ampR * sin(thR);
        float yRB = yMid - ampR * sin(thR);
        float rungW = max(0.9, wStrand * 0.62);
        float dRung = segDist(p, vec2(xr * axisLen, yRA), vec2(xr * axisLen, yRB)) - rungW;
        extraA += (1.0 - smoothstep(-aa, aa, dRung)) * (0.24 + 0.52 * lvR);
        if (capR > wStrand * 0.8) {
            float nodeR = wStrand * 1.35;
            float dNodes = min(length(p - vec2(xr * axisLen, yRA)), length(p - vec2(xr * axisLen, yRB))) - nodeR;
            extraA += (1.0 - smoothstep(-aa, aa, dNodes)) * (0.35 + 0.45 * lvR);
        }
        float frontA = cos(t1);
        sd = min(dA, dB);
        fillA = (dA < dB) ? (0.76 + 0.24 * frontA) : (0.76 - 0.24 * frontA);
        lift = clamp(abs(p.y - yMid) / max(a1, 1.0), 0.0, 1.0);
        hot = l1;
    } else if (st == 9) {
        // sparks: rising embers drifting toward a glowing peak spark per band
        int i = bandAt(along);
        float lvv = lvAt(i);
        float pkv = max(lvv, pkAt(i));
        // across is a distance from the middle when centred, so only half the
        // box is available in that direction.
        float room = centred ? maxLen * 0.5 : maxLen;
        float len = max(minLen, room * lvv);
        float peakY = max(len, room * pkv);
        float ci = (float(i) + 0.5) * slot;
        float dx = alongPx - ci;
        tRamp = float(i) / max(bands - 1.0, 1.0);
        hot = pkv;
        float rPeak = max(1.6, barW * (0.28 + 0.24 * pkv));
        bool roundSpark = capR > barW * 0.25;
        sd = roundSpark
            ? (length(vec2(dx, across - peakY)) - rPeak)
            : ((abs(dx) + abs(across - peakY)) * 0.7071 - rPeak);
        lift = 1.0;
        float wakeW = max(1.0, barW * 0.22);
        float inSpan = smoothstep(0.0, max(2.0, minLen), across)
                     * (1.0 - smoothstep(peakY - 2.0, peakY + 1.0, across));
        extraA += exp(-abs(dx) / wakeW) * inSpan
                * clamp(across / max(peakY, 1.0), 0.0, 1.0) * (0.14 + 0.28 * pkv);
        for (int k = 0; k < 4; k++) {
            float h1 = hash12(vec2(float(i) + 1.0, float(k) + 0.5));
            float h2 = hash12(vec2(float(i) * 3.1, float(k) * 7.3 + 2.1));
            float life = fract(phase * (0.55 + 0.45 * h1) + h2);
            float ey = mix(minLen * 0.5, max(peakY, len + 2.0), life);
            float ex = ci + (h1 - 0.5) * barW * 0.75 * sin(life * PI + h2 * TAU);
            float er = max(1.0, rPeak * (0.58 - 0.30 * life) * (0.4 + 0.6 * lvv));
            float de = roundSpark
                ? (length(vec2(alongPx - ex, across - ey)) - er)
                : ((abs(alongPx - ex) + abs(across - ey)) * 0.7071 - er);
            float fadeLife = sin(PI * life) * (0.35 + 0.65 * max(lvv, pkv));
            extraA += (1.0 - smoothstep(-aa, aa, de)) * fadeLife * 0.85;
            if (glowAmt > 0.0)
                extraA += exp(-max(de, 0.0) / max(glowPx * 0.4, 1.0)) * 0.20 * glowAmt * fadeLife;
        }
    } else if (st == 10) {
        // the frame: a full ring of bars around the whole screen's edge, packed
        // with a small gap and each grown inward to its own height, so it reads
        // as a bar spectrum wrapped around the display.
        float dL = cpx.x;
        float dR = cw - cpx.x;
        float dT = cpx.y;
        float dB = ch - cpx.y;
        float perim = 2.0 * (cw + ch);
        float ed;   // inward distance from the nearest edge
        float s;    // arc length clockwise from the top-left corner
        float mE = min(min(dL, dR), min(dT, dB));
        if (mE == dT)      { ed = dT; s = cpx.x; }
        else if (mE == dR) { ed = dR; s = cw + cpx.y; }
        else if (mE == dB) { ed = dB; s = cw + ch + (cw - cpx.x); }
        else               { ed = dL; s = 2.0 * cw + ch + (ch - cpx.y); }
        float al = s / perim;
        // Many bars, packed: each samples the smoothed spectrum at its own spot,
        // so the ring fills with bars of uneven height rather than sparse ticks.
        float ticks = max(bands, 1.0) * 3.0;
        float slotP = perim / ticks;
        float ti = floor(s / slotP);
        float ci = (ti + 0.5) * slotP;
        float tAl = (ti + 0.5) / ticks;
        float lvv = lvSmooth(tAl);
        float len = max(minLen, maxLen * lvv);
        float barWp = max(1.5, slotP * thickness);
        tRamp = tAl;
        hot = lvv;
        sd = roundBox(vec2(s - ci, ed - len * 0.5), vec2(barWp * 0.5, len * 0.5), capR);
        lift = clamp(ed / max(len, 1.0), 0.0, 1.0);
        if (peakOn > 0.5) {
            float ph = maxLen * pkAt(bandAt(tAl));
            float capH = max(2.0, min(capR * 1.1, barWp * 0.34));
            float sdp = roundBox(vec2(s - ci, ed - (ph + capH * 1.6)),
                                 vec2(barWp * 0.46, capH * 0.5), capH * 0.5);
            extraA += (1.0 - smoothstep(-aa, aa, sdp)) * 0.85;
        }
    } else if (st == 11) {
        vec2 q = px - origin;
        float d = length(q);
        float a01 = fract((atan(q.y, q.x) + spinRad + PI * 0.5) / TAU + 1.0);
        int i = bandAt(a01);
        float lvv = lvAt(i);
        float len = max(minLen, rMax * lvv);
        float ac = (float(i) + 0.5) / max(bands, 1.0);
        float off = (a01 - ac) - floor((a01 - ac) + 0.5);
        tRamp = a01;
        hot = lvv;
        // the angular offset becomes an arc length at this radius, so a bar
        // keeps its width whatever the ring size.
        sd = roundBox(vec2(off * TAU * max(d, 1.0), d - (r0 + len * 0.5)),
                      vec2(max(1.0, shapeW * 0.5), len * 0.5), capR);
        lift = clamp((d - r0) / max(len, 1.0), 0.0, 1.0);
        // the ring the bars stand on, breathing with the bass so the centre is
        // never a dead hole.
        float ringW = max(1.2, shapeW * 0.22);
        float ring = abs(d - r0 * (1.0 + 0.08 * energy)) - ringW;
        extraA += (1.0 - smoothstep(-aa, aa, ring)) * 0.45;
    } else if (st == 12) {
        vec2 q = px - origin;
        float d = length(q);
        float a01 = fract((atan(q.y, q.x) + spinRad + PI * 0.5) / TAU + 1.0);
        // folded around the vertical axis so both seams meet, and averaged over
        // five angles: a bass-heavy spectrum wrapped raw reads as a flower.
        float fold = a01 < 0.5 ? a01 * 2.0 : (1.0 - a01) * 2.0;
        float w = 2.0 / max(bands, 8.0);
        float lvl = (lvSmooth(fold - w) + lvSmooth(fold - w * 0.5) + lvSmooth(fold)
                   + lvSmooth(fold + w * 0.5) + lvSmooth(fold + w)) * 0.2;
        float rr = r0 + rMax * lvl;
        // A glass sphere, not a disc of colour: the body is barely there, the
        // wobbling rim carries the shape, and two ripples inside give it depth so
        // the wallpaper reads through the middle.
        sd = d - rr;
        lift = clamp(d / max(rr, 1.0), 0.0, 1.0);
        hot = lvl;
        fillA = 0.05 + 0.25 * lift;
        tRamp = 0.28 + 0.50 * lift;
        float rim = abs(sd) - max(1.3, aa * 1.5);
        extraA += (1.0 - smoothstep(-aa, aa, rim)) * 0.95;
        extraA += exp(-max(abs(sd), 0.0) / max(rMax * 0.22, 2.0)) * 0.22;
        for (int rg = 1; rg < 3; rg++) {
            float rr2 = rr * (0.34 + 0.24 * float(rg)) * (1.0 + 0.06 * energy);
            float ripple = abs(d - rr2) - max(1.0, aa);
            extraA += (1.0 - smoothstep(-aa, aa, ripple)) * (0.30 - 0.08 * float(rg));
        }
        extraA += exp(-d / max(r0 * 0.30, 2.0)) * (0.10 + 0.25 * energy);
    } else if (st == 13) {
        vec2 q = px - origin;
        float d = length(q);
        float a01 = fract((atan(q.y, q.x) + spinRad + PI * 0.5) / TAU + 1.0);
        float turns = 1.5;
        float k = rMax / (turns * TAU);
        float best = 1e9;
        float bestT = 0.0;
        float bestL = 0.0;
        for (int n = 0; n < 2; n++) {
            float th = (a01 + float(n)) * TAU;
            if (th <= turns * TAU) {
                float t = th / (turns * TAU);
                float lvv = lvAt(bandAt(t));
                // the arm tapers in at both ends, so it reads as drawn rather
                // than cut off.
                float taper = smoothstep(0.0, 0.10, t) * (1.0 - smoothstep(0.90, 1.0, t));
                float w = max(1.5, rMax * 0.13 * (0.35 + 0.65 * lvv) * max(taper, 0.06));
                float dd = abs(d - (r0 + k * th)) - w * 0.5;
                if (dd < best) {
                    best = dd;
                    bestT = t;
                    bestL = lvv;
                }
            }
        }
        sd = best;
        tRamp = bestT;
        hot = bestL;
        lift = clamp((d - r0) / max(rMax, 1.0), 0.0, 1.0);
    } else {
        // starburst / petals: two alternating symmetric petal layers around a pulsing core
        vec2 q = px - origin;
        float d = length(q);
        float a01 = fract((atan(q.y, q.x) + spinRad + PI * 0.5) / TAU + 1.0);
        // Two alternating rings, so each ring carries half the chosen count:
        // the control value is the total petals the flower shows.
        float P = clamp(floor(bands * 0.5), 1.0, 64.0);
        bool roundedPetals = capR > shapeW * 0.25;

        float cell1 = a01 * P;
        float pi1 = floor(cell1);
        float pf1 = (fract(cell1) - 0.5) * 2.0;
        float ac1 = (pi1 + 0.5) / P;
        float lv1 = lvSmooth(ac1);
        float pLen1 = max(minLen * 2.0, rMax * (0.28 + 0.72 * lv1));
        float t1 = clamp((d - r0) / max(pLen1, 1.0), 0.0, 1.0);
        float prof1 = roundedPetals
            ? pow(max(0.0, sin(PI * t1)), 0.65) * (0.55 + 0.42 * thickness)
            : (1.0 - t1) * (0.45 + 0.45 * thickness);
        float halfArc1 = 0.5 * TAU * max(d, r0) / P;
        float arcOff1 = abs(pf1) * halfArc1;
        float sdOuter = (d < r0) ? (r0 - d)
            : ((d > r0 + pLen1) ? length(vec2(arcOff1, d - (r0 + pLen1)))
                                : max(arcOff1 - prof1 * halfArc1, d - (r0 + pLen1)));

        float rBase2 = r0 * 0.85;
        float cell2 = fract(a01 + 0.5 / P) * P;
        float pi2 = floor(cell2);
        float pf2 = (fract(cell2) - 0.5) * 2.0;
        float ac2 = fract((pi2 + 0.5) / P);
        float lv2 = lvSmooth(ac2);
        float pLen2 = max(minLen * 1.5, rMax * 0.64 * (0.24 + 0.76 * lv2));
        float t2 = clamp((d - rBase2) / max(pLen2, 1.0), 0.0, 1.0);
        float prof2 = roundedPetals
            ? pow(max(0.0, sin(PI * t2)), 0.65) * (0.48 + 0.38 * thickness)
            : (1.0 - t2) * (0.40 + 0.38 * thickness);
        float halfArc2 = 0.5 * TAU * max(d, rBase2) / P;
        float arcOff2 = abs(pf2) * halfArc2;
        float sdInner = (d < rBase2) ? (rBase2 - d)
            : ((d > rBase2 + pLen2) ? length(vec2(arcOff2, d - (rBase2 + pLen2)))
                                    : max(arcOff2 - prof2 * halfArc2, d - (rBase2 + pLen2)));

        sd = min(sdOuter, sdInner);
        tRamp = a01;
        hot = max(lv1, lv2);
        lift = clamp((d - rBase2) / max(rMax, 1.0), 0.0, 1.0);
        fillA = 0.32 + 0.30 * hot;
        float rimOuter = abs(sdOuter) - max(1.1, aa * 1.3);
        float rimInner = abs(sdInner) - max(0.9, aa * 1.1);
        extraA += (1.0 - smoothstep(-aa, aa, rimOuter)) * 0.82;
        extraA += (1.0 - smoothstep(-aa, aa, rimInner)) * 0.48;
        float ring = abs(d - rBase2 * (1.0 + 0.08 * energy)) - max(1.1, aa * 1.2);
        extraA += (1.0 - smoothstep(-aa, aa, ring)) * 0.55;
        extraA += exp(-d / max(r0 * 0.32, 2.0)) * (0.14 + 0.30 * energy);
    }

    float body = 1.0 - smoothstep(-aa, aa, sd);
    // Roots read as light rather than paint: the shape fades toward where it
    // grows from, and only the tip carries full weight.
    float cover = clamp(body * fillA * mix(0.66, 1.0, lift) + extraA, 0.0, 1.0);

    // Two-term bloom outside the shape: a tight bright core and a wide soft
    // skirt. It must not reach inside, or a filled look (the orb, the wave)
    // takes a flat wash of light across its whole body and turns milky.
    float g = max(sd, 0.0);
    float halo = glowAmt > 0.0
        ? (exp(-g / max(glowPx * 0.5, 0.8)) * 0.42 + exp(-g / max(glowPx * 3.0, 3.0)) * 0.16)
          * glowAmt * (0.35 + 0.65 * energy) * (1.0 - body)
        : 0.0;

    float a = clamp(cover + halo, 0.0, 1.0) * fade * mirrorFade * qt_Opacity;
    // Edge looks melt into the wallpaper at both ends instead of being cut off;
    // the frame wraps, so it has no ends to fade.
    if (!polar && !frame)
        a *= smoothstep(0.0, 0.035, along) * (1.0 - smoothstep(0.965, 1.0, along));
    if (a <= 0.002) {
        fragColor = vec4(0.0);
        return;
    }

    vec3 col = rampAt(tRamp);
    // A loud band's tip runs hot, which is what makes a spectrum look lit. Kept
    // gentle: a hard push to white drains the accent the rest of the shell uses.
    col = mix(col, min(col * 1.22 + 0.10, vec3(1.0)),
              smoothstep(0.62, 1.0, lift) * clamp(hot, 0.0, 1.0) * 0.55);
    if (mirrorFade < 1.0) col *= 0.85;
    if (st == 1 && signedAcross < 0.0) col *= 0.62;
    // A touch of noise keeps the wide soft skirts from banding.
    a = clamp(a + (hash12(px) - 0.5) * 0.006, 0.0, 1.0);
    fragColor = vec4(col * a, a);
}
