"""Joins overlapping photos, taken from one spot, into a panorama.

Usage: stitch.py REQUEST.json, which holds
  photos  paths of upright photos in the same color space
  focals  their focal lengths in mm for 35 mm film, or 0 if unknown
  crop    whether to cut the result to a rectangle without empty corners
  preview whether to join reduced photos, aligned just like the full ones
  output  path of the PNG to write, transparent where no photo reaches
Prints {"missing": [...]} with the numbers of photos that do not fit to the
others, in which case nothing is written.

Between photos from one spot the camera only turns, so with the focal length
there are just three unknowns per photo. That rejects most of the wrong matches
that repeated patterns such as wallpaper give, which mislead the usual
homographies, as in cv2.Stitcher. Some such patterns still match better than the
true neighbor, so photos are first tried in the order given.
"""

import itertools
import json
import math
import sys

import cv2
import numpy as np

DIAGONAL = math.hypot(36, 24)  # of 35 mm film. All lengths below are relative to the diagonal.
TOLERANCE = 0.006  # of a match, which is never exact as hand-held cameras also move
MIN_MATCHES = 8


def reduce(photo):
    """Returns the photo with at most about 3 megapixels."""
    height, width = photo.shape[:2]
    scale = min(1, math.sqrt(3e6 / (height * width)))
    return cv2.resize(photo, None, fx=scale, fy=scale, interpolation=cv2.INTER_AREA)


def features(small):
    """Returns positions relative to the center, and descriptors."""
    points, descriptors = cv2.SIFT_create(12000, contrastThreshold=0.01).detectAndCompute(
        cv2.cvtColor(small, cv2.COLOR_BGR2GRAY), None
    )
    if descriptors is None or len(points) < 2:
        return np.zeros((0, 2)), np.zeros((0, 128), np.float32)
    descriptors = np.sqrt(descriptors / np.maximum(descriptors.sum(1, keepdims=True), 1e-9))
    height, width = small.shape[:2]
    positions = np.array([p.pt for p in points]) - [(width - 1) / 2, (height - 1) / 2]
    return positions / math.hypot(height, width), descriptors.astype(np.float32)


def matches(a, b):
    """Returns the positions in both photos of features that are each other's best match."""
    if min(len(a[0]), len(b[0])) < 2:
        return np.zeros((0, 2)), np.zeros((0, 2))
    matcher = cv2.BFMatcher()

    def best(x, y):
        return {m.queryIdx: m.trainIdx for m, n in matcher.knnMatch(x, y, k=2) if m.distance < 0.8 * n.distance}

    forth, back = best(a[1], b[1]), best(b[1], a[1])
    pairs = np.array([(i, j) for i, j in forth.items() if back.get(j) == i], int).reshape(-1, 2)
    return a[0][pairs[:, 0]], b[0][pairs[:, 1]]


def rays(points, focal):
    vectors = np.c_[points / focal, np.ones(len(points))]
    return vectors / np.linalg.norm(vectors, axis=1, keepdims=True)


def rotation(a, b):
    """Returns the rotation that best turns the rays a into b, or one for each set of rays."""
    u, _, vt = np.linalg.svd(np.swapaxes(b, -1, -2) @ a)
    u[..., 2] *= np.sign(np.linalg.det(u @ vt))[..., None]
    return u @ vt


def turn(pair, focal_a, focal_b):
    """Returns the rotation between two photos, and which matches agree with it (RANSAC)."""
    a, b = rays(pair[0], focal_a), rays(pair[1], focal_b)
    agree = np.zeros(len(a), bool)
    if len(a) < MIN_MATCHES:
        return None, agree
    limit = TOLERANCE / max(focal_a, focal_b)
    # 500 tries of two matches find a rotation even if only a fifth of them are right.
    some = np.random.default_rng(0).random((500, len(a))).argpartition(2, axis=1)[:, :2]
    for r in rotation(a[some], b[some]):
        now = np.linalg.norm(a @ r.T - b, axis=1) < limit
        if now.sum() > agree.sum():
            agree = now
    for _ in range(5):
        if agree.sum() < 2:
            return None, agree
        r = rotation(a[agree], b[agree])
        agree = np.linalg.norm(a @ r.T - b, axis=1) < limit
    return r, agree


def reliable(agree):
    return agree.sum() >= MIN_MATCHES and agree.mean() >= 0.2


def connect(count, turns):
    """Returns the rotation of each photo to a common view, or None if it does not fit."""
    edges = [(i, i + 1) for i in range(count - 1)]  # neighbors in the order given come first
    edges += sorted((p for p in turns if p not in edges), key=lambda p: -turns[p][1].sum())
    groups = [{i: np.eye(3)} for i in range(count)]
    for a, b in edges:
        r, agree = turns[a, b]
        group_a = next(g for g in groups if a in g)
        group_b = next(g for g in groups if b in g)
        if group_a is group_b or not reliable(agree):
            continue
        move = group_a[a] @ r.T @ group_b[b].T
        group_a.update({i: move @ v for i, v in group_b.items()})
        groups = [g for g in groups if g is not group_b]
    largest = max(groups, key=len)
    return [largest.get(i) for i in range(count)]


def refine(rotations, focals, found, known):
    """Adjusts all rotations and the focal lengths together (Levenberg-Marquardt)."""
    used = []
    for (a, b), (points, r, agree) in found.items():
        if not reliable(agree):
            continue
        # Leave out pairs that contradict the others, such as repeated patterns.
        off = np.trace(rotations[b] @ r @ rotations[a].T)
        if off > 1 + 2 * math.cos(math.radians(5)):
            used.append((a, b, points[0][agree], points[1][agree]))

    def unpack(x):
        turned = [rotations[0]]
        turned += [cv2.Rodrigues(x[3 * i : 3 * i + 3])[0] @ r for i, r in enumerate(rotations[1:])]
        return turned, focals * math.exp(x[-1])

    def errors(x):
        turned, now = unpack(x)
        parts = [
            (rays(pa, now[a]) @ turned[a].T - rays(pb, now[b]) @ turned[b].T) * focals[a] / TOLERANCE
            for a, b, pa, pb in used
        ]
        every = np.concatenate(parts)
        size = np.linalg.norm(every, axis=1, keepdims=True)
        every = every / np.sqrt(np.maximum(size / 0.3, 1))  # Huber: outliers count less
        # Exif rounds focal lengths, so they may change a little. Guessed ones may change a lot.
        prior = x[-1] / (0.02 if known else 0.3) * math.sqrt(len(every)) * 0.3
        return np.append(every.ravel(), prior)

    x = np.zeros(3 * (len(rotations) - 1) + 1)
    now, damping = errors(x), 1e-3
    for _ in range(50):
        slope = np.empty((len(now), len(x)))
        for i in range(len(x)):
            step = np.zeros(len(x))
            step[i] = 1e-6
            slope[:, i] = (errors(x + step) - now) / 1e-6
        square = slope.T @ slope
        change = np.linalg.solve(square + damping * np.diag(np.diag(square) + 1e-9), -slope.T @ now)
        then = errors(x + change)
        if then @ then < now @ now:
            done = now @ now - then @ then < 1e-6 * (now @ now)
            x, now, damping = x + change, then, damping / 10
            if done:
                break
        else:
            damping *= 10
            if damping > 1e6:
                break
    return unpack(x)


def align(photos, focals):
    """Returns the rotation and focal length of each reduced photo; the rotation is None if it does not fit."""
    count = len(photos)
    described = [features(p) for p in photos]
    pairs = {p: matches(described[p[0]], described[p[1]]) for p in itertools.combinations(range(count), 2)}

    def turns(focals):
        return {(a, b): turn(points, focals[a], focals[b]) for (a, b), points in pairs.items()}

    known = all(focals)
    if known:
        focals = np.array(focals) / DIAGONAL
        found = turns(focals)
    else:
        options = [np.full(count, mm / DIAGONAL) for mm in (14, 18, 24, 28, 35, 50, 70, 100, 150)]
        tried = [(sum(a.sum() for _, a in t.values() if reliable(a)), f, t) for f in options for t in [turns(f)]]
        _, focals, found = max(tried, key=lambda t: t[0])
    rotations = connect(count, found)
    if any(r is None for r in rotations):
        return rotations, focals
    return refine(rotations, focals, {p: (pairs[p], *found[p]) for p in pairs}, known)


def straighten(rotations):
    """Turns the whole view so that the horizon, or a vertical panorama, is straight."""
    centers = np.array([r[:, 2] for r in rotations])
    rights = np.array([r[:, 0] for r in rotations])
    downs = np.array([r[:, 1] for r in rotations])
    spread = centers - centers.mean(0)
    vertical = np.linalg.norm(spread @ rights.mean(0)) < np.linalg.norm(spread @ downs.mean(0))
    kind = cv2.detail.WAVE_CORRECT_VERT if vertical else cv2.detail.WAVE_CORRECT_HORIZ
    return cv2.detail.waveCorrect([r.astype(np.float32) for r in rotations], kind)


def compose(photos, rotations, focals):
    """Returns the panorama and a mask of where it has pixels."""
    focals = [f * math.hypot(*p.shape[:2]) for f, p in zip(focals, photos)]  # in pixels

    def warp(scale):
        warper = cv2.PyRotationWarper("spherical", float(np.median(focals) * scale))
        corners, images, masks = [], [], []
        for photo, r, focal in zip(photos, rotations, focals):
            if scale != 1:
                photo = cv2.resize(photo, None, fx=scale, fy=scale, interpolation=cv2.INTER_AREA)
            height, width = photo.shape[:2]
            k = np.array([[focal * scale, 0, width / 2], [0, focal * scale, height / 2], [0, 0, 1]], np.float32)
            corner, image = warper.warp(photo, k, r, cv2.INTER_LINEAR if scale != 1 else cv2.INTER_CUBIC, cv2.BORDER_REFLECT)
            _, mask = warper.warp(np.full((height, width), 255, np.uint8), k, r, cv2.INTER_NEAREST, cv2.BORDER_CONSTANT)
            corners.append(corner)
            images.append(image)
            masks.append(mask)
        return corners, images, masks

    # Brightness and seams are found at a low resolution.
    small = min(1, math.sqrt(3e5 / (photos[0].shape[0] * photos[0].shape[1])))
    corners, images, masks = warp(small)
    gain = cv2.detail.ExposureCompensator_createDefault(cv2.detail.ExposureCompensator_GAIN_BLOCKS)
    gain.feed(corners=corners, images=images, masks=masks)
    finder = cv2.detail_GraphCutSeamFinder("COST_COLOR_GRAD")
    seams = finder.find([i.astype(np.float32) for i in images], corners, [m.copy() for m in masks])

    corners, images, masks = warp(1)
    sizes = [(m.shape[1], m.shape[0]) for m in masks]
    area = cv2.detail.resultRoi(corners=corners, sizes=sizes)
    blender = cv2.detail_MultiBandBlender()
    blender.setNumBands(max(1, int(math.log2(math.sqrt(area[2] * area[3]) * 0.05)) - 1))
    blender.prepare(area)
    for i, (corner, mask) in enumerate(zip(corners, masks)):
        image = gain.apply(i, corner, images[i], mask)
        images[i] = None
        seam = cv2.UMat.get(seams[i]) if isinstance(seams[i], cv2.UMat) else seams[i]
        seam = cv2.resize(cv2.dilate(seam, None), (mask.shape[1], mask.shape[0]), interpolation=cv2.INTER_LINEAR)
        blender.feed(image.astype(np.int16), cv2.bitwise_and(seam, mask), corner)
    panorama, mask = blender.blend(None, None)
    return np.clip(panorama, 0, 255).astype(np.uint8), (mask > 0).astype(np.uint8) * 255


def inner(mask):
    """Returns the largest rectangle (left, top, right, bottom) without empty pixels."""
    height, width = mask.shape
    step = max(1, max(height, width) // 1000)
    # Works on blocks, which only count if they are full.
    rows, columns = height // step, width // step
    full = mask[: rows * step, : columns * step].reshape(rows, step, columns, step).min(axis=(1, 3)) > 0
    best, heights = (0, 0, 0, 0, 0), np.zeros(columns, int)
    for row in range(rows):
        heights = np.where(full[row], heights + 1, 0)
        stack = []  # starts of columns with increasing heights
        for column, tall in enumerate([*heights, 0]):
            start = column
            while stack and stack[-1][1] >= tall:
                start, old = stack.pop()
                if old * (column - start) > best[0]:
                    best = (old * (column - start), start, row + 1 - old, column, row + 1)
            stack.append((start, tall))
    return [v * step for v in best[1:]]


def main():
    with open(sys.argv[1], encoding="utf-8") as file:
        request = json.load(file)
    photos = [cv2.imread(p, cv2.IMREAD_COLOR) for p in request["photos"]]
    reduced = [reduce(p) for p in photos]
    rotations, focals = align(reduced, request["focals"])
    if request["preview"]:
        photos = reduced
    missing = [i for i, r in enumerate(rotations) if r is None]
    if not missing:
        panorama, mask = compose(photos, straighten(rotations), focals)
        if request["crop"]:
            left, top, right, bottom = inner(mask)
            panorama, mask = panorama[top:bottom, left:right], mask[top:bottom, left:right]
        if mask.min() == 0:
            panorama = np.dstack([panorama, mask])
        if not cv2.imwrite(request["output"], panorama, [cv2.IMWRITE_PNG_COMPRESSION, 1]):
            sys.exit("cannot write " + request["output"])
    print(json.dumps({"missing": missing, "focals": [round(float(f) * DIAGONAL, 1) for f in focals]}))


main()
