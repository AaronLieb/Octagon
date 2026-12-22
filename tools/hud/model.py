"""The models that read the HUD, small enough to run in plain Go.

Both are a few 3x3 convolutions with batch norm, ReLU and 2x2 max pooling,
then one hidden layer and one output layer per question. export.py folds the
batch norm into the convolutions, and the Go reader (hud/) runs exactly this.
"""

import torch
from torch import nn

# Inputs are scaled to this many pixels, wide by high, RGB in 0..1.
PERCENT_SIZE = (96, 44)
STOCKS_SIZE = (64, 20)

# A digit head's classes: 0-9, or 10 for no digit (a percent under 100 has no hundreds).
BLANK = 10


def block(cin, cout):
    return nn.Sequential(nn.Conv2d(cin, cout, 3, padding=1, bias=False), nn.BatchNorm2d(cout), nn.ReLU(), nn.MaxPool2d(2))


class Reader(nn.Module):
    """Convolutions, a hidden layer, then heads[i] classes for each question."""

    def __init__(self, size, channels, hidden, heads):
        super().__init__()
        layers, cin = [], 3
        for c in channels:
            layers.append(block(cin, c))
            cin = c
        self.features = nn.Sequential(*layers)
        w, h = size
        for _ in channels:
            w, h = w // 2, h // 2
        self.hidden = nn.Linear(cin * w * h, hidden)
        self.drop = nn.Dropout(0.3)
        self.heads = nn.ModuleList(nn.Linear(hidden, n) for n in heads)
        self.size, self.channels, self.hidden_size, self.head_sizes = size, channels, hidden, heads

    def forward(self, x):
        x = self.features(x).flatten(1)
        x = self.drop(torch.relu(self.hidden(x)))
        return [head(x) for head in self.heads]


def percent_reader():
    # Shown or not, then hundreds, tens and ones.
    return Reader(PERCENT_SIZE, (16, 32, 48), 96, (2, 11, 11, 10))


def stocks_reader():
    # Shown or not, then how many: 0 to 3.
    return Reader(STOCKS_SIZE, (12, 24), 48, (2, 4))


def percent_targets(label):
    """A label ('-' for none shown, or 0-999) as the heads' classes."""
    if label == "-":
        return [0, BLANK, BLANK, 0]
    n = int(label)
    hundreds = n // 100 if n >= 100 else BLANK
    tens = (n // 10) % 10 if n >= 10 else BLANK
    return [1, hundreds, tens, n % 10]


def percent_value(classes):
    """The heads' classes back as a label: '-' or a number."""
    shown, h, t, o = classes
    if not shown:
        return "-"
    return str((0 if h == BLANK else h) * 100 + (0 if t == BLANK else t) * 10 + o)


def stocks_targets(label):
    return [0, 0] if label == "-" else [1, int(label)]
