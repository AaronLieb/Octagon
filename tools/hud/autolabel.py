"""First-guess percent labels from Apple Vision's reads, made consistent over time.

    python autolabel.py DATA_DIR [--games games.csv] [--pred]

Reads DATA_DIR/vision.tsv (vision_ocr's output) and DATA_DIR/frames.csv, and
writes DATA_DIR/labels/percent.auto.csv: id,label,doubt. Each player is
followed through time with a Viterbi search: a percent stays the same, rises
by at most RISE in a frame, drops to 0 when a stock is lost, or is hidden,
and comes back no lower, or at 0.
Among those paths it takes the one that agrees most with Vision. doubt is 1
where Vision read none of the label's digits: those are the crops to check.

With --pred, a model's reads (predict.py) count too, and doubt marks where the
model disagrees with the label. Reviewed labels in labels/percent.fix.csv
always win.

games.csv, if given, lists the times games are certainly on screen (start,end
in seconds, one a line). More than MARGIN seconds outside them every crop is
labelled hidden ('-'); within MARGIN, unsure ('?').
"""

import argparse
import csv
import re
from collections import defaultdict
from pathlib import Path

import numpy as np

HIDDEN = 1000
MARGIN = 12
RESPAWN = 3
FINAL_SKIP = 2
RISE = 60
COST_RISE, COST_ZERO, COST_HIDE, COST_SHOW = 0.8, 1.5, 1.0, 1.5
MISS, MISS_EMPTY, HIDE_READ, HIDE_EMPTY = 1.0, 0.4, 1.5, 0.1
SHOW_PER_PERCENT = 0.02
MODEL = 2.0  # cost of going against a sure model read

LOOKALIKE = str.maketrans({"O": "0", "o": "0", "D": "0", "Q": "0", "l": "1", "I": "1", "|": "1", "i": "1",
                           "S": "5", "s": "5", "б": "6", "B": "8", "g": "9", "q": "9", "Z": "2", "z": "2"})


def candidates(text):
    """The numbers a read could be, each with how unlikely it is.

    Vision reads the decimal and % too: "72.6%", but also "7263" or "726%".
    A number followed by "." is taken as read. Otherwise the whole number is
    all the digits, or all but the last one or two, equally likely: which one
    is left to how the percent goes on."""
    m = re.match(r"(\d+)([.,:]?)", text.strip().translate(LOOKALIKE))
    if not m:
        return {}
    digits, dot = m.groups()
    if digits[0] == "0":
        return {0: 0.0}
    if dot and len(digits) <= 3:
        return {int(digits): 0.0}
    out = {}
    for n in range(1, min(3, len(digits)) + 1):
        cost = 0.1 if len(digits) - n <= 2 else 0.8
        out[int(digits[:n])] = cost
    return out


def state(label):
    return HIDDEN if label == "-" else int(label)


def viterbi(reads, forced_hidden, preds, fixes):
    """preds[t] is the model's (label, confidence) or None; fixes[t] a
    reviewed label or None, which the path must take.

    A hidden percent keeps its value: states 0..HIDDEN-1 are shown percents,
    HIDDEN+v hidden at v. Shown again it is at v or higher (smoke hid some
    hits) or 0 (a respawn). Never lower: the reader's and Vision's worst
    misreads are a high percent read by its first digits, 133 as 1, and a
    path that could hide for a frame and come back low learnt them."""
    n = len(reads)
    back = np.zeros((n, 2 * HIDDEN), np.int16)
    prev = None
    idx = np.arange(HIDDEN)
    for t, (cands, empty) in enumerate(reads):
        emit = np.full(2 * HIDDEN, MISS_EMPTY if empty else MISS)
        for c, cost in cands.items():
            emit[c] = cost
        emit[HIDDEN:] = HIDE_EMPTY if empty else HIDE_READ
        if preds[t]:
            label, conf = preds[t]
            penalty = MODEL * conf
            emit += penalty
            if label == "-":
                emit[HIDDEN:] -= penalty
            else:
                emit[int(label)] -= penalty
        if forced_hidden[t]:
            emit[:HIDDEN] = 1e6
            emit[HIDDEN:] = 0
        if fixes[t] is not None:
            emit[:] = 1e6
            if fixes[t] == "-":
                emit[HIDDEN:] = 0
            else:
                emit[int(fixes[t])] = 0
        if prev is None:
            prev = emit.copy()
            continue
        shown, hid = prev[:HIDDEN], prev[HIDDEN:]
        # Shown: the same, a rise, a stock lost (to 0), or shown again at
        # the hidden percent or above, or at 0.
        best = shown.copy()
        arg = idx.astype(np.int16).copy()
        for d in range(0, RISE + 1):
            if d:
                cand = np.full(HIDDEN, np.inf)
                cand[d:] = shown[:-d] + COST_RISE
                better = cand < best
                best[better] = cand[better]
                arg[better] = (idx - d)[better]
            cand = np.full(HIDDEN, np.inf)
            cand[d:] = hid[:HIDDEN - d] + COST_SHOW + d * SHOW_PER_PERCENT
            better = cand < best
            best[better] = cand[better]
            arg[better] = (HIDDEN + idx - d)[better]
        low = int(np.argmin(shown))
        if shown[low] + COST_ZERO < best[0]:  # stock lost
            best[0], arg[0] = shown[low] + COST_ZERO, low
        hlow = int(np.argmin(hid))
        if hid[hlow] + COST_SHOW < best[0]:  # a respawn
            best[0], arg[0] = hid[hlow] + COST_SHOW, HIDDEN + hlow
        # Hidden at v: hidden still, or hidden from shown at v.
        hbest = np.minimum(hid, shown + COST_HIDE)
        harg = np.where(hid <= shown + COST_HIDE, HIDDEN + idx, idx).astype(np.int16)
        cur = np.empty(2 * HIDDEN)
        cur[:HIDDEN] = best + emit[:HIDDEN]
        cur[HIDDEN:] = hbest + emit[HIDDEN:]
        back[t, :HIDDEN] = arg
        back[t, HIDDEN:] = harg
        prev = cur
    path = [int(np.argmin(prev))]
    for t in range(n - 1, 0, -1):
        path.append(int(back[t, path[-1]]))
    return [min(v, HIDDEN) for v in path[::-1]]


def stocks(frames, path, other, games):
    """Stock labels from the percent path, and other, the other player's. A
    game starts with 3. A stock goes when the player respawns: at the first
    of RESPAWN frames at 0% after a percent above 0 (a shorter 0 is a
    misread). After a player's last KO there is no respawn, and their icons
    go within a second: FINAL_SKIP frames after their last percent above 0
    are unsure, then they have 0 for as long as their percent stays hidden
    while the other player's is shown (GAME!), which may be just after the
    game's end in games.csv. Otherwise unsure ('?') near games, hidden ('-')
    away from them."""
    out = []
    by_game = {}
    for k, (t, i) in enumerate(frames):
        g = next((n for n, (a, b) in enumerate(games) if a <= t <= b + MARGIN), None)
        inside = g is not None and t <= games[g][1]
        if not inside:
            near = any(a - MARGIN <= t <= b + MARGIN for a, b in games)
            out.append([i, "?" if near else "-"])
        else:
            out.append([i, None])
        if g is not None:
            by_game.setdefault(g, []).append(k)
    for ks in by_game.values():
        current, hit, last_hit = 3, False, None
        for k in ks:
            v = path[k]
            if v == 0 and hit and path[k:k + RESPAWN] == [0] * RESPAWN:
                current, hit = max(0, current - 1), False
            elif v not in (0, HIDDEN):
                hit, last_hit = True, k
            if out[k][1] is None:
                out[k][1] = str(current)
        if not hit:
            continue
        for n, k in enumerate(k for k in ks if k > last_hit):
            if path[k] != HIDDEN or other[k] == HIDDEN:
                break
            out[k][1] = "?" if n < FINAL_SKIP else "0"
    return out


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("data", type=Path)
    ap.add_argument("--games", type=Path)
    ap.add_argument("--pred", action="store_true", help="also use labels/percent.pred.csv, a model's reads")
    args = ap.parse_args()

    preds, fixes = {}, {}
    if args.pred:
        for r in csv.DictReader(open(args.data / "labels" / "percent.pred.csv")):
            preds[r["id"]] = (r["pred"], float(r["confidence"]))
    fix_path = args.data / "labels" / "percent.fix.csv"
    if fix_path.exists():
        fixes = {r["id"]: r["label"] for r in csv.DictReader(open(fix_path)) if r["label"] != "?"}

    vision = {}
    for line in open(args.data / "vision.tsv"):
        parts = line.rstrip("\n").split("\t")
        vision[parts[0]] = parts[1] if len(parts) > 1 else ""
    games = []
    if args.games:
        for r in csv.reader(open(args.games)):
            if r and not r[0].startswith("#"):
                games.append((float(r[0]), float(r[1])))

    tracks = defaultdict(list)
    for r in csv.DictReader(open(args.data / "frames.csv")):
        tracks[(r["video"], r["player"])].append((float(r["time"]), r["id"]))

    (args.data / "labels").mkdir(exist_ok=True)
    out = csv.writer(open(args.data / "labels" / "percent.auto.csv", "w", newline=""))
    out.writerow(["id", "label", "doubt"])
    stocks_out = csv.writer(open(args.data / "labels" / "stocks.auto.csv", "w", newline=""))
    stocks_out.writerow(["id", "label", "doubt"])
    paths = {}
    rows = []  # percent rows, written once the stocks are known
    for key, frames in sorted(tracks.items()):
        frames.sort()
        reads = [(candidates(vision.get(i, "")), not vision.get(i, "").strip()) for _, i in frames]
        hidden = [bool(games) and not any(a - MARGIN <= t <= b + MARGIN for a, b in games) for t, _ in frames]
        edge = [bool(games) and not h and not any(a <= t <= b for a, b in games) for (t, _), h in zip(frames, hidden)]
        path = viterbi(reads, hidden, [preds.get(i) for _, i in frames], [fixes.get(i) for _, i in frames])
        # Stocks follow Vision alone where a model was used: a model can learn
        # to see digits in a knocked-out player's empty box, and keep them there.
        paths[key] = viterbi(reads, hidden, [None] * len(frames), [fixes.get(i) for _, i in frames]) if preds else path
        for (t, i), v, (cands, _), unsure in zip(frames, path, reads, edge):
            # Near a game's edge a shown percent is unsure, but a hidden one
            # is safe to learn from: a KO'd player's empty box at GAME!.
            label = "-" if v == HIDDEN else "?" if unsure else str(v)
            if i in fixes:
                doubt = 0
            elif i in preds:  # in doubt where the model, sure or not, says otherwise
                doubt = int(label != "?" and preds[i][0] != label)
            else:
                doubt = int(v != HIDDEN and v not in cands)
            rows.append([i, label, doubt])
    out_of_game = set()  # knocked out for good: their percent is hidden
    for (video, player), frames in sorted(tracks.items()):
        other = paths[(video, "1" if player == "0" else "0")]
        for i, label in stocks(frames, paths[(video, player)], other, games):
            stocks_out.writerow([i, label, 0])
            if label == "0":
                out_of_game.add(i)
    for i, label, doubt in rows:
        if i in out_of_game and i not in fixes:
            label, doubt = "-", 0
        out.writerow([i, label, doubt])
    print("wrote", args.data / "labels" / "percent.auto.csv")


if __name__ == "__main__":
    main()
