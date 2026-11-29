import sys, zlib, struct
def readpam(p):
    b = open(p, 'rb').read()
    end = b.index(b'ENDHDR\n') + 7
    hdr = dict(l.split(' ', 1) for l in b[:end].decode().splitlines()[1:-1])
    return int(hdr['WIDTH']), int(hdr['HEIGHT']), int(hdr['MAXVAL']), b[end:]
def chunk(t, d):
    return struct.pack('>I', len(d)) + t + d + struct.pack('>I', zlib.crc32(t + d) & 0xffffffff)
w, h, maxv, px = readpam(sys.argv[1])
depth = 16 if maxv > 255 else 8
row = w * 4 * depth // 8
raw = b''.join(b'\x00' + px[y*row:(y+1)*row] for y in range(h))
png = b'\x89PNG\r\n\x1a\n' + chunk(b'IHDR', struct.pack('>IIBBBBB', w, h, depth, 6, 0, 0, 0)) + chunk(b'IDAT', zlib.compress(raw, 9)) + chunk(b'IEND', b'')
open(sys.argv[2], 'wb').write(png)
