"""Made-up names in the VS screen's style, as names.find crops them: names of
fighters, Miis' four digits, or any letters, in heavy fonts this Mac has. With
them the reader learns letters the VODs don't show."""
import random, string
import numpy as np, cv2
from PIL import Image, ImageDraw, ImageFont
import names
from names import NAMES

F = '/System/Library/Fonts/'; S = F + 'Supplemental/'
FONTS = [(S + 'Arial Black.ttf', 0), (S + 'Arial Bold.ttf', 0), (S + 'Arial Narrow Bold.ttf', 0),
         (S + 'Impact.ttf', 0), (S + 'Verdana Bold.ttf', 0), (S + 'Tahoma Bold.ttf', 0), (S + 'Trebuchet MS Bold.ttf', 0),
         (S + 'DIN Condensed Bold.ttf', 0), (S + 'DIN Alternate Bold.ttf', 0), (S + 'Futura.ttc', 2), (S + 'Futura.ttc', 4),
         (F + 'Avenir Next.ttc', 0), (F + 'Avenir Next.ttc', 8), (F + 'Avenir Next Condensed.ttc', 0), (F + 'Avenir Next Condensed.ttc', 8),
         (F + 'HelveticaNeue.ttc', 1), (F + 'HelveticaNeue.ttc', 4), (F + 'HelveticaNeue.ttc', 9), (F + 'Helvetica.ttc', 1),
         (S + 'GillSans.ttc', 1), (S + 'GillSans.ttc', 6)]
_fonts = {}

def font(i):
    if i not in _fonts:
        path, idx = FONTS[i]
        try:
            _fonts[i] = ImageFont.truetype(path, 120, index=idx)
        except OSError:
            _fonts[i] = ImageFont.truetype(path, 120)
    return _fonts[i]

def word():
    """A name: one of the fighters', or letters, as a Mii's name could be."""
    r = random.random()
    if r < 0.15:  # a Mii, named for its special moves
        return ''.join(random.choice('1234') for _ in range(4))
    if r < 0.55:
        n = random.choice(NAMES)
        return random.choice([n] + n.split(' ')) if ' ' in n and random.random() < 0.5 else n
    k = random.randint(2, 11)
    s = ''.join(random.choice(string.ascii_uppercase) for _ in range(k))
    if random.random() < 0.3:
        i = random.randint(1, k - 1)
        s = s[:i] + random.choice([' ', '.', '-', ' & ', '. ']) + s[i:]
    return s.strip()

LONG = [n for n in NAMES if ' ' in n]


def long_name():
    """A fighter's name of two words or more on two lines, split between
    words, as Ultimate wraps them (ZERO SUIT / SAMUS)."""
    words = random.choice(LONG).split(' ')
    k = random.randint(1, len(words) - 1)
    return [' '.join(words[:k]), ' '.join(words[k:])]


def render(text):
    """White letters, outlined, slanted, on transparent: an RGBA array."""
    f = font(random.randrange(len(FONTS)))
    l, t, r, b = f.getbbox(text)
    img = Image.new('L', (r - l + 80, b - t + 40), 0)
    ImageDraw.Draw(img).text((40 - l, 20 - t), text, font=f, fill=255)
    a = np.array(img)
    shear = random.uniform(0.05, 0.3)
    h, w = a.shape
    m = np.float32([[1, -shear, shear * h], [0, 1, 0]])
    a = cv2.warpAffine(a, m, (w + int(shear * h), h))
    ys, xs = np.nonzero(a > 30)
    return a[ys.min():ys.max() + 1, xs.min():xs.max() + 1]

def background(h, w):
    base = np.random.randint(0, 25)
    img = np.full((h, w, 3), base, np.float32)
    img += np.linspace(0, np.random.randint(0, 20), w)[None, :, None]
    if random.random() < 0.5:  # the series emblem, in the player's colour
        c = (40, 40, 160) if random.random() < 0.5 else (170, 90, 30)
        cx, cy, rr = random.randint(0, w), random.randint(0, h), random.randint(10, 40)
        cv2.circle(img, (cx, cy), rr, c, random.choice([-1, 6]))
    for _ in range(random.randint(0, 8)):  # embers
        cv2.circle(img, (random.randint(0, w), random.randint(0, h)), random.randint(1, 2), (90, 170, 250), -1)
    return img

def place(frame, a, px, py):
    """Draws white letters a (0..1) with a dark outline at px, py."""
    region = frame[py:py + a.shape[0], px:px + a.shape[1]]
    a = a[:region.shape[0], :region.shape[1]]
    outline = cv2.dilate(a, np.ones((3, 3)))
    region *= (1 - outline[..., None] * 0.9)
    region += a[..., None] * random.uniform(225, 255)


def scale(a, th, max_w):
    tw = a.shape[1] * th / a.shape[0] * random.uniform(0.75, 1.25)
    tw = min(tw, max_w - random.uniform(0, 30))
    return cv2.resize(a, (max(4, int(tw)), int(th)), interpolation=cv2.INTER_AREA)


def sample():
    """[(line, text)] as names.find crops them, or None if it doesn't find them all.
    Small letters come in two lines, as Ultimate wraps long names."""
    W, H = 960, 540
    X0, Y0, X1, Y1 = names.box(0, W, H)
    bw, bh = X1 - X0, Y1 - Y0
    # Only the name's box is drawn: names.find looks at nothing else.
    frame = background(bh, bw)
    x0, y0, x1, y1 = 0, 0, bw, bh
    if random.random() < 0.6:
        th = random.uniform(names.ONE_LINE * H + 1, 36)
        texts = [word()]
        m = int(th * 0.2) + 1
        a = scale(render(texts[0]).astype(np.float32) / 255, th, bw - 2 * th)
        place(frame, a, x0 + random.randint(m, max(m, bw - a.shape[1] - m)), y0 + random.randint(m, max(m, bh - a.shape[0] - m)))
    else:
        th = random.uniform(names.MIN_LINE * H + 2, names.ONE_LINE * H - 2)
        texts = long_name() if random.random() < 0.3 else [word(), word()]
        gap = int(th * random.uniform(0.15, 0.35))
        top = y0 + max(2, (bh - 2 * int(th) - gap) // 2 + random.randint(-3, 3))
        cx = x0 + bw // 2 + random.randint(-40, 40)
        for k, t in enumerate(texts):
            a = scale(render(t).astype(np.float32) / 255, th, bw - 2 * th)
            px = min(max(x0 + 2, cx - a.shape[1] // 2), x1 - a.shape[1] - 2)
            place(frame, a, px, top + k * (int(th) + gap))
    frame = np.clip(frame, 0, 255)
    if random.random() < 0.5:
        frame = cv2.GaussianBlur(frame, (0, 0), random.uniform(0.3, 0.9))
    frame += np.random.normal(0, random.uniform(0, 6), frame.shape)
    frame = np.clip(frame, 0, 255).astype(np.uint8)
    if random.random() < 0.5:
        ok, enc = cv2.imencode('.jpg', frame, [cv2.IMWRITE_JPEG_QUALITY, random.randint(40, 90)])
        frame = cv2.imdecode(enc, cv2.IMREAD_COLOR)
    full = np.zeros((H, W, 3), np.uint8)
    full[Y0:Y1, X0:X1] = frame
    ls = names.find(full, 0)
    if len(ls) != len(texts):
        return None
    return list(zip(ls, texts))


if __name__ == '__main__':
    random.seed(0); np.random.seed(0)
    out, tries = [], 0
    while len(out) < 40:
        tries += 1
        s = sample()
        if s: out += s
    print('found', len(out), 'lines in', tries, 'tries')
    ims = [cv2.resize(l, (int(32 * l.shape[1] / l.shape[0]), 32)) for l, _ in out]
    w = max(i.shape[1] for i in ims)
    cv2.imwrite('synth.png', np.vstack([np.pad(i, ((1, 1), (0, w - i.shape[1])), constant_values=128) for i in ims]))
    print([t for _, t in out])


def _many(args):
    seed, n = args
    random.seed(seed); np.random.seed(seed)
    out = []
    while len(out) < n:
        for line, text in sample() or []:
            out.append((names.scaled(line), text.replace('É', 'E')))
    return out


def many(n, seed=0, procs=8):
    """n made-up lines, made in parallel."""
    from multiprocessing import Pool
    with Pool(procs) as p:
        parts = p.map(_many, [(seed * 1000 + i, n // procs) for i in range(procs)])
    return [x for part in parts for x in part]
