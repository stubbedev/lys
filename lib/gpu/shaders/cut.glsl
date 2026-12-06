float cutCoverage(CUT_SAMPLER t, vec2 p, vec4 axes, vec4 base, vec4 dst, vec4 reach) {
    if (any(lessThan(p, dst.xy)) || any(greaterThanEqual(p, dst.zw))) {
        return 0.0;
    }
    vec2 uv = clamp(base.xy + p.x * axes.xy + p.y * axes.zw, reach.xy, reach.zw);
    return max(SAMPLE(t, uv).a, base.w) > base.z ? 1.0 : 0.0;
}
