"""Runs a trained reader over every crop and compares it with the labels.

    python predict.py percent|stocks DATA_DIR

Writes DATA_DIR/labels/<kind>.pred.csv: id,pred,confidence,label, and prints
accuracy on the held-out crops and how many labelled crops it disagrees with.
"""

import argparse
import csv
from pathlib import Path

import cv2
import torch

import model
import train


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("kind", choices=["percent", "stocks"])
    ap.add_argument("data", type=Path)
    ap.add_argument("--model", type=Path)
    args = ap.parse_args()

    saved = torch.load(args.model or Path(__file__).parent / "models" / f"{args.kind}.pt")
    reader = model.percent_reader() if args.kind == "percent" else model.stocks_reader()
    reader.load_state_dict(saved["state"])
    reader.eval()

    labels = {}
    path = args.data / "labels" / f"{args.kind}.csv"
    if path.exists():
        labels = {r["id"]: r["label"] for r in csv.DictReader(open(path))}
    ids = sorted(r["id"] for r in csv.DictReader(open(args.data / "frames.csv")))

    out = csv.writer(open(args.data / "labels" / f"{args.kind}.pred.csv", "w", newline=""))
    out.writerow(["id", "pred", "confidence", "label"])
    right = total = disagree = 0
    with torch.no_grad():
        for s in range(0, len(ids), 512):
            chunk = ids[s:s + 512]
            x = torch.stack([train.tensor(cv2.imread(str(args.data / args.kind / f"{i}.png")), reader.size) for i in chunk])
            outs = reader(x)
            probs = [o.softmax(1) for o in outs]
            classes = torch.stack([p.argmax(1) for p in probs], 1).tolist()
            conf = torch.stack([p.max(1).values for p in probs], 1)
            for k, (i, c) in enumerate(zip(chunk, classes)):
                if args.kind == "percent":
                    pred = model.percent_value(c)
                    sure = conf[k, 0] if pred == "-" else conf[k].min()
                else:
                    pred = "-" if not c[0] else str(c[1])
                    sure = conf[k, 0] if pred == "-" else conf[k].min()
                label = labels.get(i, "?")
                out.writerow([i, pred, f"{float(sure):.3f}", label])
                if label != "?":
                    disagree += pred != label
                    if train.held_out(i):
                        total += 1
                        right += pred == label
    print(f"held out: {right}/{total} right ({100 * right / max(1, total):.2f}%)")
    print(f"disagrees with {disagree} labelled crops")


if __name__ == "__main__":
    main()
