"""Labelled lines of fighters' names from a VOD, for names_train.py.

    octagon stream test vod.mp4 | grep "game started" | cut -c1-8 > $D/starts.txt
    python names_label.py vod.mp4 $D

Takes the 12 s before each game start in $D/starts.txt (H:MM:SS a line) at
5 frames a second, and reads both names on each with Apple Vision
(.vision_ocr). Each side of each game gets the fighter Vision reads most,
written to $D/names/games.tsv: check it, and correct it by hand where it is
wrong, then run this again with --keep to use it. A name Ultimate writes on
two lines is told apart from a name that is one of its words (FALCO, CAPTAIN
FALCON) by its lines, and split where the lines' widths say (ZERO SUIT /
SAMUS). Lines where Vision doesn't read the game's fighter
are labelled '?' and not trained on.

Writes $D/names/lines/*.png and $D/names/labels.csv: id,label,game.
"""
import argparse, collections, csv, os, subprocess, sys
from pathlib import Path
import cv2, numpy as np
import names

SECONDS, FPS = 12, 5


def clock(s):
    parts = [int(p) for p in s.split(':')]
    return sum(p * 60 ** i for i, p in enumerate(reversed(parts)))


def frames(vod, starts, out):
    """The top of each frame before each game, full size: out/g00_01.png..."""
    out.mkdir(parents=True, exist_ok=True)
    for i, t in enumerate(starts):
        if any(out.glob(f'g{i:02d}_*.png')):
            continue
        subprocess.run(['ffmpeg', '-nostdin', '-loglevel', 'error', '-ss', str(t - SECONDS), '-i', vod, '-t', str(SECONDS),
                        '-vf', f'fps={FPS},crop=1920:160:0:0,scale=1920:160', str(out / f'g{i:02d}_%02d.png')], check=True)


def small(path):
    """A frame as the watcher takes it: 960x540, the top filled in."""
    full = np.zeros((1080, 1920, 3), np.uint8)
    full[:160] = cv2.imread(str(path))
    return cv2.resize(full, (960, 540), interpolation=cv2.INTER_AREA)


def vision(frames_dir, d):
    """Vision's read of each side of each frame: {(frame, side): text}."""
    halves = d / 'halves'
    halves.mkdir(exist_ok=True)
    for p in frames_dir.glob('*.png'):
        im = cv2.imread(str(p))
        for side in (0, 1):
            x0, _, x1, _ = names.box(side, 1920, 1080)
            cv2.imwrite(str(halves / f'{p.stem}_{side}.png'), im[:, x0:x1])
    tool = Path(__file__).parent / '.vision_ocr'
    out = subprocess.run([str(tool), str(halves)], check=True, capture_output=True, text=True).stdout
    reads = {}
    for line in out.splitlines():
        id, text, _ = line.split('\t')
        frame, side = id.rsplit('_', 1)
        reads[(frame, int(side))] = text
    return reads


def fighter(texts, line_counts):
    """The fighter Vision reads most in a side's texts, with line_counts the
    number of lines found on each frame."""
    votes = collections.Counter()
    for t in texts:
        n, d = names.match(t)
        if n and d <= max(1, len(n) // 4):
            votes[n] += 1
    if not votes:
        return '?'
    best = votes.most_common(1)[0][0]
    two = sum(c == 2 for c in line_counts) > sum(c == 1 for c in line_counts)
    if two and ' ' not in best:
        # Vision read one line of a name on two: the name with that word.
        words = [n for n in names.NAMES if ' ' in n and any(names.lev(names.letters(w), names.letters(best)) <= 1 for w in n.split())]
        if words:
            best = max(words, key=lambda n: sum(any(names.lev(names.letters(t), names.letters(w)) <= 1 for w in n.split()) for t in texts))
    return best


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('vod')
    ap.add_argument('data')
    ap.add_argument('--keep', action='store_true', help='keep games.tsv as corrected by hand')
    args = ap.parse_args()
    d = Path(args.data) / 'names'
    starts = [clock(l) for l in open(Path(args.data) / 'starts.txt').read().split()]
    frames(args.vod, starts, d / 'frames')
    reads = vision(d / 'frames', d)
    found = {}
    for p in sorted((d / 'frames').glob('*.png')):
        f = small(p)
        for side in (0, 1):
            found[(p.stem, side)] = names.find(f, side)

    games_tsv = d / 'games.tsv'
    if args.keep:
        games = {g: [a, b] for g, a, b in csv.reader(open(games_tsv), delimiter='\t')}
    else:
        games = {}
        for i in range(len(starts)):
            g = f'g{i:02d}'
            # Only frames showing the banner count: the character select screen has names too.
            games[g] = [fighter([t for (f, s), t in reads.items() if f.startswith(g + '_') and s == side and found.get((f, s))],
                                [len(ls) for (f, s), ls in found.items() if f.startswith(g + '_') and s == side]) for side in (0, 1)]
        with open(games_tsv, 'w') as fh:
            csv.writer(fh, delimiter='\t', lineterminator='\n').writerows([g] + v for g, v in games.items())

    (d / 'lines').mkdir(exist_ok=True)
    rows, stats = [], collections.Counter()
    for (frame, side), ls in sorted(found.items()):
        name = games[frame.split('_')[0]][side]
        if not ls or name == '?':
            continue
        words = name.split(' ')
        if len(ls) == 1:
            labels = [name]
        elif len(ls) == 2 and len(words) >= 2:
            labels = names.wrap(name, ls[0].shape[1] / max(1, ls[1].shape[1]))
        else:
            stats['lines, split unknown'] += 1
            continue
        v = reads.get((frame, side), '')
        ok = bool(v) and (names.match(v)[0] == name or any(names.lev(names.letters(v), names.letters(w)) <= 1 for w in words if len(w) > 2))
        stats['labelled' if ok else 'doubtful'] += 1
        for k, (crop, label) in enumerate(zip(ls, labels)):
            id = f'{frame}_{side}_{k}'
            cv2.imwrite(str(d / 'lines' / f'{id}.png'), crop)
            rows.append((id, label if ok else '?', frame.split('_')[0]))
    with open(d / 'labels.csv', 'w') as fh:
        csv.writer(fh, lineterminator='\n').writerows(rows)
    print(dict(stats), 'games in', games_tsv)


if __name__ == '__main__':
    main()
