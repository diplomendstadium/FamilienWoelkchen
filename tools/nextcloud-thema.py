#!/usr/bin/env python3
"""tools/nextcloud-thema.py – Bilder des Nextcloud-Themings (SPEC.md 10.2).

Nextcloud erscheint im Stil der übrigen Seiten: Synthwave-Gitter, violetter
Himmel, Neon-Wölkchen. Das Skript schreibt

  internal/nextcloud/thema/hintergrund.svg  (Hintergrund für Anmeldung und Dashboard)
  internal/nextcloud/thema/logo.svg         (Wölkchen auf transparentem Grund)
  internal/nextcloud/thema/favicon.png      (256 px; Nextcloud nimmt SVG als
                                             Favicon nur mit Imagick an)

und für die schlichten Erscheinungsbilder (SPEC.md 10.1) Logo und Favicon
als logo-hell.svg, favicon-hell.png, logo-dunkel.svg und favicon-dunkel.png:
dasselbe Wölkchen in den Farben von „Schlicht hell“ und „Schlicht dunkel“,
ohne Hintergrundbild (Nextcloud zeigt dort eine einfarbige Fläche).

Die PNG-Datei rendert ein lokales Firefox im Headless-Modus (ImageMagick
verliert Verläufe und Konturen). Aufruf aus dem
Repository-Wurzelverzeichnis: python3 -I tools/nextcloud-thema.py
"""
import pathlib
import shutil
import subprocess
import sys
import tempfile

ZIEL = pathlib.Path(__file__).resolve().parent.parent / "internal" / "nextcloud" / "thema"

GRUND_OBEN, GRUND_UNTEN, FLAECHE = "#2a0f45", "#0f0820", "#1c0f36"
RAND, AKZENT, MAGENTA, GELB = "#7a52ff", "#3ff2ff", "#ff2bd6", "#ffd36b"

# Wolke wie bei den Werkzeug-Symbolen: drei Bögen über einer Grundlinie
# (Koordinaten im 512er-Raster).
WOLKE = "M128 356A64 64 0 0 1 146 232A108 108 0 0 1 342 194A86 86 0 0 1 386 356Z"


def hintergrund() -> str:
    b, h, horizont, mitte = 1920, 1080, 660, 960
    teile = [
        f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {b} {h}" preserveAspectRatio="xMidYMid slice">',
        "<defs>",
        f'<linearGradient id="himmel" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="{GRUND_UNTEN}"/>'
        f'<stop offset=".55" stop-color="{GRUND_OBEN}"/><stop offset="1" stop-color="#4a1260"/></linearGradient>',
        f'<linearGradient id="sonne" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="{GELB}"/>'
        f'<stop offset="1" stop-color="{MAGENTA}"/></linearGradient>',
        f'<linearGradient id="boden" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#1a0a30"/>'
        f'<stop offset="1" stop-color="{GRUND_UNTEN}"/></linearGradient>',
        f'<radialGradient id="glimmen" cx=".5" cy="1" r=".6"><stop offset="0" stop-color="{MAGENTA}" stop-opacity=".45"/>'
        f'<stop offset="1" stop-color="{MAGENTA}" stop-opacity="0"/></radialGradient>',
        "</defs>",
        f'<rect width="{b}" height="{horizont}" fill="url(#himmel)"/>',
        f'<rect y="{horizont - 360}" width="{b}" height="360" fill="url(#glimmen)"/>',
    ]
    # Sterne an festen Stellen.
    for i, (x, y, r) in enumerate([(140, 90, 2), (420, 170, 1.5), (700, 60, 2), (1210, 120, 1.5), (1490, 70, 2.5),
                                   (1760, 190, 1.5), (300, 330, 1.5), (1640, 380, 2), (880, 240, 1.2), (1080, 40, 1.8)]):
        teile.append(f'<circle cx="{x}" cy="{y}" r="{r}" fill="#ffffff" fill-opacity="{.5 + (i % 3) * .15:.2f}"/>')
    # Sonne mit Streifen in der unteren Hälfte.
    r = 250
    teile.append(f'<circle cx="{mitte}" cy="{horizont}" r="{r}" fill="url(#sonne)"/>')
    y, dicke = horizont - 110, 6
    while y < horizont:
        teile.append(f'<rect x="{mitte - r}" y="{y}" width="{2 * r}" height="{dicke}" fill="#3a1050"/>')
        y += 26
        dicke += 3
    # Wolke über der Sonne, leuchtend.
    teile.append(f'<g transform="translate({mitte - 283} {horizont - 625}) scale(1.1)">'
                 f'<path d="{WOLKE}" fill="{AKZENT}" fill-opacity=".12" stroke="{AKZENT}" stroke-opacity=".35" stroke-width="34" stroke-linejoin="round"/>'
                 f'<path d="{WOLKE}" fill="{FLAECHE}" fill-opacity=".88" stroke="{AKZENT}" stroke-width="12" stroke-linejoin="round"/></g>')
    # Boden mit perspektivischem Gitter.
    teile.append(f'<rect y="{horizont}" width="{b}" height="{h - horizont}" fill="url(#boden)"/>')
    linien = []
    for k in range(-14, 15):
        unten = mitte + k * 210
        linien.append(f"M{mitte + k * 18} {horizont}L{unten} {h}")
    abstand, y = 8.0, float(horizont)
    while y < h:
        linien.append(f"M0 {y:.1f}H{b}")
        abstand *= 1.32
        y += abstand
    teile.append(f'<path d="{" ".join(linien)}" stroke="{RAND}" stroke-opacity=".75" stroke-width="2.5" fill="none"/>')
    teile.append(f'<path d="M0 {horizont}H{b}" stroke="{MAGENTA}" stroke-width="4"/>')
    teile.append("</svg>")
    return "".join(teile)


def logo(flaeche: str = FLAECHE, kontur: str = AKZENT, augen: str = MAGENTA) -> str:
    return ('<svg xmlns="http://www.w3.org/2000/svg" viewBox="68 126 380 250">'
            f'<path d="{WOLKE}" fill="{flaeche}" stroke="{kontur}" stroke-width="20" stroke-linejoin="round"/>'
            f'<circle cx="214" cy="300" r="13" fill="{augen}"/><circle cx="300" cy="300" r="13" fill="{augen}"/></svg>')


def favicon() -> str:
    # Randlos: Der Bildschirmfoto-Weg kennt keine Transparenz.
    return ('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512">'
            f'<rect width="512" height="512" fill="{GRUND_OBEN}"/>'
            f'<path d="M40 418H472M20 462H492M256 384V512M176 384L110 512M336 384L402 512" stroke="{RAND}" stroke-width="6" fill="none"/>'
            f'<path d="{WOLKE}" fill="{FLAECHE}" stroke="{AKZENT}" stroke-width="22" stroke-linejoin="round"/>'
            f'<circle cx="214" cy="300" r="15" fill="{MAGENTA}"/><circle cx="300" cy="300" r="15" fill="{MAGENTA}"/></svg>')


# Schlichte Erscheinungsbilder: Grund, Fläche des Wölkchens und Akzent wie in
# internal/verwaltung/web/schlicht-hell.css und schlicht-dunkel.css.
SCHLICHT = {"hell": ("#f7f5f0", "#ffffff", "#0e6655"), "dunkel": ("#1c1a17", "#25221e", "#e3b766")}


def favicon_schlicht(grund: str, flaeche: str, akzent: str) -> str:
    return ('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512">'
            f'<rect width="512" height="512" fill="{grund}"/>'
            f'<path d="{WOLKE}" fill="{flaeche}" stroke="{akzent}" stroke-width="22" stroke-linejoin="round"/>'
            f'<circle cx="214" cy="300" r="15" fill="{akzent}"/><circle cx="300" cy="300" r="15" fill="{akzent}"/></svg>')


def png(firefox: str, svg: str, ziel: pathlib.Path) -> None:
    with tempfile.TemporaryDirectory() as tmp:
        quelle = pathlib.Path(tmp) / "favicon.html"
        quelle.write_text("<!doctype html><style>html,body{margin:0}svg{display:block;width:256px;height:256px}</style>"
                          + svg, encoding="utf-8")
        profil = pathlib.Path(tmp) / "profil"
        profil.mkdir()
        subprocess.run([firefox, "--headless", "--no-remote", "--profile", str(profil), "--window-size=256,256",
                        "--screenshot", str(ziel), quelle.as_uri()],
                       check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=120)


def main() -> int:
    firefox = shutil.which("firefox")
    if not firefox:
        print("Firefox fehlt", file=sys.stderr)
        return 1
    ZIEL.mkdir(parents=True, exist_ok=True)
    (ZIEL / "hintergrund.svg").write_text(hintergrund() + "\n", encoding="utf-8")
    (ZIEL / "logo.svg").write_text(logo() + "\n", encoding="utf-8")
    png(firefox, favicon(), ZIEL / "favicon.png")
    for name, (grund, flaeche, akzent) in SCHLICHT.items():
        (ZIEL / f"logo-{name}.svg").write_text(logo(flaeche, akzent, akzent) + "\n", encoding="utf-8")
        png(firefox, favicon_schlicht(grund, flaeche, akzent), ZIEL / f"favicon-{name}.png")
    print("Nextcloud-Thema nach internal/nextcloud/thema geschrieben")
    return 0


if __name__ == "__main__":
    sys.exit(main())
