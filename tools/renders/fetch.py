"""Downloads SSBU's full-body fighter renders into web/public/renders/<id>.webp.

Source: the official site, https://www.smashbros.com/assets_v2/img/fighter/<name>/main.png
(the default costume). The site draws the three Miis in one picture, so theirs are the game's
own portraits from TournamentStreamHelper's assets (github.com/joaorb64/StreamHelperAssets,
games/ssbu/full). Run it again after adding a character to characters.Characters
and to FIGHTERS below:

    python3 -I tools/renders/fetch.py <empty download dir> [web/public/renders]

Needs Pillow. Random (1746) has no render: the graphic falls back to its stock icon.
"""

import sys
import time
import urllib.request
from pathlib import Path

from PIL import Image

SOURCE = "https://www.smashbros.com/assets_v2/img/fighter/{name}/main.png"

# The longest side, in pixels: the winner's render is drawn about this tall at 1920x1080.
SIZE = 768

STREAM_HELPER = "https://raw.githubusercontent.com/joaorb64/StreamHelperAssets/main/games/ssbu/full/chara_1_{name}_00.png"

# start.gg character ID -> the official site's name for the fighter.
FIGHTERS = {
    1271: "bayonetta",
    1272: "bowser_jr",
    1273: "bowser",
    1274: "captain_falcon",
    1275: "cloud",
    1276: "corrin",
    1277: "daisy",
    1278: "dark_pit",
    1279: "diddy_kong",
    1280: "donkey_kong",
    1282: "dr_mario",
    1283: "duck_hunt",
    1285: "falco",
    1286: "fox",
    1287: "ganondorf",
    1289: "greninja",
    1290: "ice_climbers",
    1291: "ike",
    1292: "inkling",
    1293: "jigglypuff",
    1294: "king_dedede",
    1295: "kirby",
    1296: "link",
    1297: "little_mac",
    1298: "lucario",
    1299: "lucas",
    1300: "lucina",
    1301: "luigi",
    1302: "mario",
    1304: "marth",
    1305: "mega_man",
    1307: "meta_knight",
    1310: "mewtwo",
    1311: "miifighter",
    1313: "ness",
    1314: "olimar",
    1315: "pac_man",
    1316: "palutena",
    1317: "peach",
    1318: "pichu",
    1319: "pikachu",
    1320: "pit",
    1321: "pokemon_trainer",
    1322: "ridley",
    1323: "rob",
    1324: "robin",
    1325: "rosalina_and_luma",
    1326: "roy",
    1327: "ryu",
    1328: "samus",
    1329: "sheik",
    1330: "shulk",
    1331: "snake",
    1332: "sonic",
    1333: "toon_link",
    1334: "villager",
    1335: "wario",
    1336: "wii_fit_trainer",
    1337: "wolf",
    1338: "yoshi",
    1339: "young_link",
    1340: "zelda",
    1341: "zero_suit_samus",
    1405: "mr_game_and_watch",
    1406: "incineroar",
    1407: "king_k_rool",
    1408: "dark_samus",
    1409: "chrom",
    1410: "ken",
    1411: "simon",
    1412: "richter",
    1413: "isabelle",
    1414: "miiswordsman",
    1415: "miigunner",
    1441: "piranha_plant",
    1453: "joker",
    1526: "dq_hero",
    1530: "banjo_and_kazooie",
    1532: "terry",
    1539: "byleth",
    1747: "minmin",
    1766: "steve",
    1777: "sephiroth",
    1795: "pyra",
    1846: "kazuya",
    1897: "sora",
}

MIIS = {1311, 1414, 1415}


def download(character: int, name: str, directory: Path) -> Path:
    path = directory / f"{name}.png"
    if not path.exists():
        url = (STREAM_HELPER if character in MIIS else SOURCE).format(name=name)
        request = urllib.request.Request(url, headers={"User-Agent": "Mozilla/5.0"})
        with urllib.request.urlopen(request, timeout=60) as response:
            path.write_bytes(response.read())
        time.sleep(0.2)
    return path


def convert(source: Path, target: Path) -> None:
    image = Image.open(source)
    image.load()
    if image.format != "PNG":
        raise ValueError(f"{source} is {image.format}, not a PNG")
    image = image.convert("RGBA")
    image = image.crop(image.getchannel("A").getbbox())
    image.thumbnail((SIZE, SIZE), Image.LANCZOS)
    image.save(target, "WEBP", quality=82, method=6)


def main() -> None:
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    downloads = Path(sys.argv[1])
    renders = Path(sys.argv[2] if len(sys.argv) > 2 else "web/public/renders")
    downloads.mkdir(parents=True, exist_ok=True)
    renders.mkdir(parents=True, exist_ok=True)
    failed = []
    for character, name in FIGHTERS.items():
        try:
            convert(download(character, name, downloads), renders / f"{character}.webp")
        except Exception as error:  # noqa: BLE001: one missing fighter shouldn't stop the rest
            failed.append(f"{character} {name}: {error}")
    for line in failed:
        print(line, file=sys.stderr)
    print(f"{len(FIGHTERS) - len(failed)} renders in {renders}")
    if failed:
        sys.exit(1)


if __name__ == "__main__":
    main()
