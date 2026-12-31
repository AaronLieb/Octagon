"""Downloads SSBU's full-body fighter renders and stock icons, in all eight costumes.

Writes web/public/renders/<id>/<costume>.webp and web/public/characters/<id>/<costume>.webp,
by start.gg character ID and costume 1 to 8. Both come from TournamentStreamHelper's assets
(github.com/joaorb64/StreamHelperAssets, games/ssbu): the renders from website/ (the official
site's renders of every costume), the icons from base_files/icon/. The site draws the three Miis
in one picture, so theirs are the game's own portraits (full/). A Mii has one costume.
Run it again after adding a character to characters.Characters and to FIGHTERS below:

    python3 -I tools/renders/fetch.py <empty download dir> [web/public]

Needs Pillow. Random (1746) has neither: the graphic draws its stock icon, characters/1746.webp.
"""

import sys
import time
import urllib.request
from concurrent.futures import ProcessPoolExecutor
from pathlib import Path

from PIL import Image

ASSETS = "https://raw.githubusercontent.com/joaorb64/StreamHelperAssets/main/games/ssbu/"
WEBSITE = ASSETS + "website/{name}_{n}.png"
FULL = ASSETS + "full/chara_1_{name}_0{n}.png"
ICON = ASSETS + "base_files/icon/chara_2_{name}_0{n}.png"

# The longest side, in pixels: the winner's render is drawn about this tall at 1920x1080.
SIZE = 768
ICON_SIZE = 64
COSTUMES = 8

# start.gg character ID -> the game's name for the fighter, from base_files/config.json's
# character_to_codename.
FIGHTERS = {
    1271: "bayonetta",
    1272: "koopajr",
    1273: "koopa",
    1274: "captain",
    1275: "cloud",
    1276: "kamui",
    1277: "daisy",
    1278: "pitb",
    1279: "diddy",
    1280: "donkey",
    1282: "mariod",
    1283: "duckhunt",
    1285: "falco",
    1286: "fox",
    1287: "ganon",
    1289: "gekkouga",
    1290: "ice_climber",
    1291: "ike",
    1292: "inkling",
    1293: "purin",
    1294: "dedede",
    1295: "kirby",
    1296: "link",
    1297: "littlemac",
    1298: "lucario",
    1299: "lucas",
    1300: "lucina",
    1301: "luigi",
    1302: "mario",
    1304: "marth",
    1305: "rockman",
    1307: "metaknight",
    1310: "mewtwo",
    1311: "miifighter",
    1313: "ness",
    1314: "pikmin",
    1315: "pacman",
    1316: "palutena",
    1317: "peach",
    1318: "pichu",
    1319: "pikachu",
    1320: "pit",
    1321: "ptrainer",
    1322: "ridley",
    1323: "robot",
    1324: "reflet",
    1325: "rosetta",
    1326: "roy",
    1327: "ryu",
    1328: "samus",
    1329: "sheik",
    1330: "shulk",
    1331: "snake",
    1332: "sonic",
    1333: "toonlink",
    1334: "murabito",
    1335: "wario",
    1336: "wiifit",
    1337: "wolf",
    1338: "yoshi",
    1339: "younglink",
    1340: "zelda",
    1341: "szerosuit",
    1405: "gamewatch",
    1406: "gaogaen",
    1407: "krool",
    1408: "samusd",
    1409: "chrom",
    1410: "ken",
    1411: "simon",
    1412: "richter",
    1413: "shizue",
    1414: "miiswordsman",
    1415: "miigunner",
    1441: "packun",
    1453: "jack",
    1526: "brave",
    1530: "buddy",
    1532: "dolly",
    1539: "master",
    1747: "tantan",
    1766: "pickel",
    1777: "edge",
    1795: "eflame",
    1846: "demon",
    1897: "trail",
}

MIIS = {1311, 1414, 1415}

# The site's Pokémon Trainer stands alone; this one has the three Pokémon with them.
WEBSITE_NAMES = {"ptrainer": "_ptrainer_team"}


def download(url: str, path: Path) -> Path:
    if not path.exists():
        request = urllib.request.Request(url, headers={"User-Agent": "Mozilla/5.0"})
        with urllib.request.urlopen(request, timeout=120) as response:
            path.write_bytes(response.read())
        time.sleep(0.1)
    return path


def open_png(source: Path) -> Image.Image:
    image = Image.open(source)
    image.load()
    if image.format != "PNG":
        raise ValueError(f"{source} is {image.format}, not a PNG")
    return image.convert("RGBA")


def convert_render(source: Path, target: Path) -> None:
    image = open_png(source)
    image = image.crop(image.getchannel("A").getbbox())
    image.thumbnail((SIZE, SIZE), Image.LANCZOS)
    image.save(target, "WEBP", quality=82, method=6)


def convert_icon(source: Path, target: Path) -> None:
    image = open_png(source)
    if image.size != (ICON_SIZE, ICON_SIZE):
        image = image.resize((ICON_SIZE, ICON_SIZE), Image.LANCZOS)
    image.save(target, "WEBP", lossless=True, method=6)


def fetch(character: int, name: str, downloads: Path, public: Path) -> None:
    renders = public / "renders" / str(character)
    icons = public / "characters" / str(character)
    renders.mkdir(parents=True, exist_ok=True)
    icons.mkdir(parents=True, exist_ok=True)
    for n in range(1 if character in MIIS else COSTUMES):
        if character in MIIS:
            url, file = FULL.format(name=name, n=n), f"full_{name}_{n}.png"
        else:
            site = WEBSITE_NAMES.get(name, name)
            url, file = WEBSITE.format(name=site, n=n), f"website_{site}_{n}.png"
        convert_render(download(url, downloads / file), renders / f"{n + 1}.webp")
        icon = download(ICON.format(name=name, n=n), downloads / f"icon_{name}_{n}.png")
        convert_icon(icon, icons / f"{n + 1}.webp")


def main() -> None:
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    downloads = Path(sys.argv[1])
    public = Path(sys.argv[2] if len(sys.argv) > 2 else "web/public")
    downloads.mkdir(parents=True, exist_ok=True)
    failed = []
    # Encoding the renders takes most of the time, and one core per fighter.
    with ProcessPoolExecutor() as pool:
        jobs = {(character, name): pool.submit(fetch, character, name, downloads, public) for character, name in FIGHTERS.items()}
    for (character, name), job in jobs.items():
        try:
            job.result()
        except Exception as error:  # noqa: BLE001: one missing fighter shouldn't stop the rest
            failed.append(f"{character} {name}: {error}")
    for line in failed:
        print(line, file=sys.stderr)
    print(f"{len(FIGHTERS) - len(failed)} fighters in {public}")
    if failed:
        sys.exit(1)


if __name__ == "__main__":
    main()
