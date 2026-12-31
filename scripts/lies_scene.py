"""
The B-25s behind /lies, in 3D, for lies_art.py to paint.

The plane is a mesh made by stretching a skin over cross sections, the way a real
one's drawn up, and it's lit by a small ray tracer. Numba compiles it, which takes
most of a minute the first time.

A plane's own axes, in meters: x toward its left wing, y up, and z forward, with the
front of the wing where it meets the fuselage at z = 0.
"""

import math

import numpy as np
from numba import njit, prange

# What a surface is made of.
SKIN, WING, FIN, GLASS_NOSE, CANOPY, TURRET, COWL, ENGINE, BLACK, TAIL_GLASS = range(10)

NOSE = 5.15          # where the tip of the nose is
PROP_AT = (2.92, -.02, 2.32)
PROP_RADIUS = 1.92

ISLAND = (2.75, 13.5)  # to the right, and ahead, in kilometers


def ring(half_width, low, high, power, n):
    """A cross section between a circle (2) and a box (larger)."""
    t = np.linspace(0, 2 * np.pi, n, endpoint=False)
    c, s = np.cos(t), np.sin(t)
    return (half_width * np.sign(c) * np.abs(c)**(2 / power),
            (low + high) / 2 + (high - low) / 2 * np.sign(s) * np.abs(s)**(2 / power))


def smooth(stations, count):
    """More stations between the ones given, on a curve that doesn't overshoot."""
    stations = np.array(stations, float)
    at = stations[:, 0]
    # Keep the given ones, so that nothing's shaved off.
    new = np.unique(np.concatenate([at, np.linspace(at.min(), at.max(), count)]))
    order = np.argsort(at)
    from scipy.interpolate import PchipInterpolator
    return np.column_stack([new, *(PchipInterpolator(at[order], stations[order, i])(new) for i in range(1, stations.shape[1]))])


class Mesh:
    def __init__(self):
        self.points, self.normals, self.faces, self.kinds = [], [], [], []
        self.count = 0

    def skin(self, rings, kind, caps=True):
        """Stretches a skin over rings of points, shaped (stations, around, 3)."""
        rings = np.asarray(rings, float)
        m, n = rings.shape[:2]
        points = rings.reshape(-1, 3)
        i, j = np.meshgrid(np.arange(m - 1), np.arange(n), indexing="ij")
        a, b = (i * n + j).ravel(), (i * n + (j + 1) % n).ravel()
        c, d = a + n, b + n
        faces = np.concatenate([np.column_stack([a, b, c]), np.column_stack([b, d, c])])
        if caps:
            for row in (0, m - 1):
                points = np.vstack([points, rings[row].mean(0)])
                hub = len(points) - 1
                k = np.arange(n)
                faces = np.vstack([faces, np.column_stack([row * n + k, row * n + (k + 1) % n, np.full(n, hub)])])
        flat = np.cross(points[faces[:, 1]] - points[faces[:, 0]], points[faces[:, 2]] - points[faces[:, 0]])
        # Facing out from the middle of the ring that each belongs to.
        middle = np.repeat(rings.mean(1), n, 0)
        middle = np.vstack([middle, points[m * n:] + (points[m * n:] - rings.mean((0, 1))) * -.01])
        out = points[faces].mean(1) - middle[faces].mean(1)
        flat *= np.where((flat * out).sum(1) < 0, -1, 1)[:, None]
        normals = np.zeros_like(points)
        for k in range(3):
            np.add.at(normals, faces[:, k], flat)
        normals /= np.maximum(np.linalg.norm(normals, axis=1, keepdims=True), 1e-9)
        self.points.append(points)
        self.normals.append(normals)
        self.faces.append(faces + self.count)
        self.kinds.append(np.full(len(faces), kind))
        self.count += len(points)

    def body(self, stations, kind, count=60, n=48, x=0., caps=True):
        """Along z. Each station is: z, half width, bottom, top, and power."""
        rings = []
        for z, half, low, high, power in smooth(stations, count):
            a, b = ring(half, low, high, power, n)
            rings.append(np.column_stack([a + x, b, np.full(n, z)]))
        self.skin(rings, kind, caps)

    def foil(self, stations, kind, count=30, n=40, upright=False, x=0.):
        """A wing. Each station is: how far along it, y (or x if it's upright), the
        front edge's z, how deep it is, and how thick as a fraction of that."""
        t = np.linspace(0, 2 * np.pi, n, endpoint=False)
        back = (1 + np.cos(t)) / 2  # from the front edge
        rings = []
        for along, off, front, chord, thick in smooth(stations, count):
            half = 5 * thick * (.2969 * np.sqrt(back) - .126 * back - .3516 * back**2 + .2843 * back**3 - .1036 * back**4)
            up = np.where(t < np.pi, half * 1.15, -half * .85) * chord
            z = front - back * chord
            rings.append(np.column_stack([up + off + x, np.full(n, along), z]) if upright else np.column_stack([np.full(n, along), up + off, z]))
        self.skin(rings, kind)

    def finish(self):
        points, normals, faces = np.vstack(self.points), np.vstack(self.normals), np.vstack(self.faces)
        return points[faces], normals[faces], np.concatenate(self.kinds)


def b25():
    """A B-25J: 16.1 meters long, and 20.6 across."""
    mesh = Mesh()
    # The fuselage is narrow, deep, and square, and rises to a thin tail.
    nose = [(NOSE, .16, -.42, -.08, 2.), (NOSE - .12, .34, -.60, .10, 2.1), (NOSE - .4, .50, -.76, .26, 2.3), (NOSE - .9, .62, -.88, .40, 2.5), (NOSE - 1.6, .69, -.95, .52, 2.8)]
    rest = [nose[-1], (NOSE - 2.5, .72, -.98, .62, 3.2), (NOSE - 3.4, .72, -.99, .86, 3.4), (NOSE - 4.6, .72, -.99, .98, 3.6), (NOSE - 8.6, .71, -.96, .98, 3.6),
            (NOSE - 11., .60, -.62, .97, 3.4), (NOSE - 13.4, .43, -.12, .95, 3.), (NOSE - 15., .32, .14, .92, 2.7), (NOSE - 16., .22, .30, .80, 2.4)]
    mesh.body(nose, GLASS_NOSE, 34)
    mesh.body(rest, SKIN, 80)
    # The cockpit, with its flat windshield.
    mesh.body([(NOSE - 2.05, .50, .3, .56, 3.), (NOSE - 2.75, .60, .3, 1.20, 3.4), (NOSE - 3.3, .62, .3, 1.30, 3.4), (NOSE - 4.1, .60, .3, 1.24, 3.2), (NOSE - 4.9, .45, .3, .96, 3.)], CANOPY, 40)
    # The turret on top, and the one in the tail.
    mesh.body([(NOSE - 5.25, .06, .9, 1.02, 2.), (NOSE - 5.4, .34, .9, 1.38, 2.), (NOSE - 5.8, .50, .9, 1.60, 2.), (NOSE - 6.2, .46, .9, 1.54, 2.), (NOSE - 6.55, .10, .9, 1.05, 2.)], TURRET, 30)
    mesh.body([(NOSE - 14.2, .10, .8, .96, 2.4), (NOSE - 14.8, .30, .7, 1.34, 2.6), (NOSE - 15.5, .30, .6, 1.36, 2.6), (NOSE - 15.95, .20, .5, 1.12, 2.4)], TAIL_GLASS, 24)
    for side in (1, -1):
        # The wing bends at the engine: up to it, and level after.
        inner = [(0, -.22, .05, 3.95, .16), (2.92, .02, .05, 3.55, .155)]
        outer = [inner[-1], (6.5, .03, -.42, 2.5, .135), (9.6, .03, -.88, 1.56, .11), (10.1, .03, -1.03, 1.28, .10), (10.26, .03, -1.18, .92, .09), (10.31, .03, -1.4, .4, .08)]
        for part, count in ((inner, 10), (outer, 40)):
            mesh.foil([(side * along, *more) for along, *more in part][::side], WING, count)
        # An engine: its cowl, what's in it, and what's behind, which tapers past the wing.
        x, y, z = PROP_AT
        x *= side
        mesh.body([(z - .24, .60, y - .60, y + .60, 2.), (z - .30, .70, y - .70, y + .70, 2.), (z - .55, .77, y - .77, y + .77, 2.), (z - 1.2, .78, y - .79, y + .78, 2.), (z - 1.65, .74, y - .77, y + .74, 2.)], COWL, 26, x=x, caps=False)
        mesh.body([(z - .24, .60, y - .60, y + .60, 2.), (z - .6, .58, y - .58, y + .58, 2.)], BLACK, 4, x=x, caps=False)
        mesh.body([(z - .6, .60, y - .60, y + .60, 2.), (z - .62, .60, y - .60, y + .60, 2.)], ENGINE, 3, x=x)
        mesh.body([(z + .16, .04, y - .04, y + .04, 2.), (z + .06, .13, y - .13, y + .13, 2.), (z - .2, .20, y - .2, y + .2, 2.), (z - .6, .28, y - .28, y + .28, 2.)], COWL, 14, n=24, x=x)
        mesh.body([(z - 1.62, .70, y - .74, y + .68, 2.2), (z - 2.8, .66, y - .86, y + .52, 2.4), (z - 4.6, .56, y - .84, y + .36, 2.5), (z - 6.3, .36, y - .54, y + .22, 2.3), (z - 7.5, .12, y - .18, y + .10, 2.), (z - 7.75, .03, y - .04, y + .03, 2.)], COWL, 40, x=x)
        # Its two tails.
        mesh.foil([(side * along, *more) for along, *more in [(0, .86, -8.2, 1.85, .11), (3.35, .86, -8.35, 1.6, .10)]][::side], WING, 10)
        mesh.foil([(-.42, 0, -8.75, .75, .05), (-.36, 0, -8.52, 1.2, .07), (-.1, 0, -8.25, 1.72, .08), (.86, 0, -7.95, 2.2, .08), (1.8, 0, -8.35, 1.75, .08), (2.22, 0, -8.62, 1.34, .07), (2.34, 0, -8.85, .9, .05)], FIN, 30, upright=True, x=side * 3.38)
        # Guns along the side of the nose.
        for y in (-.28, -.62):
            mesh.body([(NOSE - 1.75, .045, y - .045, y + .045, 2.), (NOSE - 3.1, .055, y - .055, y + .055, 2.)], BLACK, 3, n=10, x=side * .76)
            mesh.body([(NOSE - 2.25, .03, y - .06, y + .06, 2.), (NOSE - 2.6, .13, y - .14, y + .14, 2.2), (NOSE - 3.5, .12, y - .13, y + .13, 2.2), (NOSE - 3.9, .02, y - .04, y + .04, 2.)], COWL, 14, n=16, x=side * .70)
        for back, high, length in ((NOSE - 4.35, 1.32, 1.35), (NOSE - 15.7, .98, 1.1)):
            tip = 1 if back > 0 else -1
            a, b = sorted((back, back + tip * length))
            mesh.body([(a, .03, high - .03, high + .03, 2.), (b, .03, high - .03, high + .03, 2.)], BLACK, 2, n=8, x=side * .16)
    # The bombardier's own gun.
    mesh.body([(NOSE - .1, .03, -.33, -.27, 2.), (NOSE + .55, .025, -.325, -.275, 2.)], BLACK, 2, n=8)
    return mesh.finish()


def bounds(corners, leaf=4):
    """Boxes in boxes, so that a ray only looks at the triangles near it."""
    low, high, middle = corners.min(1), corners.max(1), corners.mean(1)
    order = np.arange(len(corners))
    nodes, boxes = [], []

    def split(a, b):
        mine = order[a:b]
        index = len(nodes)
        nodes.append([a, b, -1])
        boxes.append(np.concatenate([low[mine].min(0), high[mine].max(0)]))
        if b - a > leaf:
            axis = np.argmax(np.ptp(middle[mine], 0))
            order[a:b] = mine[np.argsort(middle[mine, axis], kind="stable")]
            half = (a + b) // 2
            split(a, half)
            nodes[index][2] = split(half, b)
        return index

    split(0, len(corners))
    return np.array(nodes, np.int64), np.array(boxes), order


@njit(cache=True)
def cast(o, d, corners, nodes, boxes, order, far, any_hit):
    """The nearest triangle that a ray hits: how far, which, and where on it."""
    best, which, bu, bv = far, -1, 0., 0.
    inv = np.array([1 / v if abs(v) > 1e-12 else 1e12 for v in d])
    stack = np.empty(64, np.int64)
    top = 1
    stack[0] = 0
    while top:
        top -= 1
        node = stack[top]
        near, end = 0., best
        for k in range(3):
            a, b = (boxes[node, k] - o[k]) * inv[k], (boxes[node, k + 3] - o[k]) * inv[k]
            if a > b:
                a, b = b, a
            near, end = max(near, a), min(end, b)
        if near > end:
            continue
        if nodes[node, 2] >= 0:
            stack[top] = node + 1
            stack[top + 1] = nodes[node, 2]
            top += 2
            continue
        for i in order[nodes[node, 0]:nodes[node, 1]]:
            p = corners[i, 0]
            e, f = corners[i, 1] - p, corners[i, 2] - p
            h = np.cross(d, f)
            det = e @ h
            if abs(det) < 1e-14:
                continue
            s = o - p
            u = (s @ h) / det
            if u < 0 or u > 1:
                continue
            q = np.cross(s, e)
            v = (d @ q) / det
            if v < 0 or u + v > 1:
                continue
            t = (f @ q) / det
            if 1e-3 < t < best:
                best, which, bu, bv = t, i, u, v
                if any_hit:
                    return best, which, bu, bv
    return best, which, bu, bv


@njit(cache=True)
def star(u, v):
    """The insignia: a white star on blue with bars at its sides. 0 is none of it,
    1 is blue, and 2 is white. It's 1 from its middle to the edge of the circle."""
    r = math.hypot(u, v)
    if r < 1:
        turn = 2 * math.pi / 5
        a = (math.atan2(u, v) + turn / 2) % turn - turn / 2
        x, y = r * math.cos(a), abs(r * math.sin(a))
        # Inside the line from a point of the star to the notch beside it.
        nx, ny = .382 * math.cos(turn / 2), .382 * math.sin(turn / 2)
        return 2 if (x - 1) * ny - y * (nx - 1) < 0 and r < .97 else 1
    if abs(u) < 2.0 and abs(v) < .25:
        return 2
    return 1 if abs(u) < 2.13 and abs(v) < .38 else 0


@njit(cache=True)
def near_line(value, step, wide):
    return abs((value / step + .5) % 1 - .5) * step < wide


@njit(cache=True)
def surface(kind, p, n):
    """Color, and how much it's like glass."""
    x, y, z = p
    olive, grey = np.array([.215, .205, .105]), np.array([.40, .42, .42])
    # Faded by the sun, in patches.
    fade = 1 + .10 * math.sin(x * 2.1 + z * 1.3) * math.sin(z * 2.9 - x) + .05 * math.sin(x * 9 + z * 7)
    black, frame = np.array([.022, .022, .024]), np.array([.19, .185, .10])
    glass = np.array([.030, .045, .050])
    white, blue = np.array([.80, .78, .70]), np.array([.035, .075, .20])
    yellow = np.array([.80, .50, .06])
    line = 1.
    if kind == GLASS_NOSE:
        back = NOSE - z
        around = math.atan2(y + .25, x)
        if y < -.62 - .06 * back and back > .5:
            return grey * fade, 0.
        if near_line(back - .1, .42, .028) or near_line(around, math.pi / 7, .032 / max(.2, .3 + back * .4)) or back > 1.52:
            return frame, 0.
        return glass, 1.
    if kind == CANOPY:
        back = NOSE - z
        if y < .74 and back > 2.75 or back > 4.35:
            return olive * fade, 0.
        if near_line(back - 2.72, .54, .035) or abs(abs(x) - .24) < .03 and y > .5 or abs(y - 1.0) < .03 and back > 2.75 or back < 2.12:
            return frame, 0.
        return glass, 1.
    if kind == TURRET:
        if y < 1.06 or near_line(math.atan2(x, z - NOSE + 5.85), math.pi / 5, .06):
            return frame, 0.
        return glass, 1.
    if kind == TAIL_GLASS:
        if y < .98 or near_line(z - .1, .36, .03) or abs(x) < .03:
            return olive * fade, 0.
        return glass, 1.
    if kind == BLACK:
        return black, 0.
    if kind == ENGINE:
        cx, cy = abs(x) - PROP_AT[0], y - PROP_AT[1]
        a, r = math.atan2(cy, cx), math.hypot(cx, cy)
        return np.array([.15, .14, .13]) * (.35 + .65 * (math.cos(a * 7) > -.1) * (math.sin(r * 90) * .3 + .7)), 0.
    if kind == FIN:
        # The squadron's number, twice, for Catch-22.
        u, v = -(z + 9.05) * (1 if x > 0 else -1), y - 1.18
        if n[0] * x > 0:  # only on the outside
            for k in (-1, 1):
                a, b = (u - k * .30) / .22, v / .36
                if abs(a) < 1 and abs(b) < 1:
                    two = b > .72 or b < -.72 or abs(a - b * 1.15 - .12) < .33 and b < .4 or a > .5 and b > .25 or a < -.5 and b > .4 and b < .8
                    if two:
                        return yellow, 0.
        if abs(z + 9.30) < .012:
            line = .6
        return olive * fade * line, 0.
    if kind == WING:
        if y < .3:
            left = x > 0
            if n[1] > 0 and left or n[1] < 0 and not left:
                code = star((x - 7.0 if left else x + 7.0) / .78, (z + 1.65) / .78)
                if code:
                    return (white if code == 2 else blue) * (.94 + .06 * fade), 0.
            # Where the flaps and ailerons are, and the panels.
            depth = 3.9 - .24 * abs(x) if abs(x) < 2.92 else 3.55 - (abs(x) - 2.92) * .295
            back = (.05 - max(abs(x) - 2.92, 0) * .131 - z) / depth
            if abs(back - .76) < .006 or back > .76 and near_line(abs(x) - .4, 3.05, .014):
                line = .45
            elif near_line(abs(x), 1.22, .010) or abs(back - .32) < .004:
                line = .78
        elif abs(z + 9.45) < .014:
            line = .55
        return (olive if n[1] > -.15 else grey) * fade * line, 0.
    if kind == COWL:
        r = math.hypot(abs(x) - PROP_AT[0], y - PROP_AT[1])
        if z > PROP_AT[2] - .36 and .5 < r < .9:
            return np.array([.42, .075, .045]), 0.
        # Exhaust, burnt onto the back of the engine.
        soot = .5 * math.exp(-((z - .55) / .5)**2) if z < PROP_AT[2] - 1.3 else 0.
        if z > .4 and near_line(z - .15, .5, .012):
            line = .6
        return (olive if y > -.52 or abs(x) < 1.1 else grey) * fade * line * (1 - soot), 0.
    # The rest of the fuselage.
    back = NOSE - z
    if abs(n[0]) > .6:
        side = 1 if x > 0 else -1
        code = star((z + 5.3) / .46, (y - .22) / .46)
        if code:
            return white if code == 2 else blue, 0.
        # The gunner's window.
        if abs(back - 8.75) < .36 and abs(y - .36) < .26:
            return (glass, 1.) if abs(back - 8.75) < .31 and abs(y - .36) < .21 else (frame, 0.)
        # A name, too small to read until there's lettering for it.
        if side and abs(back - 5.0) < .22 and abs(y - .5) < .15:
            return glass, 1.
    if near_line(back - .3, 1.36, .010) or abs(y - .62) < .008:
        line = .72
    edge = -.50 + .05 * math.sin(z * 2.3)
    return (olive if y > edge else grey) * fade * line, 0.


@njit(cache=True)
def sky_light(d, light):
    """What's reflected or lights it from a direction: sky above, and sea below."""
    up = d[1]
    t = min(max(up * 2.2 + .5, 0), 1)
    color = light[3] + (light[2] - light[3]) * max(up, 0)**.6 if up > 0 else light[3] + (light[4] - light[3]) * min(1, -up * 3)
    return color * (.6 + .4 * t)


@njit(parallel=True, cache=True)
def trace(window, width, height, corners, normals, kinds, nodes, boxes, order, turn, place, focal, middle, light, lamps, samples):
    """One plane, in a window of the picture: left, top, width, and height. `turn` is a matrix from its axes to the world's, and `place` where it
    is. `light` is rows of: toward the sun, its color, the sky's color, the horizon's,
    and the sea's. `lamps` are rows of: a place on the plane, a color, and how far it
    reaches. The camera's at the origin, looking along z. Premultiplied."""
    out = np.zeros((window[3], window[2], 4))
    back = turn.T.copy()
    eye = back @ (-place)
    sun = back @ light[0]
    for row in prange(window[3]):
        for column in range(window[2]):
            total = np.zeros(4)
            for sample in range(samples * samples):
                sx, sy = (sample % samples + .5) / samples, (sample // samples + .5) / samples
                d = np.array([(window[0] + column + sx) / width - middle[0], (middle[1] * height - window[1] - row - sy) / width, focal])
                d = back @ (d / math.sqrt(d @ d))
                t, which, u, v = cast(eye, d, corners, nodes, boxes, order, 1e9, False)
                color, alpha = np.zeros(3), 0.
                if which >= 0:
                    p = eye + d * t
                    n = normals[which, 0] * (1 - u - v) + normals[which, 1] * u + normals[which, 2] * v
                    n = n / math.sqrt(n @ n)
                    if n @ d > 0:
                        n = -n
                    paint, glassy = surface(kinds[which], p, n)
                    start = p + n * .012
                    lit = max(n @ sun, 0.)
                    if lit > 0 and cast(start, sun, corners, nodes, boxes, order, 60., True)[1] >= 0:
                        lit = 0.
                    # Light from everywhere else, less where the plane's own parts block it.
                    around = np.zeros(3)
                    seed = (row * 7919 + column * 104729 + sample * 31) % 1000 / 1000
                    side = np.cross(n, np.array([1., 0., 0.]) if abs(n[0]) < .7 else np.array([0., 1., 0.]))
                    side /= math.sqrt(side @ side)
                    other = np.cross(n, side)
                    for k in range(6):
                        a, z = 2 * math.pi * (k / 6 + seed), math.sqrt(1 - (k + .5 + seed * .5) / 6.6)
                        r = math.sqrt(1 - z * z)
                        look = side * (r * math.cos(a)) + other * (r * math.sin(a)) + n * z
                        if cast(start, look, corners, nodes, boxes, order, 5., True)[1] < 0:
                            around += sky_light(turn @ look, light) / 6
                    color = paint * (light[1] * lit + around)
                    # Shine: a little on paint, and a lot on glass.
                    bounce = d - n * (2 * (d @ n))
                    edge = (1 - abs(d @ n))**5
                    shine = (.10 + .9 * edge) if glassy > 0 else (.018 + .22 * edge)
                    color += sky_light(turn @ bounce, light) * shine
                    if lit > 0:
                        close = max(bounce @ sun, 0.)
                        color += light[1] * (close**160 * 1.6 if glassy > 0 else close**22 * .05)
                    for lamp in lamps:
                        to = lamp[:3] - p
                        far = math.sqrt(to @ to)
                        color += (paint + .02) * lamp[3:6] * max(.15 + .85 * (n @ to) / far, 0) / (1 + (far / lamp[6])**2)
                    alpha = 1.
                total[:3] += color
                total[3] += alpha
            out[row, column] = total / (samples * samples)
    return out


def rotation(yaw, pitch, roll):
    """From a plane's axes to the world's. At yaw 0 it flies away along z. Pitch is
    nose up, and roll is to its right, in degrees."""
    a, b, c = (math.radians(v) for v in (yaw, pitch, roll))
    # x is to its left, so mirror it to keep the camera's axes, with x to the right.
    base = np.diag([-1., 1., 1.])
    rz = np.array([[math.cos(c), math.sin(c), 0], [-math.sin(c), math.cos(c), 0], [0, 0, 1]])
    rx = np.array([[1, 0, 0], [0, math.cos(b), math.sin(b)], [0, -math.sin(b), math.cos(b)]])
    ry = np.array([[math.cos(a), 0, math.sin(a)], [0, 1, 0], [-math.sin(a), 0, math.cos(a)]])
    return ry @ rx @ rz @ base


@njit(cache=True)
def lattice(i, j, k):
    h = (i * 374761393 + j * 668265263 + k * 2147483647) & 0xffffffff
    h = ((h ^ (h >> 13)) * 1274126177) & 0xffffffff
    return ((h ^ (h >> 16)) & 0xffff) / 65535


@njit(cache=True)
def cloudy(x, y, z, octaves):
    """Noise in 3D, from 0 to 1."""
    total, size, sum_of = 0., 1., 0.
    for _ in range(octaves):
        i, j, k = math.floor(x), math.floor(y), math.floor(z)
        u, v, w = x - i, y - j, z - k
        u, v, w = u * u * (3 - 2 * u), v * v * (3 - 2 * v), w * w * (3 - 2 * w)
        value = 0.
        for a in (0, 1):
            for b in (0, 1):
                for c in (0, 1):
                    value += lattice(i + a, j + b, k + c) * (u if a else 1 - u) * (v if b else 1 - v) * (w if c else 1 - w)
        total += value * size
        sum_of += size
        size *= .5
        x, y, z = x * 2.03 + 7.1, y * 2.03 + 3.7, z * 2.03 + 1.9
    return total / sum_of


@njit(cache=True)
def cloud(x, y, z, octaves):
    """How thick the clouds are at a point, in kilometers from the camera."""
    # Where there's one, seen from above, and how tall it is there.
    place = cloudy(x * .42 + 11.3, 2.5, z * .42 + 4.2, 2)
    # Not in front of the island.
    aside = abs(x / max(z, .1) - ISLAND[0] / ISLAND[1]) / .27
    gap = min(1., max(0., aside - .55) * 1.8 + max(0., z - ISLAND[1] - 4) * .35)
    tall = (place - .47 - .16 * (1 - gap)) * 5. * min(1., .35 + z * .06) * (.35 + .65 * gap)
    if tall <= 0 or z < 1.2:
        return 0.
    base = -.95
    up = (y - base) / tall
    if up < 0 or up > 1.25:
        return 0.
    shape = 1 - up**2.2 - max(0., .12 - up) * 4
    return max(0., min(1., (shape * .62 + (cloudy(x * 2.3, y * 2.6, z * 2.3, octaves) - .5) * 1.7 + .5 - .82) * 5))


@njit(parallel=True, cache=True)
def background(width, height, focal, middle, sun, sunlight, top, between, horizon, sea, fires, night):
    """The sky, clouds, and sea, with an island in it. `fires` are rows of: where on
    the ground, in kilometers, and how bright."""
    out = np.zeros((height, width, 3))
    low = -1.5  # the sea, below us
    for row in prange(height):
        for column in range(width):
            d = np.array([(column + .5) / width - middle[0], (middle[1] * height - row - .5) / width, focal])
            d /= math.sqrt(d @ d)
            up = d[1]
            toward = max(d @ sun, 0.)
            # Blue and gold make grey, so there's another color between them.
            a, b = math.exp(-max(up, 0.) * 14), math.exp(-max(up, 0.)**1.5 * 9)
            air = horizon * a + (between * b + top * (1 - b)) * (1 - a)
            air = air + sunlight * (toward**6 * .05 + toward**60 * .10)
            color = air.copy()
            end = 60.
            if up < -.002:
                far = low / up
                x, z = d[0] * far, d[2] * far
                # The island: flat, with a ragged coast, and shallows around it.
                ix, iz = (x - ISLAND[0]) / 3.3, (z - ISLAND[1]) / 3.6
                shore = 1 - math.sqrt(ix * ix + iz * iz) + (cloudy(x * 1.3 + 3, 9.5, z * 1.3, 4) - .5) * 1.1
                wave = cloudy(x * 9, 1.5, z * 5, 3) - .5
                glint = math.exp(-((d[0] / d[2] - sun[0] / max(sun[2], .2)) / .22)**2) if sun[2] > 0 else 0.
                edge = (1 - min(1., -up))**5
                color = sea * (1 + wave * .8) + between * (.05 + .30 * edge) * (1 + wave * .5) + air * .12 * edge + sunlight * glint * max(0., wave + .12) * .55
                if shore > -.30:
                    shallow = np.array([.06, .50, .50]) * (sunlight * .22 + top * .4)
                    k = min(1., (shore + .30) / .28)
                    color = color * (1 - k * .8) + shallow * k * .8
                if shore > 0:
                    green = cloudy(x * 5, 4.5, z * 5, 4)
                    k = min(1., max(0., (green - .40) * 5))
                    land = np.array([.16, .22, .09]) * (1 - k) + np.array([.34, .30, .15]) * k
                    # Low hills, lit from one side.
                    rise = cloudy(x * 1.7 + .10 + 5, 3.5, z * 1.7, 4) - cloudy(x * 1.7 - .10 + 5, 3.5, z * 1.7, 4)
                    land = land * min(1.6, max(.45, 1 + rise * 3.2))
                    sand = min(1., max(0., (.075 - shore) * 30))
                    land = land * (1 - sand) + np.array([.66, .58, .43]) * sand
                    # The field that they fly from.
                    along, across = (x - ISLAND[0]) * .8 + (z - ISLAND[1]) * .6, -(x - ISLAND[0]) * .6 + (z - ISLAND[1]) * .8
                    if abs(across) < .13 and abs(along) < 1.3:
                        land = np.array([.66, .58, .44])
                    color = land * (sunlight * .42 + top * .5)
                    if night:
                        for fire in fires:
                            r2 = (x - fire[0])**2 + ((z - fire[1]) * .6)**2
                            color += np.array([1.6, .52, .10]) * fire[2] * math.exp(-r2 / .012) * 1.5 + land * np.array([1.5, .5, .12]) * fire[2] * .05 / (.03 + r2)
                elif night:
                    # Fires, on the water.
                    for fire in fires:
                        across = x / z - fire[0] / fire[1]
                        if z < fire[1]:
                            color += np.array([1.3, .42, .09]) * fire[2] * math.exp(-(across / .014)**2) * max(0., wave + .15) * math.exp(-(fire[1] - z) / 4.) * .9
                haze = 1 - math.exp(-(far / 34)**1.5)
                color = color * (1 - haze) + horizon * haze
                end = far
            # Clouds, lit by the sun through what's between, and by fires under them.
            clear, cover = 1., np.zeros(3)
            if -.32 < up < .34:
                steps = 150
                far = 1.2
                jitter = lattice(row, column, 5)
                step = .10
                far += step * jitter
                for _ in range(steps):
                    if far > min(end, 34.) or clear < .02:
                        break
                    x, y, z = d[0] * far, d[1] * far, d[2] * far
                    thick = cloud(x, y, z, 4) if y < 2.2 else 0.
                    if thick > 0:
                        shade = 0.
                        for k in range(1, 6):
                            q = .07 * k * k * .6
                            shade += cloud(x + sun[0] * q, y + sun[1] * q, z + sun[2] * q, 3) * .07 * (k * .9)
                        direct = math.exp(-shade * 9)
                        rise = min(1., max(0., (y + .95) / 1.1))
                        light = sunlight * direct * .36 + (between * (.16 + .26 * rise) + top * .10 + horizon * .03)
                        if night:
                            for fire in fires:
                                r2 = (x - fire[0])**2 + (y + 1.4)**2 + (z - fire[1])**2
                                light = light + np.array([1.4, .42, .09]) * fire[2] * .22 / (.25 + r2)
                        a = 1 - math.exp(-thick * step * 11)
                        fog = 1 - math.exp(-far / 30)
                        cover += clear * a * (light * (1 - fog) + horizon * fog)
                        clear *= 1 - a
                    step = .06 + far * .012
                    far += step
            out[row, column] = color * clear + cover
    return out
