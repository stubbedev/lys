// boxDistance, roundRectDistance and edgeCoverage are render's
// BoxDistance, RoundRectDistance and EdgeCoverage, step for step in float32.
float boxDistance(vec2 p, vec4 b, vec4 rc) {
    bool left = p.x < (b.x + b.z) * 0.5;
    bool top = p.y < (b.y + b.w) * 0.5;
    precise float ex = left ? p.x - b.x : b.z - p.x;
    precise float ey = top ? p.y - b.y : b.w - p.y;
    float rad = left ? (top ? rc.x : rc.w) : (top ? rc.y : rc.z);
    precise float qx = rad - ex;
    precise float qy = rad - ey;
    precise float mx = max(qx, 0.0);
    precise float my = max(qy, 0.0);
    precise float d = sqrt(mx * mx + my * my) + min(max(qx, qy), 0.0) - rad;
    return d;
}

float roundRectDistance(vec2 p, vec4 r, float radius) {
    precise vec2 h = (r.zw - r.xy) * 0.5;
    float rad = min(radius, min(h.x, h.y));
    return boxDistance(p, r, vec4(rad));
}

float edgeCoverage(float d) {
    precise float c = clamp(0.5 - d, 0.0, 1.0);
    return c;
}
