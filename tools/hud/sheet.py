"""Contact sheets: grids of numbered crops, to label many at a glance.

    python sheet.py DATA_DIR KIND IDS_FILE OUT_DIR [--cols 8 --rows 10]

IDS_FILE lists crop ids, one a line, each optionally followed by a comma and
a label to print on its crop. Each sheet is OUT_DIR/<kind>_<n>.png,
and OUT_DIR/<kind>_<n>.txt lists its ids in order, so labels typed in the
same order can be matched back to the crops.
"""

import argparse
from pathlib import Path

import cv2
import numpy as np

SIZES = {"percent": (180, 81), "stocks": (180, 56), "name": (192, 26)}


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("data", type=Path)
    ap.add_argument("kind")
    ap.add_argument("ids", type=Path)
    ap.add_argument("out", type=Path)
    ap.add_argument("--cols", type=int, default=8)
    ap.add_argument("--rows", type=int, default=10)
    args = ap.parse_args()

    rows = [line.strip().split(",", 1) for line in args.ids.read_text().splitlines() if line.strip()]
    ids = [r[0] for r in rows]
    labels = {r[0]: r[1] for r in rows if len(r) > 1}
    w, h = SIZES[args.kind]
    per = args.cols * args.rows
    args.out.mkdir(parents=True, exist_ok=True)
    for s in range(0, len(ids), per):
        chunk = ids[s:s + per]
        sheet = np.full((args.rows * (h + 18), args.cols * (w + 6), 3), 40, np.uint8)
        for i, crop_id in enumerate(chunk):
            img = cv2.imread(str(args.data / args.kind / f"{crop_id}.png"))
            r, c = divmod(i, args.cols)
            y, x = r * (h + 18), c * (w + 6)
            sheet[y + 16:y + 16 + h, x:x + w] = cv2.resize(img, (w, h))
            cv2.putText(sheet, str(i), (x + 2, y + 13), cv2.FONT_HERSHEY_SIMPLEX, 0.45, (0, 255, 255), 1, cv2.LINE_AA)
            if crop_id in labels:
                cv2.putText(sheet, labels[crop_id], (x + 40, y + 13), cv2.FONT_HERSHEY_SIMPLEX, 0.5, (80, 255, 80), 1, cv2.LINE_AA)
        n = s // per
        cv2.imwrite(str(args.out / f"{args.kind}_{n:02d}.png"), sheet)
        (args.out / f"{args.kind}_{n:02d}.txt").write_text("\n".join(chunk) + "\n")
    print(f"{(len(ids) + per - 1) // per} sheets")


if __name__ == "__main__":
    main()
