"""Draws the replay scene's tag and the stinger transition, in the stream
overlay's style: sand plates, deep navy, brass rims, purple.

    ../hud/.venv/bin/python replay_assets.py ../../obs/assets

Writes replay-tag.png (a 1920x1080 frame, transparent but for a big REPLAY
plate in the bottom right) and stinger.webm (VP9 with alpha, 60 fps): an octagon grows from the
middle until it covers the screen, holds The Octagon's logo
(web/public/octagon-logo.png), then opens from the
middle onto the next scene, with a swoosh. It says nothing about replays, so it works both
into a replay and back to the game. obs/setup.go must match STINGER_POINT_MS.
"""
import math
import subprocess
import sys
import tempfile
import wave
from pathlib import Path

import numpy as np
from PIL import Image, ImageDraw, ImageFilter, ImageFont

W, H = 1920, 1080
FPS = 60
FRAMES = 54           # 0.9 s
COVERED = 24          # the octagon covers the screen from this frame...
OPEN = 30             # ...to this one, when the emblem goes
SHRINK = 5            # frames it takes to go, before the octagon opens
STINGER_POINT_MS = 450  # when OBS switches scenes: while it's covered

# The overlay's colours (Tournament Overlay's CSS).
SAND, SAND_LIGHT, PURPLE, DEEP, BRASS = '#f1d3a0', '#f6deb2', '#68458f', '#202942', '#e3ad4f'
FONT = '/System/Library/Fonts/Avenir Next.ttc'
HEAVY, BOLD = 8, 0  # faces in the collection

# The plate sits in the bottom right, its bottom level with the overlay's
# event box (28..278 x 980..1040), clear of the game's HUD in the middle and
# its clock in the top right. It's big, so no one takes a replay for the game.
TAG = (1540, 952, 1892, 1040)
TAG_TEXT = 62


def font(size, face=HEAVY):
    return ImageFont.truetype(FONT, size, index=face)


def tag():
    """The REPLAY plate."""
    img = Image.new('RGBA', (W, H), (0, 0, 0, 0))
    x0, y0, x1, y1 = TAG
    shadow = Image.new('RGBA', (W, H), (0, 0, 0, 0))
    ImageDraw.Draw(shadow).rounded_rectangle((x0 + 3, y0 + 5, x1 + 3, y1 + 5), 16, fill=(10, 14, 30, 140))
    img.alpha_composite(shadow.filter(ImageFilter.GaussianBlur(3)))
    d = ImageDraw.Draw(img)
    d.rounded_rectangle(TAG, 20, fill=PURPLE, outline=DEEP, width=5)
    d.rounded_rectangle((x0 + 7, y0 + 7, x1 - 7, y1 - 7), 15, outline=BRASS, width=2)
    # A play mark in brass, then REPLAY, together in the middle of the plate.
    f = font(TAG_TEXT)
    left, top, right, bottom = d.textbbox((0, 0), 'REPLAY', font=f)
    mark, gap = 34, 16
    width = mark + gap + (right - left)
    x = (x0 + x1 - width) / 2
    cy = (y0 + y1) / 2
    d.polygon([(x, cy - mark * 0.55), (x, cy + mark * 0.55), (x + mark, cy)], fill=BRASS)
    d.text((x + mark + gap - left, cy - (top + bottom) / 2), 'REPLAY', font=f, fill=SAND_LIGHT)
    return img


def octagon(cx, cy, r, turn=0.0):
    """A regular octagon's points, flat on top when turn is 0 (degrees)."""
    a0 = math.radians(22.5 + turn)
    return [(cx + r * math.cos(a0 + k * math.pi / 4), cy + r * math.sin(a0 + k * math.pi / 4)) for k in range(8)]


def ease_out(p):
    return 1 - (1 - p) ** 3


def ease_in(p):
    return p ** 3


R_MAX = 1300  # its inradius, 1201, is more than half the diagonal: it covers the screen
RIM = 18
LOGO = Path(__file__).resolve().parents[2] / 'web/public/octagon-logo.png'
LOGO_SIZE = 460  # px across, held
_logo = None


def emblem(img, scale):
    """The Octagon's logo at the middle, LOGO_SIZE across at scale 1."""
    global _logo
    size = int(LOGO_SIZE * scale)
    if size < 2:
        return
    if _logo is None:
        _logo = Image.open(LOGO).convert('RGBA')
        _logo = _logo.crop(_logo.getbbox())
        _logo.thumbnail((LOGO_SIZE * 1.1, LOGO_SIZE * 1.1), Image.LANCZOS)
    w, h = _logo.size
    k = size / max(w, h)
    logo = _logo.resize((max(1, int(w * k)), max(1, int(h * k))), Image.LANCZOS)
    img.alpha_composite(logo, (int(W / 2 - logo.width / 2), int(H / 2 - logo.height / 2)))


def frame(i):
    img = Image.new('RGBA', (W, H), (0, 0, 0, 0))
    d = ImageDraw.Draw(img)
    cx, cy = W / 2, H / 2
    if i < COVERED:
        # Growing, turning a little as it comes.
        p = ease_out((i + 1) / COVERED)
        r, turn = R_MAX * p, -45 * (1 - p)
        d.polygon(octagon(cx, cy, r, turn), fill=BRASS)
        d.polygon(octagon(cx, cy, max(0, r - RIM), turn), fill=DEEP)
        emblem(img, max(0, (p - 0.55) / 0.45))
    else:
        d.rectangle((0, 0, W, H), fill=DEEP)
        if i < OPEN:
            emblem(img, 1 + 0.04 * math.sin((i - COVERED) / (OPEN - COVERED) * math.pi))
        else:
            # The emblem goes, then it opens from the middle: a hole with a brass rim.
            k = i - OPEN
            emblem(img, max(0, 1 - (k + 1) / SHRINK))
            if k < SHRINK:
                return img
            p = ease_in((k - SHRINK + 1) / (FRAMES - OPEN - SHRINK))
            h, turn = (R_MAX + RIM) * p, 45 * p
            d.polygon(octagon(cx, cy, h + RIM, turn), fill=BRASS)
            hole = Image.new('L', (W, H), 255)
            ImageDraw.Draw(hole).polygon(octagon(cx, cy, h, turn), fill=0)
            img.putalpha(Image.fromarray(np.minimum(np.array(img.getchannel('A')), np.array(hole))))
    return img


RATE = 48000


def swoosh():
    """The stinger's sound, both ways: noise through a band-pass that sweeps
    up as the octagon closes and down as it opens, loudest at the transition
    point (STINGER_POINT_MS), when it covers the screen."""
    hit = STINGER_POINT_MS / 1000
    n = int(RATE * FRAMES / FPS)
    t = np.arange(n) / RATE
    noise = np.random.default_rng(8).standard_normal(n)
    out = np.zeros(n)
    y1 = y2 = x1 = x2 = 0.0
    q = 3.0
    for i in range(n):
        # Up two and a half octaves to the hit, then back down.
        k = t[i] / hit if t[i] < hit else 1 - (t[i] - hit) / (n / RATE - hit)
        f = 300 * (12 ** max(0.0, k))
        w = 2 * math.pi * f / RATE
        alpha = math.sin(w) / (2 * q)
        b0, a0, a1, a2 = alpha, 1 + alpha, -2 * math.cos(w), 1 - alpha
        x = noise[i]
        y = (b0 * x - b0 * x2 - a1 * y1 - a2 * y2) / a0
        x2, x1, y2, y1 = x1, x, y1, y
        out[i] = y
    # Swelling to the hit, then dying away before the stinger ends.
    out *= np.where(t < hit, (t / hit) ** 2, np.exp(-(t - hit) * 9))
    fade = int(RATE * 0.03)
    out[-fade:] *= np.linspace(1, 0, fade)
    out *= 0.5 / np.abs(out).max()  # peaks at -6 dBFS
    return (out * 32767).astype('<i2').tobytes()


def main():
    out = Path(sys.argv[1] if len(sys.argv) > 1 else '.')
    out.mkdir(parents=True, exist_ok=True)
    tag().save(out / 'replay-tag.png', optimize=True)
    with tempfile.TemporaryDirectory() as tmp:
        for i in range(FRAMES):
            frame(i).save(f'{tmp}/f{i:03d}.png')
        with wave.open(f'{tmp}/swoosh.wav', 'wb') as w:
            w.setnchannels(1)
            w.setsampwidth(2)
            w.setframerate(RATE)
            w.writeframes(swoosh())
        subprocess.run(['ffmpeg', '-nostdin', '-loglevel', 'error', '-y', '-framerate', str(FPS), '-i', f'{tmp}/f%03d.png',
                        '-i', f'{tmp}/swoosh.wav',
                        '-c:v', 'libvpx-vp9', '-pix_fmt', 'yuva420p', '-b:v', '3M', '-auto-alt-ref', '0',
                        '-metadata:s:v:0', 'alpha_mode=1', '-c:a', 'libopus', '-b:a', '96k',
                        str(out / 'stinger.webm')], check=True)
    print('wrote', out / 'replay-tag.png', out / 'stinger.webm', f'transition point {STINGER_POINT_MS} ms')


if __name__ == '__main__':
    main()
