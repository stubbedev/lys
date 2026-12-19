layout(push_constant) uniform Draw {
    vec4 rect;
    vec4 target;
    vec4 extra[2];
    vec4 keep;
    vec4 cut;
    vec4 radii;
    vec4 merge;
    vec4 reach;
} draw;

#include "mask.glsl"

// unorm8 is set for a target of 8-bit channels (gpu/compositor.go's
// unorm8Constant). The software renderer rounds a draw's colour to bytes
// before it blends, and so does every draw here: a GPU that blends the
// unrounded colour lands a byte off it at an edge, and two edges over one
// pixel two bytes.
layout(constant_id = 8) const bool unorm8 = false;

// byteCovered is c at coverage k as the software renderer draws bytes:
// the colour's bytes scaled by the coverage's.
vec4 byteCovered(vec4 c, float k) {
    if (!unorm8) {
        return c * k;
    }
    return vec4(coverageScale(unormBytes(c), cov255(k))) / 255.0;
}

// unitCovered is c at coverage k as the software renderer draws floats:
// the scaled colour rounded to bytes once.
vec4 unitCovered(vec4 c, float k) {
    vec4 v = c * k;
    if (!unorm8) {
        return v;
    }
    return vec4(unormBytes(v)) / 255.0;
}

#ifdef COLOR
layout(set = 1, binding = 0) uniform Color {
    vec4 cp[9];
} colorBlock;
#define CP colorBlock.cp
#include "color.glsl"
#define COLORED(c) colorApply(c)
#define COVERED(c, k) unitCovered(colorApply(c), k)
#else
#define COLORED(c) (c)
#define COVERED(c, k) byteCovered(c, k)
#endif

#ifdef CUT
#ifdef COLOR
#define CUT_SET 2
#else
#define CUT_SET 1
#endif
layout(set = CUT_SET, binding = 0) uniform sampler2D cutTex;
layout(set = CUT_SET, binding = 1) uniform Cut {
    vec4 axes;
    vec4 base;
    vec4 dst;
    vec4 reach;
} cutBlock;
#ifndef SAMPLE
#define SAMPLE texture
#endif
#include "cut.glsl"
#define CUT_COVERAGE cutCoverage(cutTex, gl_FragCoord.xy, cutBlock.axes, cutBlock.base, cutBlock.dst, cutBlock.reach)
#else
#define CUT_COVERAGE 1.0
#endif
