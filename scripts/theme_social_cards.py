#!/usr/bin/env python3
"""
Draws the cards that Twitter and the like show for the themes' covers, /shutter,
/dead, and /soundings, from the page in originals/themes/<theme>/card.html:

    python3 scripts/theme_social_cards.py            # all of them
    python3 scripts/theme_social_cards.py dead       # one of them
    python3 scripts/theme_social_cards.py --out tmp  # somewhere else, to compare

They use the site's own art, fonts, and stylesheets, so draw them again after
changing how a cover looks. Twitter keeps an image for as long as its address is
the same, so also change its name here and in build.go to replace one that's
been published.

Needs Google Chrome (CHROME overrides where it is) and ImageMagick.
"""

import argparse
import functools
import http.server
import os
import pathlib
import subprocess
import tempfile
import threading

CHROME = os.environ.get("CHROME", "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome")
ROOT = pathlib.Path(__file__).resolve().parent.parent
SIZE = (1200, 630)  # the same as other cards, in internal/socialcard
THEMES = {"dead": "card", "shutter": "card", "soundings": "card-2"}  # and the names of their images


class Handler(http.server.SimpleHTTPRequestHandler):
    def log_message(self, *args):
        pass


def draw(theme, port, tmp, out):
    png = tmp / f"{theme}.png"
    # Drawn at twice the size and scaled down, which is smoother for small dots.
    subprocess.run([CHROME, "--headless", f"--user-data-dir={tmp / 'chrome'}", "--hide-scrollbars",
                    "--force-device-scale-factor=2", "--window-size=%d,%d" % SIZE, "--virtual-time-budget=10000",
                    f"--screenshot={png}", f"http://127.0.0.1:{port}/{theme}.html"],
                   check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    out.mkdir(parents=True, exist_ok=True)
    target = out / f"{THEMES[theme]}@2x.jpg"
    subprocess.run(["magick", png, "-resize", "%dx%d!" % SIZE, "-strip", "-sampling-factor", "4:4:4",
                    "-quality", "88", target], check=True)
    print(f"{target} ({target.stat().st_size // 1024} KB)")


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("themes", nargs="*", metavar="theme", help=" or ".join(THEMES))
    parser.add_argument("--out", type=pathlib.Path, help="directory to put them in")
    args = parser.parse_args()
    for theme in args.themes:
        if theme not in THEMES:
            parser.error(f"no theme called {theme}")

    with tempfile.TemporaryDirectory() as name:
        # Served like the site is, because browsers don't allow masks from files.
        tmp = pathlib.Path(name)
        site = tmp / "site"
        site.mkdir()
        (site / "assets").symlink_to(ROOT / "content")
        for theme in THEMES:
            (site / f"{theme}.html").symlink_to(ROOT / "originals/themes" / theme / "card.html")

        server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), functools.partial(Handler, directory=site))
        threading.Thread(target=server.serve_forever, daemon=True).start()
        for theme in args.themes or THEMES:
            draw(theme, server.server_port, tmp, (args.out or ROOT / "content/images/themes") / theme)
        server.shutdown()


if __name__ == "__main__":
    main()
