"""Writes a trained reader as JSON for the Go reader (hud/), batch norm folded in.

    python export.py models/percent.pt ../../hud/models/percent.json CROP.png

CROP.png is a crop of the kind's box. It is copied to hud/testdata with what
this model makes of it, so the Go tests can check that the Go reader, resize
included, gives the same answer.

Weights are little-endian float32 in base64. Convolutions are
[out][in][3][3], linear layers [out][in], as in PyTorch.
"""

import base64
import json
import shutil
import sys
from pathlib import Path

import cv2

import numpy as np
import torch

import model
import train


def b64(t):
    return base64.b64encode(t.detach().numpy().astype("<f4").tobytes()).decode()


def main():
    src, dst, crop = sys.argv[1], sys.argv[2], sys.argv[3]
    saved = torch.load(src)
    reader = model.percent_reader() if saved["kind"] == "percent" else model.stocks_reader()
    reader.load_state_dict(saved["state"])
    reader.eval()

    convs = []
    for blk in reader.features:
        conv, bn = blk[0], blk[1]
        scale = bn.weight / torch.sqrt(bn.running_var + bn.eps)
        w = conv.weight * scale[:, None, None, None]
        b = bn.bias - bn.running_mean * scale
        convs.append({"in": conv.in_channels, "out": conv.out_channels, "w": b64(w), "b": b64(b)})

    def linear(l):
        return {"in": l.in_features, "out": l.out_features, "w": b64(l.weight), "b": b64(l.bias)}

    out = {
        "kind": saved["kind"],
        "width": reader.size[0],
        "height": reader.size[1],
        "convs": convs,
        "hidden": linear(reader.hidden),
        "heads": [linear(h) for h in reader.heads],
    }
    with open(dst, "w") as f:
        json.dump(out, f)

    # A check for the Go tests: a crop and what this model makes of it.
    x = train.tensor(cv2.imread(crop), reader.size)[None]
    with torch.no_grad():
        outs = reader(x)
    testdata = Path(dst).parent.parent / "testdata"
    testdata.mkdir(exist_ok=True)
    shutil.copy(crop, testdata / f"{saved['kind']}.png")
    check = {"outputs": [o[0].tolist() for o in outs]}
    with open(testdata / f"{saved['kind']}.json", "w") as f:
        json.dump(check, f)
    print(f"wrote {dst}")


if __name__ == "__main__":
    main()
