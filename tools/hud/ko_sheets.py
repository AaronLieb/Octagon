"""Contact sheets of each KO's last frames, to check KO percents by hand.

For every stock lost in an `octagon stream test` run of a video, crops the
loser's percent up to when it vanished, 5 frames a second, one row a KO,
numbered. Write what each row's last clear percent is to a truth file (see
README.md), then `octagon stream test --truth` scores the watcher against it.

When the KO was is found from the run's reads (`octagon stream test --reads`),
not the watcher's own guess: the last frame the loser's percent shows above
5% before the stock is counted, or for a game's last stock, around then.

    .venv/bin/python ko_sheets.py vod.mp4 run-with-reads.txt out/
"""

import re
import subprocess
import sys
import tempfile
from pathlib import Path

from PIL import Image, ImageDraw

from geometry import box

PER_SHEET = 10
FRAMES = 25  # 5 s at 5 a second: 4 s up to the KO, 1 s after
BEFORE = 4.0
SCALE = 0.4

LOST = re.compile(r"^(\d+:\d\d:\d\d)\s+(left|right) lost a stock, (\d) left")
READ = re.compile(r"\{(-?\d+) (-?\d+) ")


def seconds(stamp):
    h, m, s = map(int, stamp.split(":"))
    return h * 3600 + m * 60 + s


def kos(run):
    """The KOs of a run: (number, time of the KO in seconds, side, stamp)."""
    reads = []  # (seconds, [left percent, right percent])
    lost = []
    for line in open(run):
        stamp = line.split("  ", 1)[0]
        m = LOST.match(line)
        if m:
            lost.append((m.group(1), 0 if m.group(2) == "left" else 1, m.group(3) == "0"))
            continue
        found = READ.findall(line)
        if len(found) == 2 and re.match(r"^\d+:\d\d:\d\d$", stamp):
            reads.append((seconds(stamp), [int(found[0][0]), int(found[1][0])]))
    out = []
    for stamp, side, last in lost:
        t = seconds(stamp)
        # The stock is counted at the respawn, after the KO; a game's last
        # stock when the HUD was last whole, about at it.
        lo, hi = (t - 6, t + 8) if last else (t - 12, t + 1)
        shown = [s for s, p in reads if lo <= s <= hi and p[side] > 5]
        if not last:
            shown = [s for s in shown if s <= t]
        at = (shown[-1] if shown else t) + 1 - BEFORE
        out.append((len(out) + 1, at, side, stamp))
    return out


def crops(video, at, side, tmp):
    x0, y0, x1, y1 = box("percent", side)
    w, h = x1 - x0, y1 - y0
    pattern = Path(tmp) / f"{at}_{side}_%02d.png"
    subprocess.run(
        ["ffmpeg", "-nostdin", "-loglevel", "error", "-y", "-ss", str(max(0, at)), "-i", video,
         "-t", str(FRAMES / 5), "-vf", f"fps=5,scale=1920:1080,crop={w}:{h}:{x0}:{y0},scale=iw*{SCALE}:-1",
         str(pattern)],
        check=True,
    )
    return sorted(Path(tmp).glob(f"{at}_{side}_*.png"))[:FRAMES]


def main(video, run, out):
    out = Path(out)
    out.mkdir(parents=True, exist_ok=True)
    rows = kos(run)
    with tempfile.TemporaryDirectory() as tmp:
        for start in range(0, len(rows), PER_SHEET):
            batch = rows[start:start + PER_SHEET]
            images = [(row, [Image.open(p).convert("RGB") for p in crops(video, row[1], row[2], tmp)]) for row in batch]
            cw, ch = images[0][1][0].size
            label = 150
            sheet = Image.new("RGB", (label + cw * FRAMES, ch * len(images)), "black")
            draw = ImageDraw.Draw(sheet)
            for i, ((n, _, side, stamp), frames) in enumerate(images):
                draw.text((4, i * ch + 6), f"#{n}", fill="yellow", font_size=22)
                draw.text((4, i * ch + 30), f"{stamp} {'LR'[side]}", fill="white", font_size=16)
                for j, f in enumerate(frames):
                    sheet.paste(f, (label + j * cw, i * ch))
            name = out / f"ko-{start // PER_SHEET + 1:02d}.png"
            sheet.save(name)
            print(name)


if __name__ == "__main__":
    main(*sys.argv[1:4])
