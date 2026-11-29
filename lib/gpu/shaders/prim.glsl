// One drawn primitive: a device-pixel quad and what fills it. Colors
// are premultiplied ARGB8888 words, render.Color's encoding.
struct Prim {
    vec4 quad;
    vec4 box;
    vec4 radii;
    vec4 inner;
    vec4 iradii;
    vec4 widths;
    vec4 m0;
    vec4 m1;
    vec4 m2;
    uvec4 cols;
    uvec4 info;
};

layout(std430, set = 0, binding = 0) readonly buffer Prims {
    Prim prims[];
};

// The primitives' variable-length data: gradient stops, a position
// (float bits) and a color word each.
layout(std430, set = 0, binding = 1) readonly buffer Words {
    uint words[];
};

// The surface drawn into: its size, and the device pixel its first
// texel holds, as each bound texture's origin is too; a surface sized
// to a layer's region sits where the region does, the others at 0.
// round and radii are the rounded clip's device box and radii, the box
// empty for none.
layout(push_constant) uniform Frame {
    vec2 size;
    vec2 origin;
    vec2 texOrigin;
    vec2 tex2Origin;
    vec4 round;
    vec4 radii;
} frame;
