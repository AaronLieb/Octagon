# HUD reader training

Trains the small networks that read Super Smash Bros. Ultimate's HUD for
the stream watcher (`octagon stream`): each player's damage percent (the
whole number: hundreds, tens, ones), their stock count, and the fighters' names
on the VS screen before each game. The Go package
`hud/` runs them, embedded in the `octagon` binary, so the stream PC needs
none of this.

## Setup (macOS)

```bash
brew install ffmpeg yt-dlp
mise install python@3.13
$(mise where python@3.13)/bin/python3 -m venv .venv
.venv/bin/pip install -r requirements.txt
swiftc -O vision_ocr.swift -o .vision_ocr   # Apple Vision, for first-guess labels
```

## From a VOD to a model

The game feed must fill the frame at 16:9, as on a full-screen VOD or OBS's
game capture source. The HUD boxes are in `geometry.py` and `hud/geometry.go`.

```bash
D=~/hud-data          # anywhere outside the repo; crops take ~1 GB an hour
yt-dlp -f 137 -o vod.mp4 <url>                     # 1080p, no audio
.venv/bin/python extract.py vod.mp4 $D             # crops, 2 a second
./.vision_ocr $D/percent | sort > $D/vision.tsv     # Vision's reads
```

Write `$D/games.csv`: the times games are certainly on screen, `start,end` in
seconds a line. A thumbnail every 10 s is enough to find them:
`ffmpeg -i vod.mp4 -vf fps=1/10,scale=192:108 thumbs/t%04d.jpg`.

Then label, train and check, and go round again with the model's reads:

```bash
.venv/bin/python autolabel.py $D --games $D/games.csv        # [--pred] after the first model
# labels/percent.csv and stocks.csv: the auto labels, doubtful ones as '?'
.venv/bin/python train.py percent $D && .venv/bin/python predict.py percent $D
.venv/bin/python train.py stocks $D && .venv/bin/python predict.py stocks $D
```

`autolabel.py` follows each player through time: a percent stays, rises,
drops to 0 at a KO, or is hidden, and comes back no lower, or at 0 after a
respawn. Stocks drop at each respawn. (A path that could come back lower
learnt the worst misread there is: Vision and the model both read 133% by
its first digit, "1", and labels said so for 12 s on Scrims Showdown 203.) It takes
the path that agrees most with Vision and, with `--pred`, the model.
`predict.py` writes `labels/<kind>.pred.csv`; look at where it disagrees with
the labels with `sheet.py` (a contact sheet of crops with labels printed on
them), and write right answers to `labels/percent.fix.csv` (`id,label`),
which always win.

Every 5th 5-minute stretch is held out of training to measure the model.
`train.py` takes several data directories, such as one a VOD, or a long VOD
extracted in parts. Once the held-out score is good, train the model to
ship on everything with `--all`: a fighter seen only in a held-out stretch is
otherwise never learnt.

Check the labels where the model disagrees with them, both ways: a wrong
label teaches the model the mistake. Vision misses some clear percents,
such as Zelda's and Link's beside their Triforce emblem, and the labels then
call them hidden.

`octagon stream test` prints when each game starts and ends, which makes a
`games.csv` for a VOD the watcher already reads.

## Checking KO percents

The replays show the percent each stock was taken at, so the watcher is
scored on those, not only on games. For a VOD, make contact sheets of each
KO's last frames and write what they show to `truth/<vod>.csv`:

```bash
octagon stream test --reads vod.mp4 > run.txt
.venv/bin/python ko_sheets.py vod.mp4 run.txt sheets/
octagon stream test --truth truth/vod.csv vod.mp4 | tail -30
```

Each row has `before`, the steady percent before the hit that took the
stock, and `after`, the last percent shown before it vanished: the KO hit's
damage rolls up for a moment, blurred. `after` is the KO's percent: blank
when the hit added none, `?` when too blurred to read. Keep the VODs a model
is scored on out of its training.

## Export

```bash
.venv/bin/python export.py models/percent.pt ../../hud/models/percent.json $D/percent/<a crop>.png
.venv/bin/python export.py models/stocks.pt ../../hud/models/stocks.json $D/stocks/<a crop>.png
go test ../../hud/
```

Export also saves the crop and PyTorch's answer for it in `hud/testdata/`,
and `go test ./hud` checks that the Go reader gives the same.
Then check the whole watcher on a recording: `octagon stream test vod.mp4`.

## Fighters' names

Before each game the VS screen names both fighters at the top, in white on
a black banner: one line, or two for a long name such as CAPTAIN FALCON.
`names.py` finds the lines (`hud/names.go` does the same: change both
together), and a third network reads each one letter by letter (CTC). The
watcher matches what it reads to a fighter (`characters.FromScreen`), so a
misread letter in a long name is fine.

The VODs show only some fighters, so most of its training is on made-up
names (`names_synth.py`): every fighter's name, Miis' four digits, and
random letters, in heavy fonts that come with macOS, slanted and scaled.
The real lines teach it Ultimate's own font: a fighter with no real lines
is read less surely (Zero Suit Samus's Z came out as a 2, just over
`nameSure`). A name of more words than lines is split where the lines'
widths say (`names.wrap`: ZERO SUIT / SAMUS), and the made-up names wrap
fighters' names the same way. Check `games.tsv`: Vision misreads some names
(Zero Suit Samus as DARK SAMUS, Pokémon Trainer not at all).

```bash
octagon stream test vod.mp4 | grep "game started" | cut -c1-8 > $D/starts.txt
.venv/bin/python names_label.py vod.mp4 $D      # check $D/names/games.tsv, fix it, rerun with --keep
.venv/bin/python names_train.py $D              # --hold "JOKER|ZELDA" tests names it hasn't seen
.venv/bin/python names_export.py models/names.pt ../../hud/models/names.json <a 960x540 VS screen>.png
go test ../../hud/
```
