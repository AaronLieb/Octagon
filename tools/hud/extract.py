"""Cuts the HUD out of a VOD, for labelling and training.

    python extract.py VIDEO OUT_DIR [--fps 2] [--start S] [--end S]

Writes OUT_DIR/<kind>/<video>_<time>_<player>.png for each kind of box, and
OUT_DIR/frames.csv with one row per frame and player. Decoding is done by
ffmpeg, which is much faster than OpenCV at skipping frames.
"""

import argparse
import csv
import subprocess
from pathlib import Path

import cv2
import numpy as np

import geometry

KINDS = ("percent", "stocks", "name")


def frames(video, fps, start, end):
    """Yields (seconds, frame) at fps frames a second, decoded by ffmpeg at 1080p."""
    cmd = ["ffmpeg", "-loglevel", "error", "-hwaccel", "videotoolbox"]
    if start:
        cmd += ["-ss", str(start)]
    cmd += ["-i", str(video)]
    if end:
        cmd += ["-t", str(end - (start or 0))]
    cmd += ["-vf", f"fps={fps},scale=1920:1080", "-f", "rawvideo", "-pix_fmt", "bgr24", "-"]
    size = 1920 * 1080 * 3
    with subprocess.Popen(cmd, stdout=subprocess.PIPE) as proc:
        i = 0
        while True:
            buf = proc.stdout.read(size)
            if len(buf) < size:
                break
            yield (start or 0) + i / fps, np.frombuffer(buf, np.uint8).reshape(1080, 1920, 3)
            i += 1


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("video", type=Path)
    ap.add_argument("out", type=Path)
    ap.add_argument("--fps", type=float, default=2)
    ap.add_argument("--start", type=float, default=0)
    ap.add_argument("--end", type=float, default=0)
    args = ap.parse_args()

    for kind in KINDS:
        (args.out / kind).mkdir(parents=True, exist_ok=True)
    stem = args.video.stem.split(".")[0]
    new = not (args.out / "frames.csv").exists()
    with open(args.out / "frames.csv", "a", newline="") as f:
        out = csv.writer(f)
        if new:
            out.writerow(["id", "video", "time", "player"])
        n = 0
        for t, frame in frames(args.video, args.fps, args.start, args.end):
            for player in (0, 1):
                name = f"{stem}_{t:08.1f}_{player}"
                for kind in KINDS:
                    cv2.imwrite(str(args.out / kind / f"{name}.png"), geometry.crop(frame, kind, player))
                out.writerow([name, stem, f"{t:.1f}", player])
            n += 1
            if n % 600 == 0:
                print(f"{t / 60:.0f} min")
    print(f"{n} frames")


if __name__ == "__main__":
    main()
