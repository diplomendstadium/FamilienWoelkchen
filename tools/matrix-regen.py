#!/usr/bin/env python3
"""tools/matrix-regen.py – Zeichenregen des Erscheinungsbilds „Matrix“ (SPEC.md 10.1).

Das Skript schreibt

  internal/verwaltung/web/matrix-regen.css    (Tropfen für die eigenen Seiten)
  internal/erscheinungsbild/regen.html        (deren Elemente, auf allen Seiten gleich)
  internal/nextcloud/thema/hintergrund-matrix.svg  (Hintergrund von Nextcloud)

Die Zeichen sind eigene Strichzeichnungen im Raster 10×14, keine Schrift: So
sieht der Regen auf jedem Gerät gleich aus, auch ohne japanische Schriftarten.
Jeder Tropfen ist ein eigenes kleines Element mit eigenem Tempo. Bewegt und
umgeschaltet wird nur mit transform, translate und opacity: Das erledigt der
Browser ohne Neuzeichnen und ohne Skript. Die Abfolge steht fest, wiederholt
sich wegen der verschiedenen Laufzeiten aber praktisch nie.
Reproduzierbar mit festen Startwerten. Aufruf aus dem
Repository-Wurzelverzeichnis: python3 -I tools/matrix-regen.py
"""
import pathlib
import random
import re

WURZEL = pathlib.Path(__file__).resolve().parent.parent
CSS = WURZEL / "internal" / "verwaltung" / "web" / "matrix-regen.css"
HTML = WURZEL / "internal" / "erscheinungsbild" / "regen.html"
SVG = WURZEL / "internal" / "nextcloud" / "thema" / "hintergrund-matrix.svg"

ZEICHEN = """M1 3H9M7 3Q7 9 2 13|M1 5H9M5 1V13M5 6L1 11|M2 2H8V12H2Z|M1 4H9L4 13M3 8L8 12|M5 1V13M1 7H9
M2 2V8M8 2Q8 10 3 13|M1 3H9M5 3V12M1 12H9|M2 1V13M2 6L9 9|M1 2H9Q8 7 5 8M5 5Q5 11 2 13
M2 3L4 6M6 2L7 5M9 3Q8 11 3 13|M1 2H9M1 7H9M6 7Q6 11 3 13|M8 1L2 7L8 13|M1 4H9V7M5 1V4M1 4V7M9 7Q8 12 4 13
M2 2H8M1 6H9M3 10H8M8 10V13|M2 1V9M7 1Q8 10 3 13M1 5H9|M1 12Q6 9 8 2M3 4L9 10|M3 1V11Q3 13 9 12M1 6L9 4
M5 1L1 8M4 4H9Q8 11 2 13|M5 1V13M2 3L5 1|M2 3Q5 0 8 3Q8 7 2 13H8|M2 2H8L4 6Q9 7 8 11Q5 14 2 12|M7 13V1L1 9H9
M8 2H2V6Q8 5 8 10Q6 14 2 12|M2 2H8L4 13|M2 5H8M2 9H8|M5 2V12M1 7H9M2 3L8 11M8 3L2 11|M1 2V12M4 2V12M8 2L6 7L8 12
M1 13L5 2L9 13M3 9H7""".replace("\n", "|").split("|")

# Buchstaben der Schriftzüge und des roten Zeichens, im selben Raster.
BUCHSTABEN = {
    "F": "M2 13V1H9M2 7H7", "a": "M2 6Q8 4 8 8V13M8 9Q1 8 2 11Q3 14 8 11", "m": "M1 13V6M1 8Q3 4 5 8V13M5 8Q7 4 9 8V13",
    "i": "M5 6V13M5 2V3", "l": "M4 1V11Q4 13 7 13", "e": "M2 9H8Q8 5 5 5Q2 5 2 9Q2 13 5 13Q7 13 8 12",
    "n": "M2 13V5M2 8Q3 5 5 5Q8 5 8 8V13", "W": "M1 1L3 13L5 5L7 13L9 1",
    "ö": "M5 6Q2 6 2 9Q2 13 5 13Q8 13 8 9Q8 6 5 6M3 2V3M7 2V3", "k": "M2 1V13M8 5L2 10M4 8L8 13",
    "c": "M8 6Q2 3 2 9Q2 15 8 12", "h": "M2 1V13M2 8Q3 5 5 5Q8 5 8 8V13", "f": "M8 2Q4 0 4 4V13M2 6H7",
    "z": "M2 5H8L2 13H8", "s": "M8 6Q5 4 3 6Q2 8 5 9Q8 10 7 12Q5 14 2 12",
    "d": "M8 1V13M8 8Q7 5 5 5Q2 5 2 9Q2 13 5 13Q7 13 8 10",
    "K": "M2 1V13M9 1L2 8M4 6L9 13", "A": "M1 13L5 1L9 13M3 9H7", "I": "M5 1V13M2 1H8M2 13H8",
}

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


# Tiefe: Vergrößerung, Anzahl, verschiedene Zeichenketten, Sekunden je Durchlauf, Länge, Kopf, Schweif, Deckkraft.
TIEFEN = [
    (1.45, 16, 7, (9, 13), (10, 20), "#f0fff3", "#19ff62", .9),
    (1.08, 28, 9, (13, 19), (9, 22), "#e6ffec", "#00e64a", .7),
    (.8, 22, 7, (22, 31), (8, 20), "#9dffb8", "#00b83c", .5),
]
# Schriftzüge, von unten nach oben zu lesen: Text, Sekunden je Durchlauf, Orte.
SCHRIFTZUEGE = [
    ("FamilienWölkchen", 15, (.08, .87, .31, .66, .19, .95, .42, .74)),
    ("fcknzsfckafd", 18, (.78, .24, .58, .04, .91, .37, .69)),
]
# Rote Buchstaben: Alle ROT_TAKT Sekunden fällt einer ROT_FALL Sekunden lang;
# so ist nie mehr als einer zu sehen.
ROT = [("K", (.34, .83, .12, .62, .93)), ("I", (.71, .06, .97, .27, .56)), ("A", (.16, .64, .39, .89, .02))]
ROT_TAKT, ROT_FALL, ROT_START = 40, 12, 7


def zahl(x: float) -> str:
    return f"{x:.3f}".rstrip("0").rstrip(".").replace("0.", ".", 1) if 0 < abs(x) < 1 else f"{x:.3f}".rstrip("0").rstrip(".")


def bild(zoom: float, zeilen: int, inhalt: str) -> str:
    """Bild einer Zeichenkette als data-URI fürs Stylesheet."""
    svg = (f"<svg xmlns='http://www.w3.org/2000/svg' width='{round(BREITE * zoom)}' height='{round(zeilen * HOEHE * zoom)}' "
           f"viewBox='-1 0 {BREITE} {zeilen * HOEHE}' preserveAspectRatio='none'>"
           f"<g fill='none' stroke-width='1.6' stroke-linecap='round' stroke-linejoin='round'>{inhalt}</g></svg>")
    return 'url("data:image/svg+xml,' + svg.replace("%", "%25").replace("#", "%23").replace("<", "%3C").replace(">", "%3E") + '")'


def kette(zeichen: list, farben: list) -> str:
    """Zeichen von unten (Kopf) nach oben, je mit (Farbe, Deckkraft); gleiche zusammengefasst."""
    gruppen: dict = {}
    n = len(zeichen)
    for i, (z, f) in enumerate(zip(zeichen, farben)):
        gruppen.setdefault(f, []).append(versetzt(z, 0, (n - 1 - i) * HOEHE))
    return "".join(f"<path stroke='{f}' stroke-opacity='{a:.2f}' d='{''.join(p)}'/>" for (f, a), p in gruppen.items())


def schweif(n: int, farbe: str, kraft: float) -> list:
    return [(farbe, round(kraft * .82 * (1 - (int(i * STUFEN / n) + .5) / STUFEN) ** 1.25, 2)) for i in range(n)]


def ort(h: float) -> str:
    """Waagerechter Ort 0 bis 1 über beide Felder neben der Mittelspalte."""
    return f"calc({zahl(2 * h)} * var(--feld))" if h < .5 else f"calc(100vw - {zahl(2 * (1 - h) + .001)} * var(--feld))"


def orte(name: str, stellen: tuple) -> str:
    n = len(stellen)
    return f"@keyframes {name} {{ " + " ".join(f"{zahl(100 * i / n)}% {{ translate: {ort(h)}; }}" for i, h in enumerate(stellen)) + " }\n"


def stylesheet() -> str:
    r = random.Random(211)
    still, bewegt, rahmen, nr = [], [], [], 0
    for zoom, anzahl, sorten, dauer, laenge, kopf, farbe, kraft in TIEFEN:
        bahnen = [(i + .5) / anzahl for i in range(anzahl)]
        r.shuffle(bahnen)
        for sorte in range(sorten):
            n = r.randint(*laenge)
            zeichen = [r.choice(ZEICHEN) for _ in range(n)]
            farben = [(kopf, kraft)] + schweif(n - 1, farbe, kraft)
            # Wechselnde Zeichen: zwei Sätze Ersatzzeichen auf schwarzem Grund,
            # die das ursprüngliche Zeichen zeitweise verdecken.
            stellen = r.sample(range(n), 6)
            ersatz = []
            for satz in (stellen[:3], stellen[3:]):
                teile = "".join(f"<path stroke='none' fill='#000' d='M-1 {(n - 1 - i) * HOEHE}h{BREITE}v{HOEHE}h-{BREITE}z'/>"
                                + f"<path stroke='{farben[i][0]}' stroke-opacity='{farben[i][1]:.2f}' "
                                  f"d='{versetzt(r.choice(ZEICHEN), 0, (n - 1 - i) * HOEHE)}'/>" for i in satz)
                ersatz.append(bild(zoom, n, teile))
            alle = [f".regen i:nth-of-type({nr + 1 + k})" for k in range(sorte, anzahl, sorten)]
            still.append(f"  {', '.join(alle)} {{ height: {round(n * HOEHE * zoom)}px; background-image: {bild(zoom, n, kette(zeichen, farben))}; }}\n")
            for name, e in zip(("before", "after"), ersatz):
                still.append(f"  {', '.join(w + '::' + name for w in alle)} {{ background-image: {e}; }}\n")
        for k, bahn in enumerate(bahnen):
            nr += 1
            d = r.uniform(*dauer)
            still.append(f"  .regen i:nth-of-type({nr}) {{ width: {round(BREITE * zoom)}px; left: {ort(min(.97, bahn))}; --y: {r.randint(-15, 85)}vh; }}\n")
            bewegt.append(f"  .regen i:nth-of-type({nr}) {{ --d: {d:.1f}s; --v: -{r.uniform(0, 5 * d):.1f}s; --w: {r.uniform(5, 12):.1f}s; }}\n")
    for j, (text, d, stellen) in enumerate(SCHRIFTZUEGE, 1):
        n, zoom = len(text) + 7, 1.3
        zeichen = [BUCHSTABEN[b] for b in text] + [r.choice(ZEICHEN) for _ in range(7)]
        farben = [("#f0fff3", .95)] + [("#19ff62", .9)] * (len(text) - 1) + schweif(7, "#19ff62", .8)
        still.append(f"  /* {text} */\n  .regen u:nth-of-type({j}) {{ width: {round(BREITE * zoom)}px; height: {round(n * HOEHE * zoom)}px; "
                     f"translate: {ort(stellen[0])}; --y: {18 * j}vh; background-image: {bild(zoom, n, kette(zeichen, farben))}; }}\n")
        # Schon beim Öffnen im Bild: ein Drittel des ersten Durchlaufs ist vorbei.
        bewegt.append(f"  .regen u:nth-of-type({j}) {{ animation: fw-fall {d}s linear -{d / 3:.1f}s infinite, "
                      f"fw-zug-{j} {d * len(stellen)}s step-end -{d / 3:.1f}s infinite; }}\n")
        rahmen.append(orte(f"fw-zug-{j}", stellen))
    zyklus = ROT_TAKT * len(ROT)
    for j, (b, stellen) in enumerate(ROT, 1):
        n, zoom = 9, 1.45
        zeichen = [BUCHSTABEN[b]] + [r.choice(ZEICHEN) for _ in range(n - 1)]
        still.append(f"  /* {b} */\n  .regen s:nth-of-type({j}) {{ width: {round(BREITE * zoom)}px; height: {round(n * HOEHE * zoom)}px; "
                     f"translate: {ort(stellen[0])}; --y: {'40vh' if j == 1 else '-100%'}; "
                     f"background-image: {bild(zoom, n, kette(zeichen, [('#ff2a2a', 1.0)] + schweif(n - 1, '#19ff62', .8)))}; }}\n")
        v = ROT_START + ROT_TAKT * (j - 1)
        bewegt.append(f"  .regen s:nth-of-type({j}) {{ animation: fw-rot {zyklus}s linear {v}s infinite backwards, "
                      f"fw-rot-{j} {zyklus * len(stellen)}s step-end {v}s infinite backwards; }}\n")
        rahmen.append(orte(f"fw-rot-{j}", stellen))
    for j, schritte in enumerate(((0, 3, -2, 5, 1), (0, -4, 2, -1, 4), (0, 2, 5, -3, -1)), 1):
        rahmen.append(f"@keyframes fw-ort-{j} {{ " + " ".join(f"{20 * i}% {{ translate: {z * 1.1:.1f}rem; }}" for i, z in enumerate(schritte)) + " }\n")
    return ("/* Zeichenregen von „Matrix“, erzeugt von tools/matrix-regen.py; nicht von Hand\n"
            "   ändern. Jeder Tropfen ist ein kleines Element, das nur verschoben wird, ohne\n"
            "   Neuzeichnen. i: Tropfen mit wechselnden Zeichen, u: Schriftzüge von unten\n"
            "   nach oben, s: das rote Zeichen, höchstens eines zugleich. --feld ist die\n"
            "   Breite neben der Mittelspalte. */\n"
            "@media screen and (forced-colors: none) {\n"
            "  .regen { --feld: calc(50vw - 23rem); display: block; position: fixed; z-index: -1; inset: 0; overflow: hidden; contain: strict; pointer-events: none; }\n"
            "  .regen > * { position: absolute; top: 0; left: 0; transform: translateY(var(--y)); }\n"
            '  .regen i::before, .regen i::after { content: ""; position: absolute; inset: 0; opacity: 0; }\n'
            + "".join(still) + "}\n"
            "/* Schmale Bildschirme: ganze Breite, weniger Tropfen und Zeichenwechsel. */\n"
            "@media screen and (forced-colors: none) and (max-width: 62rem) {\n"
            "  .regen { --feld: 50vw; }\n"
            "}\n"
            "@media screen and (forced-colors: none) and (max-width: 50rem) {\n"
            "  .regen i:nth-of-type(3n) { display: none; }\n"
            "  .regen i::after { content: none; }\n"
            "}\n"
            "@media screen and (forced-colors: none) and (prefers-reduced-motion: no-preference) {\n"
            + "".join(f"  .regen i:nth-of-type(3n+{j}) {{ animation: fw-fall var(--d) linear var(--v) infinite, fw-ort-{j} calc(5 * var(--d)) step-end var(--v) infinite; }}\n" for j in (1, 2, 3))
            + "  .regen i::before { animation: fw-wechsel-1 var(--w) step-end var(--v) infinite; }\n"
            "  .regen i::after { animation: fw-wechsel-2 calc(1.37 * var(--w)) step-end var(--v) infinite; }\n"
            + "".join(bewegt) + "}\n"
            "@keyframes fw-fall { from { transform: translateY(-100%); } to { transform: translateY(100vh); } }\n"
            f"@keyframes fw-rot {{ 0% {{ transform: translateY(-100%); }} {zahl(100 * ROT_FALL / zyklus)}%, 100% {{ transform: translateY(100vh); }} }}\n"
            "@keyframes fw-wechsel-1 { 0% { opacity: 0; } 22% { opacity: 1; } 47% { opacity: 0; } 58% { opacity: 1; } 91% { opacity: 0; } }\n"
            "@keyframes fw-wechsel-2 { 0% { opacity: 1; } 31% { opacity: 0; } 44% { opacity: 1; } 69% { opacity: 0; } 83% { opacity: 1; } }\n"
            + "".join(rahmen))


def elemente() -> str:
    """Die leeren Elemente des Regens; andere Erscheinungsbilder blenden sie aus."""
    return ('<div class="regen" aria-hidden="true">' + "<i></i>" * sum(t[1] for t in TIEFEN)
            + "<u></u>" * len(SCHRIFTZUEGE) + "<s></s>" * len(ROT) + "</div>\n")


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
    HTML.write_text(elemente(), encoding="utf-8")
    SVG.write_text(hintergrund(), encoding="utf-8")
    print(f"{CSS.stat().st_size} Byte Stylesheet, {SVG.stat().st_size} Byte Nextcloud-Hintergrund")
