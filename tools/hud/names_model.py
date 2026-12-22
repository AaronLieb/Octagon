"""The reader of a line of a fighter's name: 3x3 convolutions with batch norm,
ReLU and max pooling, then a letter, or none, for each column, as CTC
reads it. names_export.py folds the batch norm in for hud/names.go."""
import torch
from torch import nn

# Class 0 is CTC's blank. 1-4 are for Miis, named for their specials, like 1332.
ALPHABET = "ABCDEFGHIJKLMNOPQRSTUVWXYZ1234.&- "
POOLS = [(2, 2), (2, 2), (2, 1), (2, 1)]
CHANNELS = [24, 48, 64, 64]


def encode(text):
    return [ALPHABET.index(c) + 1 for c in text.replace("É", "E") if c in ALPHABET]


def decode(classes):
    out, last = [], 0
    for c in classes:
        if c != last and c != 0:
            out.append(ALPHABET[c - 1])
        last = c
    return "".join(out)


class LineReader(nn.Module):
    def __init__(self):
        super().__init__()
        layers, cin = [], 1
        for c, (ph, pw) in zip(CHANNELS, POOLS):
            layers += [nn.Conv2d(cin, c, 3, padding=1, bias=False), nn.BatchNorm2d(c), nn.ReLU(), nn.MaxPool2d((ph, pw))]
            cin = c
        self.features = nn.Sequential(*layers)
        self.drop = nn.Dropout(0.2)
        self.head = nn.Linear(cin * 2, len(ALPHABET) + 1)  # 32 high becomes 2

    def forward(self, x):  # x: N x 1 x 32 x W
        f = self.features(x)  # N x C x 2 x W/4
        n, c, h, w = f.shape
        f = f.permute(0, 3, 1, 2).reshape(n, w, c * h)
        return self.head(self.drop(f))  # N x T x classes
