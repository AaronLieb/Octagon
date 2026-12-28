"""The fighters' names on the VS screen before a game: where they are, and
how a line of one becomes the reader's input, exactly as hud/names.go does
it. Change both together.
"""
import math
import numpy as np

# Each side's name box in a 1920x1080 frame; the right one is OFFSET further.
BOX = (120, 20, 900, 140)  # x0, y0, x1, y1
OFFSET = 970
WHITE = 190            # min(R, G, B) of the letters
ROW_FILL = 0.04        # a row of text is at least this much white
MIN_LINE = 0.022       # a line is at least this much of the frame's height
ONE_LINE = 0.055       # a name on one line is at least this high, one on two less
HEIGHT = 32            # lines are scaled to this height for the reader
MAX_WIDTH = 480
DARK = 80              # max(R, G, B) of the banner behind the letters
MIN_DARK = 0.6         # at least this much of what isn't letters is banner
MAX_LETTERS = 0.6      # letters are at most this much of a line


def box(side, w, h):
    x0, y0, x1, y1 = BOX
    x0 += OFFSET * side; x1 += OFFSET * side
    sx, sy = w / 1920, h / 1080
    return round(x0 * sx), round(y0 * sy), round(x1 * sx), round(y1 * sy)


def runs(flags, gap):
    """Runs of True in flags, joining runs less than gap apart: [(start, end)]."""
    out = []
    for i, f in enumerate(flags):
        if not f:
            continue
        if out and i - out[-1][1] <= gap:
            out[-1][1] = i + 1
        else:
            out.append([i, i + 1])
    return out


def find(frame, side):
    """The lines of one side's name, as grayscale crops (whiteness, 0..255), or
    [] if it doesn't look like the VS screen. frame is BGR or RGB, HxWx3."""
    H, W = frame.shape[:2]
    x0, y0, x1, y1 = box(side, W, H)
    white = frame[y0:y1, x0:x1].min(axis=2)
    mask = white >= WHITE
    bw = x1 - x0
    rows = runs(mask.sum(axis=1) >= ROW_FILL * bw, 2)
    rows = [r for r in rows if r[1] - r[0] >= MIN_LINE * H]
    if not 1 <= len(rows) <= 2:
        return []
    # Long names take two lines of smaller letters: one small line alone is half a name.
    tall = [r[1] - r[0] >= ONE_LINE * H for r in rows]
    if tall != [True] and tall != [False, False]:
        return []
    out = []
    for r0, r1 in rows:
        lh = r1 - r0
        cols = runs(mask[r0:r1].sum(axis=0) >= 1, lh)
        mass = [mask[r0:r1, c0:c1].sum() for c0, c1 in cols]
        c0, c1 = cols[int(np.argmax(mass))]
        py, px = round(lh * 0.1), round(lh * 0.15)
        ya, yb, xa, xb = max(0, r0 - py), min(white.shape[0], r1 + py), max(0, c0 - px), min(bw, c1 + px)
        crop = frame[y0 + ya:y0 + yb, x0 + xa:x0 + xb]
        letters = mask[ya:yb, xa:xb]
        dark = (crop.max(axis=2) < DARK) & ~letters
        if letters.sum() > MAX_LETTERS * letters.size or dark.sum() < MIN_DARK * (~letters).sum():
            return []
        out.append(white[ya:yb, xa:xb])
    return out


def width(line):
    """The width a line is scaled to, at HEIGHT high."""
    h, w = line.shape
    return max(HEIGHT // 2, min(MAX_WIDTH, round(w * HEIGHT / h)))


def scaled(line):
    """A line as the reader's input: HEIGHT high, 0..1."""
    return (area(line, width(line), HEIGHT) / 255).astype(np.float32)


# Scaling, as areaWeights in hud/resize.go.
def _weights(m, n):
    """As areaWeights in hud/resize.go: for each of n outputs, (source, share)."""
    scale = m / n
    out = []
    for o in range(n):
        lo, hi = o * scale, (o + 1) * scale
        row = []
        i = int(lo)
        while i < m and i < hi:
            cover = min(hi, i + 1) - max(lo, i)
            if cover > 1e-9:
                row.append((i, cover / scale))
            i += 1
        out.append(row)
    return out

def matrix(m, n):
    a = np.zeros((n, m))
    for o, row in enumerate(_weights(m, n)):
        for i, w in row:
            a[o, i] = w
    return a

def area(img, w, h):
    """Scales a 2D image to w x h as hud/resize.go does."""
    return matrix(img.shape[0], h) @ img.astype(np.float64) @ matrix(img.shape[1], w).T


# The names Ultimate shows, as in characters/screen.go (Roy, ambiguous, is in
# for reading; the Go side doesn't report it).
def wrap(name, ratio):
    """A long name's two lines, split between words where the first line's
    width over the second's comes nearest ratio (ZERO SUIT / SAMUS)."""
    words = name.split(' ')
    splits = [(' '.join(words[:k]), ' '.join(words[k:])) for k in range(1, len(words))]
    return list(min(splits, key=lambda s: abs(math.log(max(1, len(s[0])) / max(1, len(s[1]))) - math.log(max(ratio, 1e-3)))))


NAMES = """MARIO|DONKEY KONG|LINK|SAMUS|DARK SAMUS|YOSHI|KIRBY|FOX|PIKACHU|LUIGI|NESS|CAPTAIN FALCON|JIGGLYPUFF|PEACH|DAISY|BOWSER|ICE CLIMBERS|SHEIK|ZELDA|DR. MARIO|PICHU|FALCO|MARTH|LUCINA|YOUNG LINK|GANONDORF|MEWTWO|ROY|CHROM|MR. GAME & WATCH|META KNIGHT|PIT|DARK PIT|ZERO SUIT SAMUS|WARIO|SNAKE|IKE|POKEMON TRAINER|DIDDY KONG|LUCAS|SONIC|KING DEDEDE|OLIMAR|ALPH|LUCARIO|R.O.B.|TOON LINK|WOLF|VILLAGER|MEGA MAN|WII FIT TRAINER|ROSALINA & LUMA|LITTLE MAC|GRENINJA|PALUTENA|PAC-MAN|ROBIN|SHULK|BOWSER JR.|LARRY|WENDY|IGGY|MORTON|LEMMY|LUDWIG|DUCK HUNT|RYU|KEN|CLOUD|CORRIN|BAYONETTA|INKLING|RIDLEY|SIMON|RICHTER|KING K. ROOL|ISABELLE|INCINEROAR|PIRANHA PLANT|JOKER|HERO|BANJO & KAZOOIE|TERRY|BYLETH|MIN MIN|STEVE|ALEX|ZOMBIE|ENDERMAN|SEPHIROTH|PYRA|MYTHRA|KAZUYA|SORA""".split("|")

def letters(s):
    return "".join(c for c in s.upper().replace("É", "E") if c.isalnum())

def lev(a, b):
    prev = list(range(len(b) + 1))
    for i, ca in enumerate(a, 1):
        cur = [i]
        for j, cb in enumerate(b, 1):
            cur.append(min(prev[j] + 1, cur[j - 1] + 1, prev[j - 1] + (ca != cb)))
        prev = cur
    return prev[-1]

def match(text):
    t = letters(text)
    if not t:
        return None, 99
    best = min(NAMES, key=lambda n: lev(t, letters(n)))
    return best, lev(t, letters(best))
