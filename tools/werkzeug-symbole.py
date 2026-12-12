#!/usr/bin/env python3
"""tools/werkzeug-symbole.py – Symbole der Werkzeuge und Lernspiele (SPEC.md 10.1, 10.5).

Alle Werkzeuge und Lernspiele teilen dasselbe Neon-Wölkchen auf dunklem Violett;
nur das Zeichen in der Wolke unterscheidet sie. Das Skript schreibt je Werkzeug

  internal/sonstiges/symbole/NAME.svg       (Favicon, abgerundet)
  internal/sonstiges/symbole/NAME-180.png   (Apple-Startbildschirm, randlos)
  internal/sonstiges/symbole/NAME-192.png   (Manifest)
  internal/sonstiges/symbole/NAME-512.png   (Manifest)

und für die Lernspiele (1x1-Trainer, Erdkundig und ihre Startseite) dieselben
Dateien unter internal/lernen/web/symbole/.

Die PNG-Dateien rendert ein lokales Chromium im Headless-Modus. Aufruf aus dem
Repository-Wurzelverzeichnis: python3 -I tools/werkzeug-symbole.py
"""
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile

WURZEL = pathlib.Path(__file__).resolve().parent.parent / "internal"
ZIEL = WURZEL / "sonstiges" / "symbole"
ZIEL_LERNEN = WURZEL / "lernen" / "web" / "symbole"
LERNSPIELE = {"einmaleins", "erdkundig", "lernspiele"}

GRUND_OBEN, GRUND_UNTEN = "#2a0f45", "#0f0820"
RAND, AKZENT, MAGENTA, GIFT, GELB = "#7a52ff", "#3ff2ff", "#ff2bd6", "#b6ff3b", "#ffd36b"

# Wolke: drei Bögen über einer geraden Grundlinie.
WOLKE = "M128 356A64 64 0 0 1 146 232A108 108 0 0 1 342 194A86 86 0 0 1 386 356Z"

ZEICHEN = {
    # Schallwelle: fünf Balken.
    "audioteppich": f'<g stroke="{MAGENTA}" stroke-width="22" stroke-linecap="round">'
                    '<path d="M196 270v30M228 250v70M260 235v100M292 250v70M324 270v30"/></g>',
    # Ball mit Naht.
    "einhornball": f'<circle cx="258" cy="284" r="52" fill="{GIFT}"/>'
                   f'<path d="M210 266c30 12 66 12 96 0M226 316c22-28 44-36 66-33" fill="none" '
                   f'stroke="{GRUND_UNTEN}" stroke-width="9" stroke-linecap="round"/>'
                   '<circle cx="240" cy="264" r="11" fill="#ffffff" fill-opacity=".55"/>',
    # Malzeichen.
    "einmaleins": f'<path d="M218 244l80 80M298 244l-80 80" stroke="{GIFT}" stroke-width="30" '
                  'stroke-linecap="round"/>',
    # Globus.
    "erdkundig": f'<g fill="none" stroke="{GIFT}" stroke-width="12">'
                 '<circle cx="258" cy="284" r="56"/><ellipse cx="258" cy="284" rx="24" ry="56"/>'
                 '<path d="M202 284h112M210 256h96M210 312h96"/></g>',
    # Lernspiele: aufgeschlagenes Buch.
    "lernspiele": f'<g fill="none" stroke="{GIFT}" stroke-width="12" stroke-linejoin="round">'
                  '<path d="M258 256c-18-14-42-18-62-16v74c20-2 44 2 62 16c18-14 42-18 62-16v-74c-20-2-44 2-62 16z"/>'
                  '<path d="M258 256v74"/></g>',
    # Zählerblitz.
    "zaehlerstaende": f'<path d="M272 232l-50 62h38l-14 46 52-68h-38z" fill="{GELB}" '
                      f'stroke="{GELB}" stroke-width="8" stroke-linejoin="round"/>',
    # Angebissener Keks mit Schokostückchen.
    "cookiecollector": f'<circle cx="258" cy="286" r="54" fill="{GELB}"/>'
                       '<circle cx="306" cy="246" r="22" fill="#1c0f36"/>'
                       f'<g fill="{GRUND_OBEN}"><circle cx="236" cy="266" r="9"/><circle cx="270" cy="270" r="7"/>'
                       '<circle cx="258" cy="304" r="9"/><circle cx="228" cy="300" r="7"/><circle cx="290" cy="300" r="8"/></g>',
    # Auto von der Seite.
    "kfzkosten": f'<path d="M202 306h112q10 0 10-10v-18q0-10-10-10h-16l-18-26q-3-4-8-4h-28q-5 0-8 4l-18 26h-16'
                 f'q-10 0-10 10v18q0 10 10 10z" fill="{MAGENTA}"/>'
                 '<path d="M228 264l14-18h12v18zM262 264v-18h12l14 18z" fill="#1c0f36"/>'
                 f'<g fill="#1c0f36" stroke="{MAGENTA}" stroke-width="8"><circle cx="226" cy="306" r="17"/>'
                 '<circle cx="290" cy="306" r="17"/></g>',
}


def svg(zeichen: str, rund: bool) -> str:
    rx = ' rx="112"' if rund else ""
    return (
        '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512">'
        '<defs><linearGradient id="g" x1="0" y1="0" x2="0" y2="1">'
        f'<stop offset="0" stop-color="{GRUND_OBEN}"/><stop offset="1" stop-color="{GRUND_UNTEN}"/>'
        '</linearGradient></defs>'
        f'<rect width="512" height="512"{rx} fill="url(#g)"/>'
        f'<g stroke="{RAND}" stroke-opacity=".4" stroke-width="6" fill="none">'
        '<path d="M40 418H472M20 462H492M256 384V512M176 384L110 512M336 384L402 512"/></g>'
        f'<path d="{WOLKE}" fill="#1c0f36" stroke="{AKZENT}" stroke-width="20" stroke-linejoin="round"/>'
        f'{ZEICHEN[zeichen]}</svg>'
    )


def rendern(chrome: str, svgtext: str, groesse: int, ziel: pathlib.Path) -> None:
    with tempfile.TemporaryDirectory() as tmp:
        quelle = pathlib.Path(tmp) / "s.html"
        quelle.write_text(
            "<!doctype html><style>html,body{margin:0;background:transparent}"
            f"svg{{display:block;width:{groesse}px;height:{groesse}px}}</style>{svgtext}",
            encoding="utf-8",
        )
        subprocess.run(
            [chrome, "--headless", "--disable-gpu", "--no-sandbox", "--hide-scrollbars",
             f"--user-data-dir={tmp}/profil", "--default-background-color=00000000",
             f"--window-size={groesse},{groesse}", f"--screenshot={ziel}", quelle.as_uri()],
            check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
        )


def main() -> int:
    chrome = shutil.which("chromium") or shutil.which("google-chrome")
    if not chrome:
        print("Chromium fehlt", file=sys.stderr)
        return 1
    for name in ZEICHEN:
        ziel = ZIEL_LERNEN if name in LERNSPIELE else ZIEL
        ziel.mkdir(parents=True, exist_ok=True)
        (ziel / f"{name}.svg").write_text(svg(name, True) + "\n", encoding="utf-8")
        for groesse in (180, 192, 512):
            rendern(chrome, svg(name, False), groesse, ziel / f"{name}-{groesse}.png")
    print(f"{len(ZEICHEN)} Symbole nach {os.path.relpath(ZIEL)} und {os.path.relpath(ZIEL_LERNEN)} geschrieben")
    return 0


if __name__ == "__main__":
    sys.exit(main())
