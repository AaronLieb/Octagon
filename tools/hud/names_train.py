"""Trains the reader of fighters' names on made-up names and real ones.

    python names_train.py $D [$D2 ...] [--hold "JOKER|ZELDA"]

Real lines come from each data directory's names/ (names_label.py). Every
5th game is held out, and the real lines of --hold's fighters too, to see
how well it reads names it hasn't seen. Writes models/names.pt.
"""
import argparse, csv, random, time
from pathlib import Path
import numpy as np, torch, cv2
from torch import nn
import names as lines, names_synth as synth
from names_model import LineReader, encode, decode
from names import match

# How sure of its letters a read must be, as nameSure in watcher/tracker.go.
SURE = 0.5


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('data', nargs='+')
    ap.add_argument('--out', default='models/names.pt')
    ap.add_argument('--hold', default='', help='names whose real lines are only tested on, |-separated')
    ap.add_argument('--steps', type=int, default=6000)
    ap.add_argument('--synth', type=int, default=60000)
    ap.add_argument('--no-real', action='store_true')
    args = ap.parse_args()
    hold = set(filter(None, args.hold.split('|')))
    random.seed(0); np.random.seed(0); torch.manual_seed(0)

    GAMES, real_train, real_test = {}, [], []
    for k, data in enumerate(args.data):
        d = Path(data) / 'names'
        for g, a, b in csv.reader(open(d / 'games.tsv'), delimiter='	'):
            GAMES[f'{k}{g}'] = (a, b)
        for id, label, g in csv.reader(open(d / 'labels.csv')):
            if label == '?':
                continue
            name = GAMES[f'{k}{g}'][int(id.split('_')[2])]
            x = lines.scaled(cv2.imread(str(d / 'lines' / f'{id}.png'), 0))
            test = name in hold or int(g[1:]) % 5 == 4
            (real_test if test else real_train).append((x, label.replace('É', 'E'), f'{k}{id}'))
    print('real lines:', len(real_train), 'to train on,', len(real_test), 'to test')

    t = time.time()
    fake = [(x, l, '') for x, l in synth.many(args.synth)]
    print('synth', len(fake), f'{time.time() - t:.0f}s')

    def augment(x):
        if random.random() < 0.5:
            x = x * random.uniform(0.75, 1.1) + random.uniform(-0.05, 0.05)
        if random.random() < 0.3:
            x = x + np.random.normal(0, 0.03, x.shape)
        return np.clip(x, 0, 1).astype(np.float32)

    def batch(items, aug):
        w = max(x.shape[1] for x, _, _ in items)
        xs = np.zeros((len(items), 1, lines.HEIGHT, w), np.float32)
        for i, (x, _, _) in enumerate(items):
            xs[i, 0, :, :x.shape[1]] = augment(x) if aug else x
        targets = [encode(l) for _, l, _ in items]
        return torch.from_numpy(xs), targets

    model = LineReader()
    opt = torch.optim.AdamW(model.parameters(), 2e-3, weight_decay=1e-4)
    sched = torch.optim.lr_scheduler.OneCycleLR(opt, 2e-3, total_steps=args.steps)
    ctc = nn.CTCLoss(zero_infinity=True)
    real_share = 0 if args.no_real or not real_train else 0.35
    for step in range(args.steps):
        items = [random.choice(real_train) if random.random() < real_share else random.choice(fake) for _ in range(48)]
        x, targets = batch(items, True)
        model.train()
        logp = model(x).log_softmax(2).permute(1, 0, 2)  # T x N x C
        T = logp.shape[0]
        flat = torch.tensor([c for t in targets for c in t])
        loss = ctc(logp, flat, torch.full((len(items),), T), torch.tensor([len(t) for t in targets]))
        opt.zero_grad(); loss.backward(); opt.step(); sched.step()
        if step % 1000 == 0:
            print(step, f'{loss.item():.3f}', flush=True)

    def read(items):
        model.eval(); out = []
        with torch.no_grad():
            for x, label, id in items:
                p = model(torch.from_numpy(x)[None, None]).softmax(2)[0]
                conf, cls = p.max(1)
                # How sure: of the least sure letter it reads, as hud/names.go has it.
                letters = conf[cls != 0]
                out.append((decode(cls.tolist()), label, id, letters.min().item() if len(letters) else 0))
        return out

    # Whole names, as the watcher reads them: lines joined, matched to a fighter.
    def names(res):
        by = {}
        for r, l, id, conf in res:
            g, f, side, k = id.split('_')
            by.setdefault((g, f, side), []).append((int(k), r, conf))
        right = wrong = none = 0
        for (g, f, side), ls in by.items():
            text = ' '.join(r for _, r, _ in sorted(ls))
            conf = min(c for _, _, c in ls)
            n, d = match(text)
            ok = n is not None and conf >= SURE and d <= (1 if len(text.replace(' ', '')) >= 5 else 0)
            want = GAMES[g][int(side)]
            if not ok: none += 1
            elif n.replace('É', 'E') == want.replace('É', 'E'): right += 1
            else:
                wrong += 1; print('   WRONG', text, '->', n, 'want', want, g, f)
        return right, wrong, none

    for name, items in [('real test', real_test), ('real train', real_train)]:
        if not items: continue
        res = read(items)
        exact = sum(r == l for r, l, _, _ in res)
        print(f'{name}: {exact}/{len(res)} lines exact; names right, wrong, unread: {names(res)}')
        wrong = [(r, l, id) for r, l, id, _ in res if r != l]
        for w in wrong[:15]: print('  ', w)
    torch.save(model.state_dict(), args.out)


if __name__ == '__main__':
    main()
