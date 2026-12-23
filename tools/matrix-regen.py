#!/usr/bin/env python3
"""tools/matrix-regen.py – Zeichenregen des Erscheinungsbilds „Matrix“ (SPEC.md 10.1).

Das Skript schreibt

  internal/verwaltung/web/matrix-regen.css    (drei Ebenen für die eigenen Seiten)
  internal/nextcloud/thema/hintergrund-matrix.svg  (Hintergrund von Nextcloud)

Die Zeichen sind eigene Strichzeichnungen im Raster 10×14, keine Schrift: So
sieht der Regen auf jedem Gerät gleich aus, auch ohne japanische Schriftarten.
Jede Ebene ist eine nahtlos wiederholbare Kachel, die im Stylesheet als
data-URI steht; bewegt wird nur die Ebene (transform), nichts neu gezeichnet.
Reproduzierbar mit festen Startwerten; ein Test vergleicht den Kontrast mit den
hier erzeugten Farben. Aufruf aus dem Repository-Wurzelverzeichnis:
python3 -I tools/matrix-regen.py
"""
import pathlib
import random
import re

WURZEL = pathlib.Path(__file__).resolve().parent.parent
CSS = WURZEL / "internal" / "verwaltung" / "web" / "matrix-regen.css"
SVG = WURZEL / "internal" / "nextcloud" / "thema" / "hintergrund-matrix.svg"

ZEICHEN = """M1 3H9M7 3Q7 9 2 13|M1 5H9M5 1V13M5 6L1 11|M2 2H8V12H2Z|M1 4H9L4 13M3 8L8 12|M5 1V13M1 7H9
M2 2V8M8 2Q8 10 3 13|M1 3H9M5 3V12M1 12H9|M2 1V13M2 6L9 9|M1 2H9Q8 7 5 8M5 5Q5 11 2 13
M2 3L4 6M6 2L7 5M9 3Q8 11 3 13|M1 2H9M1 7H9M6 7Q6 11 3 13|M8 1L2 7L8 13|M1 4H9V7M5 1V4M1 4V7M9 7Q8 12 4 13
M2 2H8M1 6H9M3 10H8M8 10V13|M2 1V9M7 1Q8 10 3 13M1 5H9|M1 12Q6 9 8 2M3 4L9 10|M3 1V11Q3 13 9 12M1 6L9 4
M5 1L1 8M4 4H9Q8 11 2 13|M5 1V13M2 3L5 1|M2 3Q5 0 8 3Q8 7 2 13H8|M2 2H8L4 6Q9 7 8 11Q5 14 2 12|M7 13V1L1 9H9
M8 2H2V6Q8 5 8 10Q6 14 2 12|M2 2H8L4 13|M2 5H8M2 9H8|M5 2V12M1 7H9M2 3L8 11M8 3L2 11|M1 2V12M4 2V12M8 2L6 7L8 12
M1 13L5 2L9 13M3 9H7""".replace("\n", "|").split("|")

# Zelle eines Zeichens in Rastereinheiten.
BREITE, HOEHE = 13, 17
STUFEN = 7


def versetzt(pfad: str, dx: int, dy: int) -> str:
    """Verschiebt einen Pfad aus absoluten Befehlen M, L, H, V, Q, Z."""
    aus = []
    for befehl, werte in re.findall(r"([MLHVQZ])([^MLHVQZ]*)", pfad):
        z = [int(w) for w in werte.split()]
        if befehl == "H":
            z = [z[0] + dx]
        elif befehl == "V":
            z = [z[0] + dy]
        else:
            z = [w + (dy if i % 2 else dx) for i, w in enumerate(z)]
        aus.append(befehl + " ".join(map(str, z)))
    return "".join(aus)


def tropfen(start: int, spalten: int, zeilen: int, anzahl: int, laenge: tuple, kopf: str, farbe: str, kraft: float) -> str:
    """Zeichnet anzahl fallende Zeichenketten: heller Kopf unten, darüber der verblassende Schweif."""
    r = random.Random(start)
    gruppen: dict = {}
    for spalte in r.sample(range(spalten), anzahl):
        n, zeile = r.randint(*laenge), r.randrange(zeilen)
        for i in range(n):
            stufe = 0 if i == 0 else 1 + int((i - 1) * STUFEN / n)
            gruppen.setdefault(stufe, []).append(
                versetzt(r.choice(ZEICHEN), spalte * BREITE, ((zeile - i) % zeilen) * HOEHE))
    teile = []
    for stufe in sorted(gruppen):
        a = kraft if stufe == 0 else kraft * .82 * (1 - (stufe - .5) / STUFEN) ** 1.25
        teile.append(f"<path stroke='{farbe if stufe else kopf}' stroke-opacity='{a:.2f}' d='{''.join(gruppen[stufe])}'/>")
    return "".join(teile)


def kachel(zoom: float, start: int, spalten: int, zeilen: int, *rest) -> tuple:
    b, h = spalten * BREITE, zeilen * HOEHE
    pb, ph = round(b * zoom), round(h * zoom)
    return (f"<svg xmlns='http://www.w3.org/2000/svg' width='{pb}' height='{ph}' viewBox='0 0 {b} {h}' preserveAspectRatio='none'>"
            "<g fill='none' stroke-width='1.6' stroke-linecap='round' stroke-linejoin='round'>"
            + tropfen(start, spalten, zeilen, *rest) + "</g></svg>"), pb, ph


# Selektor, Sekunden je Kachelhöhe und Kachel: Vergrößerung, Startwert, Spalten,
# Zeilen, Tropfen, Länge, Farbe des Kopfes, Farbe des Schweifs, Deckkraft.
EBENEN = [
    ("html::before", 15, (1.08, 11, 67, 64, 36, (9, 22), "#e6ffec", "#00e64a", .62)),
    ("html::after", 11, (1.45, 12, 47, 58, 20, (10, 24), "#f0fff3", "#19ff62", .85)),
    ("body::before", 24, (.8, 13, 97, 73, 46, (8, 20), "#9dffb8", "#00b83c", .45)),
]


def stylesheet() -> str:
    regeln, bewegung, bilder = [], [], []
    for nr, (wahl, dauer, werte) in enumerate(EBENEN, 1):
        svg, b, h = kachel(*werte)
        uri = "data:image/svg+xml," + svg.replace("%", "%25").replace("#", "%23").replace("<", "%3C").replace(">", "%3E")
        regeln.append(f'  {wahl} {{ top: -{h}px; background: url("{uri}") 0 0 / {b}px {h}px; }}\n')
        bewegung.append(f"  {wahl} {{ animation: fw-regen-{nr} {dauer}s linear infinite; will-change: transform; }}\n")
        bilder.append(f"@keyframes fw-regen-{nr} {{ to {{ transform: translateY({h}px); }} }}\n")
    return ("/* Zeichenregen von „Matrix“, erzeugt von tools/matrix-regen.py; nicht von Hand\n"
            "   ändern. Jede Ebene ragt um eine Kachelhöhe nach oben hinaus und fällt genau\n"
            "   um diese Höhe: nahtlos, ohne Neuzeichnen. */\n"
            "@media screen and (forced-colors: none) {\n"
            "  html::before, html::after, body::before {\n"
            '    content: ""; position: fixed; z-index: -1; left: 0; right: 0; bottom: 0; pointer-events: none;\n'
            "  }\n" + "".join(regeln) + "}\n"
            "@media screen and (forced-colors: none) and (prefers-reduced-motion: no-preference) {\n"
            + "".join(bewegung) + "}\n" + "".join(bilder))


def hintergrund() -> str:
    """Hintergrundbild für Nextcloud, dunkler als auf den eigenen Seiten. Es steht
    still: Bewegt zeichnete der Browser es in jedem Einzelbild neu (gemessen 2,6
    Prozessorkerne ohne Grafikbeschleunigung statt unter 0,1)."""
    b, h = 1920, 1088
    teile = [f"<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 {b} {h}' preserveAspectRatio='xMidYMid slice'>"]
    ebenen = [(1.0, 31, 147, 64, 62, (9, 24), "#c9ffd8", "#00d646", .5), (1.6, 32, 92, 40, 26, (8, 18), "#e6ffec", "#19ff62", .6)]
    teile.append(f"<rect width='{b}' height='{h}' fill='#000'/>")
    for zoom, *werte in ebenen:
        teile.append("<g fill='none' stroke-width='1.6' stroke-linecap='round' stroke-linejoin='round' "
                     f"transform='scale({zoom})'>{tropfen(*werte)}</g>")
    return "".join(teile).replace("'", '"') + "</svg>\n"


if __name__ == "__main__":
    CSS.write_text(stylesheet(), encoding="utf-8")
    SVG.write_text(hintergrund(), encoding="utf-8")
    print(f"{CSS.stat().st_size} Byte Stylesheet, {SVG.stat().st_size} Byte Nextcloud-Hintergrund")
