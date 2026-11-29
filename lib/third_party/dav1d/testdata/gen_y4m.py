import math
import random
import struct
import sys


def main():
    w, h, frames, depth = (int(a) for a in sys.argv[1:5])
    chroma, motion, out = sys.argv[5], sys.argv[6], sys.argv[7]
    ssx, ssy = {"420": (1, 1), "422": (1, 0), "444": (0, 0)}[chroma]
    tag = {"420": "420", "422": "422", "444": "444"}[chroma]
    if depth > 8:
        tag += "p%d" % depth
    elif chroma == "420":
        tag = "420jpeg"
    maxv = (1 << depth) - 1
    rnd = random.Random(1234)
    noise = [[rnd.random() for _ in range(w + 64)] for _ in range(h + 64)]
    glyphs = [[[rnd.random() < 0.4 for _ in range(6)] for _ in range(8)] for _ in range(10)]
    with open(out, "wb") as f:
        f.write(("YUV4MPEG2 W%d H%d F30:1 Ip A1:1 C%s\n" % (w, h, tag)).encode())
        for t in range(frames):
            f.write(b"FRAME\n")
            planes = []
            for pl in range(3):
                sx = ssx if pl else 0
                sy = ssy if pl else 0
                pw, ph = (w + sx) >> sx, (h + sy) >> sy
                buf = bytearray()
                for y in range(ph):
                    row = []
                    for x in range(pw):
                        v = sample(pl, (x << sx), (y << sy), t, w, h, motion, noise, glyphs)
                        row.append(max(0, min(maxv, int(v * maxv + 0.5))))
                    if depth > 8:
                        buf += struct.pack("<%dH" % pw, *row)
                    else:
                        buf += bytes(row)
                planes.append(buf)
            for p in planes:
                f.write(p)


def sample(pl, x, y, t, w, h, motion, noise, glyphs):
    dx, dy, ang, zoom = 0.0, 0.0, 0.0, 1.0
    if motion == "text":
        gx, gy = (x + 3 * t) % 8, y % 10
        g = glyphs[((x + 3 * t) // 8 + y // 10 * 7) % 10]
        ink = gx < 6 and gy < 8 and g[gy][gx]
        if pl == 0:
            return 0.15 if ink else 0.92
        return 0.3 if ink and pl == 1 else 0.5
    if motion == "pan":
        dx, dy = 1.75 * t, 0.5 * t
    elif motion == "warp":
        ang, zoom = 0.02 * t, 1.0 + 0.015 * t
        dx = 0.6 * t
    cx, cy = w / 2, h / 2
    rx, ry = x - cx, y - cy
    ca, sa = math.cos(ang), math.sin(ang)
    u = (ca * rx - sa * ry) / zoom + cx + dx
    v = (sa * rx + ca * ry) / zoom + cy + dy
    if pl == 0:
        base = 0.25 + 0.5 * (u / w) * (v / h)
    elif pl == 1:
        base = 0.5 + 0.3 * math.sin(u / 23.0)
    else:
        base = 0.5 + 0.3 * math.cos(v / 17.0)
    region = (int(u) // 32 + int(v) // 32) % 5 if u >= 0 and v >= 0 else 0
    if region == 1:
        base += 0.18 * math.sin(u * 0.45 + v * 0.2)
    elif region == 2:
        base += 0.15 * math.sin(v * 0.6 - u * 0.33)
    elif region == 3:
        n = noise[int(v) % h][int(u) % w]
        base += 0.2 * (n - 0.5)
    elif region == 4:
        gx, gy = int(u) % 8, int(v) % 10
        g = glyphs[(int(u) // 8 + int(v) // 10 * 3) % 10]
        if gx < 6 and gy < 8 and g[gy][gx]:
            base = 0.1 if pl == 0 else 0.5
        else:
            base = 0.9 if pl == 0 else 0.5
    if 40 < x - dx * 2 < 90 and 30 < y < 70:
        base = (0.8, 0.3, 0.7)[pl]
    return base


main()
