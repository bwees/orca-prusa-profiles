import math
import struct
import sys

OVERLAP = 0.01
PLATE = 4
SEGMENTS = 48


def prism(quad, axis, lo, hi):
    """quad: counterclockwise 2D points. axis: extrusion axis index."""
    n = len(quad)
    a = [place(p, axis, lo) for p in quad]
    b = [place(p, axis, hi) for p in quad]
    tris = [(a[0], a[i + 1], a[i]) for i in range(1, n - 1)]
    tris += [(b[0], b[i], b[i + 1]) for i in range(1, n - 1)]
    for i in range(n):
        j = (i + 1) % n
        tris += [(a[i], a[j], b[j]), (a[i], b[j], b[i])]
    return tris


def place(p, axis, h):
    u, v = p
    return [(h, u, v), (v, h, u), (u, v, h)][axis]


def box(x0, y0, z0, x1, y1, z1):
    return prism([(x0, y0), (x1, y0), (x1, y1), (x0, y1)], 2, z0, z1)


def holed(u0, v0, u1, v1, diameter, axis, lo, hi):
    """Rectangular block with one round hole along the axis."""
    cu, cv, r = (u0 + u1) / 2, (v0 + v1) / 2, diameter / 2
    hu, hv = (u1 - u0) / 2, (v1 - v0) / 2
    angles = {2 * math.pi * i / SEGMENTS for i in range(SEGMENTS)}
    angles |= {math.atan2(s * hv, t * hu) % (2 * math.pi) for s in (1, -1) for t in (1, -1)}
    ring = sorted(angles)
    inner = [(cu + r * math.cos(t), cv + r * math.sin(t)) for t in ring]
    outer = []
    for t in ring:
        c, s = math.cos(t), math.sin(t)
        k = min(hu / abs(c) if abs(c) > 1e-12 else 1e9, hv / abs(s) if abs(s) > 1e-12 else 1e9)
        outer.append((cu + k * c, cv + k * s))
    tris = []
    for i in range(len(ring)):
        j = (i + 1) % len(ring)
        ia, ja, oa, pa = (place(p, axis, lo) for p in (inner[i], inner[j], outer[i], outer[j]))
        ib, jb, ob, pb = (place(p, axis, hi) for p in (inner[i], inner[j], outer[i], outer[j]))
        tris += [(ia, pa, oa), (ia, ja, pa), (ib, ob, pb), (ib, pb, jb)]
        tris += [(oa, pa, pb), (oa, pb, ob), (ia, jb, ja), (ia, ib, jb)]
    return tris


def plate():
    o = OVERLAP
    t = box(0, 0, 0, 60, 16, PLATE) + box(0, 22, 0, 60, 40, PLATE)
    t += box(0, 16 - o, 0, 17 + o, 22 + o, PLATE) + box(33 - o, 16 - o, 0, 60, 22 + o, PLATE)
    for x0, x1, d in ((17, 22, 2), (22, 27, 3), (27, 33, 4)):
        t += holed(x0 - o, 16 - o, x1 + o, 22 + o, d, 2, 0, PLATE)
    return t


def tower_with_cantilever():
    o = OVERLAP
    t = box(0, 0, PLATE - o, 16, 16, 8 + o) + box(0, 0, 16 - o, 16, 16, 25)
    t += box(0, 0, 8 - o, 4 + o, 16, 16 + o) + box(12 - o, 0, 8 - o, 16, 16, 16 + o)
    t += holed(8 - o, 4 - o, 16 + o, 12 + o, 5, 1, 0, 16)
    return t + box(16 - o, 2, 18, 30, 14, 21)


def bridge():
    o = OVERLAP
    return box(0, 24, PLATE - o, 5, 38, 14 + o) + box(22, 24, PLATE - o, 27, 38, 14 + o) + box(0, 24, 14, 27, 38, 17)


def overhangs():
    t, height, z0 = [], 8, PLATE - OVERLAP
    for i, angle in enumerate((30, 45, 55, 65)):
        lean = height * math.tan(math.radians(angle))
        side = [(1, z0), (8, z0), (8 + lean, z0 + height), (1 + lean, z0 + height)]
        t += prism(side, 0, 34 + 6.5 * i, 39 + 6.5 * i)
    return t


def thin_walls():
    t, y = [], 28
    for thickness in (0.5, 0.9, 1.3, 1.8, 2.5):
        t += box(34, y, PLATE - OVERLAP, 58, y + thickness, 12)
        y += thickness + 1
    return t


def write(path, tris):
    with open(path, "wb") as f:
        f.write(b"\0" * 80 + struct.pack("<I", len(tris)))
        for a, b, c in tris:
            f.write(struct.pack("<12fH", 0, 0, 0, *a, *b, *c, 0))


def check(tris):
    volume = sum(
        (a[0] * (b[1] * c[2] - b[2] * c[1]) + a[1] * (b[2] * c[0] - b[0] * c[2]) + a[2] * (b[0] * c[1] - b[1] * c[0])) / 6
        for a, b, c in tris
    )
    edges = {}
    for t in tris:
        for i in range(3):
            e = (tuple(t[i]), tuple(t[(i + 1) % 3]))
            edges[e] = edges.get(e, 0) + 1
    return volume, sum(1 for (a, b), n in edges.items() if edges.get((b, a), 0) != n)


if __name__ == "__main__":
    parts = [plate(), tower_with_cantilever(), bridge(), overhangs(), thin_walls()]
    for p in parts:
        print("volume mm3 %.0f, open edges %d" % check(p))
    write(sys.argv[1], sum(parts, []))
