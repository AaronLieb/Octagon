"""Trains a HUD reader on labelled crops.

    python train.py percent|stocks DATA_DIR... [--epochs 60] [--out models/] [--all]

Labels are DATA_DIR/labels/<kind>.csv: id,label. A label of '?' means unsure
and is skipped. Whole 5-minute stretches of each video are held out to
measure the model, so that neighbouring frames of the same moment can't make
it look better than it is. Once that's measured, --all trains the model to
ship on everything.
"""

import argparse
import csv
import random
import zlib
from pathlib import Path

import cv2
import numpy as np
import torch
from torch import nn

import model

HOLD_OUT_EVERY = 5  # every 5th 5-minute stretch of each video is for testing


def load(data, kind):
    """The labelled crops in a data directory: (directory, id, label)."""
    rows = []
    with open(data / "labels" / f"{kind}.csv") as f:
        for r in csv.DictReader(f):
            if r["label"] != "?":
                rows.append((data, r["id"], r["label"]))
    return rows


def held_out(crop_id):
    # ids are <video>_<seconds>_<player>. Which stretches are held out turns
    # with the video, so that short videos, a set each, are held out too.
    video, seconds, _ = crop_id.rsplit("_", 2)
    return (int(float(seconds) // 300) + zlib.crc32(video.encode())) % HOLD_OUT_EVERY == HOLD_OUT_EVERY - 1


def augment(img, rng):
    """Shake, scale, blur and recolour a crop as the game and stream do."""
    h, w = img.shape[:2]
    s = rng.uniform(0.92, 1.08)
    dx, dy = rng.uniform(-0.04, 0.04) * w, rng.uniform(-0.06, 0.06) * h
    m = np.float32([[s, 0, (1 - s) * w / 2 + dx], [0, s, (1 - s) * h / 2 + dy]])
    img = cv2.warpAffine(img, m, (w, h), borderMode=cv2.BORDER_REFLECT)
    if rng.random() < 0.4:  # a smaller screenshot than 1080p
        f = rng.uniform(0.45, 0.9)
        small = cv2.resize(img, (max(1, round(w * f)), max(1, round(h * f))), interpolation=cv2.INTER_AREA)
        img = cv2.resize(small, (w, h), interpolation=cv2.INTER_LINEAR)
    if rng.random() < 0.3:
        img = cv2.GaussianBlur(img, (3, 3), 0)
    img = img.astype(np.float32)
    img = img * rng.uniform(0.75, 1.25) + rng.uniform(-25, 25)
    if rng.random() < 0.3:  # stream compression
        ok, enc = cv2.imencode(".jpg", np.clip(img, 0, 255).astype(np.uint8), [cv2.IMWRITE_JPEG_QUALITY, rng.randint(40, 90)])
        img = cv2.imdecode(enc, cv2.IMREAD_COLOR).astype(np.float32)
    return np.clip(img, 0, 255)


class Crops(torch.utils.data.Dataset):
    """Labelled crops read from disk, augmented when training."""

    def __init__(self, kind, rows, size, targets, aug):
        self.kind, self.rows, self.size, self.targets, self.aug = kind, rows, size, targets, aug

    def __len__(self):
        return len(self.rows)

    def __getitem__(self, k):
        data, crop_id, label = self.rows[k]
        img = cv2.imread(str(data / self.kind / f"{crop_id}.png"))
        if self.aug:
            img = augment(img, random.Random())
        return tensor(img, self.size), torch.tensor(self.targets(label))


def tensor(img, size):
    img = cv2.resize(img.astype(np.float32), size, interpolation=cv2.INTER_AREA)
    rgb = img[:, :, ::-1] / 255.0  # OpenCV is BGR; the Go reader feeds RGB
    return torch.from_numpy(np.ascontiguousarray(rgb.transpose(2, 0, 1)))


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("kind", choices=["percent", "stocks"])
    ap.add_argument("data", type=Path, nargs="+")
    ap.add_argument("--epochs", type=int, default=60)
    ap.add_argument("--out", type=Path, default=Path(__file__).parent / "models")
    ap.add_argument("--all", action="store_true", help="train on the held-out stretches too, for the model to ship")
    args = ap.parse_args()

    reader = model.percent_reader() if args.kind == "percent" else model.stocks_reader()
    targets = model.percent_targets if args.kind == "percent" else model.stocks_targets
    rows = [r for data in args.data for r in load(data, args.kind)]
    test = [r for r in rows if held_out(r[1])]
    train = rows if args.all else [r for r in rows if not held_out(r[1])]
    print(f"{len(train)} to train on, {len(test)} to test{' (trained on too)' if args.all else ''}")

    device = "mps" if torch.backends.mps.is_available() else "cpu"
    reader.to(device)
    opt = torch.optim.AdamW(reader.parameters(), lr=2e-3, weight_decay=1e-4)
    sched = torch.optim.lr_scheduler.OneCycleLR(opt, max_lr=3e-3, total_steps=max(1, args.epochs * ((len(train) + 63) // 64)))
    loss_fn = nn.CrossEntropyLoss()
    loader = torch.utils.data.DataLoader(Crops(args.kind, train, reader.size, targets, True), batch_size=64,
                                         shuffle=True, num_workers=6, persistent_workers=True)
    test_loader = torch.utils.data.DataLoader(Crops(args.kind, test, reader.size, targets, False), batch_size=256,
                                              num_workers=6)

    def loss_of(outs, y):
        shown = y[:, 0] == 1
        loss = loss_fn(outs[0], y[:, 0])
        for k, out in enumerate(outs[1:], 1):  # digits only count when a number is shown
            if shown.any():
                loss = loss + loss_fn(out[shown], y[shown, k])
        return loss

    def evaluate(rows):
        reader.eval()
        wrong = []
        with torch.no_grad():
            s = 0
            for x, _ in test_loader:
                chunk = rows[s:s + len(x)]
                s += len(x)
                classes = torch.stack([o.argmax(1) for o in reader(x.to(device))], 1).cpu().tolist()
                for (_, i, label), c in zip(chunk, classes):
                    got = model.percent_value(c) if args.kind == "percent" else ("-" if not c[0] else str(c[1]))
                    if got != label:
                        wrong.append((i, label, got))
        reader.train()
        return wrong

    wrong = []
    for epoch in range(args.epochs):
        total = 0.0
        for x, y in loader:
            x, y = x.to(device), y.to(device)
            loss = loss_of(reader(x), y)
            opt.zero_grad()
            loss.backward()
            opt.step()
            sched.step()
            total += loss.item()
        if epoch % 10 == 9 or epoch == args.epochs - 1:
            wrong = evaluate(test)
            print(f"epoch {epoch + 1}: loss {total / max(1, len(loader)):.3f}, test {len(test) - len(wrong)}/{len(test)} right", flush=True)
    for i, label, got in wrong[:40]:
        print(f"  {i}: labelled {label}, read {got}")
    args.out.mkdir(exist_ok=True)
    torch.save({"state": reader.cpu().state_dict(), "kind": args.kind}, args.out / f"{args.kind}.pt")
    print(f"saved {args.out / (args.kind + '.pt')}")


if __name__ == "__main__":
    main()
