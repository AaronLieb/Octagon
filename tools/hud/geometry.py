"""Where the HUD is in a 1920x1080 frame of a 1v1 game of Ultimate.

Boxes are (x0, y0, x1, y1). The Go watcher keeps the same numbers in
hud/geometry.go: change both together.
"""

# The right player's panel is this far right of the left player's.
P2_OFFSET = 737

# Each box covers a little more than the digits or icons, so that a shaken
# percent still fits.
PERCENT = (500, 902, 722, 1002)  # integer digits, decimal and %
STOCKS = (472, 1030, 600, 1070)  # up to three stock icons
NAME = (520, 1004, 712, 1030)  # the in-game name tag under the percent


def box(kind, player):
    """The box of a kind ('percent', 'stocks', 'name') for player 0 (left) or 1 (right)."""
    x0, y0, x1, y1 = {"percent": PERCENT, "stocks": STOCKS, "name": NAME}[kind]
    dx = P2_OFFSET * player
    return x0 + dx, y0, x1 + dx, y1


def crop(frame, kind, player):
    """Crops a box out of a frame of any size, scaling the 1080p box to fit."""
    h, w = frame.shape[:2]
    sx, sy = w / 1920, h / 1080
    x0, y0, x1, y1 = box(kind, player)
    return frame[round(y0 * sy):round(y1 * sy), round(x0 * sx):round(x1 * sx)]
