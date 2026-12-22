"""Writes the line reader as JSON for hud/names.go, batch norm folded in, and a
VS screen with what PyTorch reads on it, for hud's tests.

    python names_export.py models/names.pt ../../hud/models/names.json FRAME.png

FRAME.png is a whole frame of the VS screen, 960x540 as the watcher takes them.
"""
import base64, json, shutil, sys
from pathlib import Path
import cv2, numpy as np, torch
import names
from names_model import ALPHABET, CHANNELS, POOLS, LineReader, decode


def b64(t):
    return base64.b64encode(t.detach().numpy().astype("<f4").tobytes()).decode()


def main():
    src, dst, frame_path = sys.argv[1:4]
    m = LineReader(); m.load_state_dict(torch.load(src)); m.eval()
    convs = []
    for i in range(len(CHANNELS)):
        conv, bn = m.features[4 * i], m.features[4 * i + 1]
        scale = bn.weight / torch.sqrt(bn.running_var + bn.eps)
        convs.append({"in": conv.in_channels, "out": conv.out_channels,
                      "w": b64(conv.weight * scale[:, None, None, None]), "b": b64(bn.bias - bn.running_mean * scale)})
    h = m.head
    out = {"alphabet": ALPHABET, "convs": convs, "pools": [list(p) for p in POOLS],
           "head": {"in": h.in_features, "out": h.out_features, "w": b64(h.weight), "b": b64(h.bias)}}
    with open(dst, "w") as f:
        json.dump(out, f)

    frame = cv2.imread(frame_path)
    check = []
    for side in (0, 1):
        words, sure = [], 1.0
        for line in names.find(frame, side):
            x = torch.from_numpy(names.scaled(line))[None, None]
            with torch.no_grad():
                p = m(x).softmax(2)[0]
            conf, cls = p.max(1)
            letters = conf[cls != 0]
            words.append(decode(cls.tolist())); sure = min(sure, letters.min().item() if len(letters) else 0)
        check.append({"name": " ".join(words), "sure": sure if words else 0})
    testdata = Path(dst).parent.parent / "testdata"
    shutil.copy(frame_path, testdata / "names.png")
    with open(testdata / "names.json", "w") as f:
        json.dump(check, f)
    print("wrote", dst, check)


if __name__ == "__main__":
    main()
