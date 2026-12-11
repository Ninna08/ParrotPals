"""Cut the cockatiel sheet into aligned frames -> assets/atlas.png + frames_gen.go"""
import sys, os; sys.path.insert(0, os.path.dirname(__file__))
from segment import *
from PIL import ImageDraw

im, a, lab, rows, blobs = segment()

def cut(r, j):
    i, sz, s = rows[r][j]
    ys, xs = s
    y0, y1 = max(ys.start-3, 0), min(ys.stop+3, a.shape[0])
    x0, x1 = max(xs.start-3, 0), min(xs.stop+3, a.shape[1])
    crop = a[y0:y1, x0:x1].copy()
    own = ndimage.binary_dilation(lab[y0:y1, x0:x1] == i, iterations=2)
    other = (lab[y0:y1, x0:x1] != 0) & (lab[y0:y1, x0:x1] != i)
    crop[~own | other] = 0
    al = crop[:, :, 3].astype(float)
    al = np.clip((al - 28) * 255.0 / (232 - 28), 0, 255)   # drop haze, solidify body
    crop[:, :, 3] = al.astype(np.uint8)
    crop[crop[:, :, 3] == 0] = 0
    yy, xx = np.nonzero(crop[:, :, 3])
    return crop[yy.min():yy.max()+1, xx.min():xx.max()+1]

def cheek(f):
    r, g, b, al = [f[:, :, k].astype(int) for k in range(4)]
    m = (al > 200) & (r > 190) & (g > 70) & (g < 150) & (b < 90) & (r - g > 75)
    m[int(f.shape[0]*0.72):] = False
    l, n = ndimage.label(m)
    assert n, "no cheek"
    k = 1 + int(np.argmax(ndimage.sum(m, l, range(1, n+1))))
    cy, cx = ndimage.center_of_mass(l == k)
    return cx, cy

def feet_x(f):
    r, g, b, al = [f[:, :, k].astype(int) for k in range(4)]
    h = f.shape[0]
    m = (al > 150) & (r > 100) & (r - g > 25) & (g - b > -25)
    m[:h-9] = False
    xx = np.nonzero(m)[1]
    if len(xx) < 4:
        return cheek(f)[0] - 14
    return (np.percentile(xx, 5) + np.percentile(xx, 95)) / 2

def close_eye(f):
    f = f.copy()
    cx, cy = cheek(f)
    r, g, b, al = [f[:, :, k].astype(int) for k in range(4)]
    dark = (al > 200) & (r < 75) & (g < 70) & (b < 75)
    x0, x1 = int(cx)-4, min(int(cx)+13, f.shape[1])
    y0, y1 = max(int(cy)-14, 0), int(cy)+3
    l, n = ndimage.label(dark[y0:y1, x0:x1])
    best = None
    for k in range(1, n+1):
        yy, xx = np.nonzero(l == k)
        w, h = np.ptp(xx)+1, np.ptp(yy)+1
        if 8 <= len(yy) <= 90 and w <= 11 and h <= 11:
            score = len(yy) - 2*abs(xx.mean()+x0-(cx+4)) - 2*abs(yy.mean()+y0-(cy-8))
            if best is None or score > best[0]:
                best = (score, yy+y0, xx+x0)
    if not best:
        print("  (no open eye found)", f.shape); return f
    _, yy, xx = best
    m = np.zeros(dark.shape, bool); m[yy, xx] = True
    m = ndimage.binary_dilation(ndimage.binary_fill_holes(m), iterations=1)
    ring = ndimage.binary_dilation(m, iterations=3) & ~m
    skin = ring & (r > 180) & (g > 140) & (al > 200)
    col = np.median(f[skin][:, :3], axis=0) if skin.sum() > 3 else np.array([245, 205, 70])
    glint = ndimage.binary_dilation(m, iterations=2) & (r > 200) & (g > 200) & (b > 170)
    m = m | glint
    f[m, :3] = col.astype(np.uint8)
    ex, ey = xx.mean(), yy.mean()
    hw = max((np.ptp(xx)+1)/2.0, 3.0)
    S = 4
    big = Image.new('L', (f.shape[1]*S, f.shape[0]*S), 0)
    d = ImageDraw.Draw(big)
    pts = [((ex+0.5 + hw*t)*S, (ey+0.5 + 1.4*(1-t*t) - 0.5)*S) for t in np.linspace(-1, 1, 13)]
    d.line(pts, fill=255, width=int(1.6*S), joint='curve')
    cov = np.array(big.resize((f.shape[1], f.shape[0]), Image.BOX)).astype(float)/255
    ink = np.array([45, 28, 28])
    f[:, :, :3] = (f[:, :, :3]*(1-cov[..., None]) + ink*cov[..., None]).astype(np.uint8)
    return f

# animation name -> (frames per bird as (row, col)), alignment mode
def seq(row, *cols): return [(row, c) for c in cols]
ANIMS = {
    #            lutino (yellow)                     grey
    'idle':    (seq(0, 0),                           seq(14, 0),                    'ground'),
    'look':    (seq(0, 6, 10),                       seq(14, 5, 9),                 'ground'),
    'walk':    (seq(6, 12, 2, 11, 6),                seq(14, 0, 6, 7, 2),           'ground'),
    'run':     (seq(2, 5, 7, 8, 9, 10, 11),          seq(10, 5, 7, 8, 9, 10, 11),   'ground'),
    'crouch':  (seq(3, 2),                           seq(11, 4),                    'ground'),
    'fly':     (seq(5, 10, 1, 7, 8, 7, 1),           seq(13, 10, 1, 7, 8, 7, 1),    'air'),
    'settle':  (seq(3, 0, 1, 4, 8),                  seq(11, 0, 11, 12) + seq(12, 1), 'ground'),
    'sleep':   (seq(4, 8),                           seq(12, 6),                    'ground'),
    'stretch': (seq(7, 3, 7, 10, 11),                [(10, 1), (13, 7), (13, 3), (13, 4)], 'ground'),
    'play':    (seq(7, 4, 6, 10, 7),                 seq(13, 3, 0, 4, 7),           'ground'),
    'preen':   (seq(6, 0, 1),                        seq(14, 0, 2),                 'ground'),
    'peck':    (seq(2, 1, 3),                        seq(10, 0, 1),                 'ground'),
    'happy':   (seq(7, 11, 10),                      seq(13, 3, 4),                 'ground'),
}
BLINK = {'idle', 'preen'}          # painted-eyelid variants
CLOSE_ALWAYS = {1: {'sleep', 'preen', 'happy'}, 0: set()}

frames, table = [], []   # frames: images ; table: dict per bird anim->[ids]
def add(f, ax, ay):
    frames.append((f, ax, ay)); return len(frames)-1

for bird in range(2):
    base = cut(*ANIMS['idle'][bird][0])
    bcx, bcy = cheek(base)
    base_dx = bcx - feet_x(base)            # head position relative to feet
    base_dy = base.shape[0] - bcy
    anims = {}
    for name, spec in ANIMS.items():
        refs, mode = spec[bird], spec[2]
        fs = [cut(*rc) for rc in refs]
        if name in CLOSE_ALWAYS[bird]:
            fs = [close_eye(f) for f in fs]
        if mode == 'air':
            dx = base_dx
        else:
            dx = float(np.mean([cheek(f)[0] - feet_x(f) for f in fs]))
        ids = []
        for f in fs:
            cx, cy = cheek(f)
            ax = cx - dx
            ay = cy + base_dy if mode == 'air' else f.shape[0]
            ids.append(add(f, int(round(ax)), int(round(ay))))
        anims[name] = ids
    anims['blink'] = []
    f = close_eye(base)
    anims['blink'].append(add(f, int(round(bcx - base_dx)), base.shape[0]))
    table.append(anims)

# pack
W = 1024
x = y = rowh = 0
pos = []
for f, ax, ay in frames:
    h, w = f.shape[:2]
    if x + w + 2 > W: x, y, rowh = 0, y + rowh + 2, 0
    pos.append((x, y, w, h)); x += w + 2; rowh = max(rowh, h)
atlas = np.zeros((y+rowh+2, W, 4), np.uint8)
for (f, _, _), (x, y, w, h) in zip(frames, pos):
    atlas[y:y+h, x:x+w] = f
os.makedirs('ParrotPals/assets', exist_ok=True)
Image.fromarray(atlas).save('ParrotPals/assets/atlas.png', optimize=True)
with open('ParrotPals/frames_gen.go', 'w') as g:
    g.write('// Code generated by tools/extract.py. DO NOT EDIT.\n\npackage main\n\n')
    g.write('var frameRects = []frameRect{\n')
    for (f, ax, ay), (x, y, w, h) in zip(frames, pos):
        g.write(f'\t{{{x}, {y}, {w}, {h}, {ax}, {ay}}},\n')
    g.write('}\n\nvar animTable = [2]map[string][]int{\n')
    for t in table:
        g.write('\t{\n')
        for k, v in t.items():
            g.write(f'\t\t"{k}": {{{", ".join(map(str, v))}}},\n')
        g.write('\t},\n')
    g.write('}\n')

# preview sheet for checking
cell = 150
names = list(table[0])
prev = Image.new('RGBA', (cell*7, 120*len(names)*2), (60, 90, 140, 255))
d = ImageDraw.Draw(prev)
for b in range(2):
    for n, name in enumerate(names):
        y = (b*len(names)+n)*120
        d.text((3, y+3), name, fill='white')
        for j, i in enumerate(table[b][name]):
            f, ax, ay = frames[i]
            ox, oy = j*cell + 80 - ax, y + 108 - ay
            prev.alpha_composite(Image.fromarray(f), (max(ox, 0), max(oy, 0)))
            d.line([(j*cell+80, y+108), (j*cell+80, y+115)], fill='red')
prev.save('work/preview.png')
print(len(frames), 'frames, atlas', atlas.shape)
