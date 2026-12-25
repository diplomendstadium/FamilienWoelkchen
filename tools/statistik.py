#!/usr/bin/env python3
"""tools/statistik.py – Statistikbild am Anfang des README.

Zählt im aktuellen Klon und fragt die veröffentlichten Freigaben bei GitHub ab:
Zeilen Code, Größe des Repositorys, erste Freigabe, Zahl der Freigaben,
durchschnittlicher Abstand und Alter der neuesten Freigabe. Ergebnis ist ein SVG
ohne Skripte und fremde Quellen. Der Workflow .github/workflows/statistik.yml
ruft das Skript täglich und nach jeder Freigabe auf und legt das Bild auf dem
Zweig „statistik“ ab; auf main entstehen dadurch keine Commits.

Aufruf im vollständigen Klon: python3 -I tools/statistik.py AUSGABE.svg [FREIGABEN.json]
FREIGABEN.json ist eine gespeicherte Antwort von GitHub (Releases-API).
"""
import datetime
import json
import os
import pathlib
import subprocess
import sys
import urllib.request

WURZEL = pathlib.Path(__file__).resolve().parent.parent
API = "https://api.github.com/repos/diplomendstadium/FamilienWoelkchen/releases?per_page=100&page="
# Code sind Quelltexte, Oberflächen, Vorlagen und Skripte samt Tests und Labor;
# nicht Dokumente, Daten und Bilder. Gezählt werden nicht leere Zeilen.
CODE = {".go", ".py", ".sh", ".js", ".cjs", ".mjs", ".ts", ".html", ".css", ".lua", ".php", ".tmpl", ".in", ".service", ".socket", ".timer", ".yml", ".yaml"}
# Fremder oder erzeugter Code zählt nicht.
AUSGENOMMEN = {"internal/gps/web/karte.js", "internal/gps/web/arbeiter.js", "internal/gps/web/karte.css", "internal/tordateien/web/age.js", "internal/verwaltung/web/matrix-regen.css"}
MONATE = "Januar Februar März April Mai Juni Juli August September Oktober November Dezember".split()


def git(*args: str) -> str:
    return subprocess.run(["git", "-C", str(WURZEL), *args], check=True, capture_output=True, text=True).stdout


def zeilen_und_groesse() -> tuple:
    zeilen = groesse = 0
    for name in git("ls-files", "-z").split("\0"):
        pfad = WURZEL / name
        if not name or pfad.is_symlink() or not pfad.is_file():
            continue
        inhalt = pfad.read_bytes()
        groesse += len(inhalt)
        skript = not pfad.suffix and inhalt.startswith(b"#!")
        if (pfad.suffix in CODE or skript) and name not in AUSGENOMMEN:
            zeilen += sum(1 for z in inhalt.splitlines() if z.strip())
    # Gepackte und lose Objekte der Versionsgeschichte, in KiB.
    objekte = dict(z.split(": ") for z in git("count-objects", "-v").splitlines())
    return zeilen, groesse + (int(objekte["size"]) + int(objekte["size-pack"])) * 1024


def freigaben(datei) -> list:
    if datei:
        alle = json.loads(pathlib.Path(datei).read_text(encoding="utf-8"))
    else:
        # Mit Token (im Workflow) gilt nicht die knappe Grenze für anonyme Abrufe.
        kopf = {"Authorization": "Bearer " + os.environ["GH_TOKEN"]} if os.environ.get("GH_TOKEN") else {}
        alle, seite = [], 1
        while True:
            anfrage = urllib.request.Request(API + str(seite), headers=kopf)
            with urllib.request.urlopen(anfrage, timeout=30) as antwort:
                teil = json.load(antwort)
            alle += teil
            if len(teil) < 100:
                break
            seite += 1
    zeiten = [(datetime.datetime.fromisoformat(f["published_at"].replace("Z", "+00:00")), f["tag_name"])
              for f in alle if not f.get("draft") and f.get("published_at")]
    if not zeiten:
        raise SystemExit("keine veröffentlichte Freigabe gefunden")
    return sorted(zeiten)


def zahl(wert: float, stellen: int = 0) -> str:
    return f"{wert:,.{stellen}f}".replace(",", " ").replace(".", ",")


def tage(wert: float) -> str:
    text = zahl(wert, 1)
    return f"{text} Tag" if text == "1,0" else f"{text} Tage"


def kacheln(zeilen: int, groesse: int, frei: list, jetzt: datetime.datetime) -> list:
    erste, letzte = frei[0], frei[-1]
    abstand = (letzte[0] - erste[0]).total_seconds() / 86400 / max(1, len(frei) - 1)
    alter = max(0, (jetzt.date() - letzte[0].date()).days)
    mb = groesse / 1e6
    return [
        ("Zeilen Code", zahl(zeilen), "ohne Leerzeilen", "#3ff2ff"),
        ("Größe des Repos", f"{zahl(mb / 1000, 2)} GB" if mb >= 1000 else f"{zahl(mb, 1)} MB", "mit ganzer Geschichte", "#ff2bd6"),
        ("Erstes Release", f"{erste[0].day}. {MONATE[erste[0].month - 1]} {erste[0].year}", erste[1], "#b6ff3b"),
        ("Releases", zahl(len(frei)), "insgesamt veröffentlicht", "#ffd36b"),
        ("Abstand der Releases", tage(abstand) if len(frei) > 1 else "–", "im Durchschnitt", "#ff8a3d"),
        ("Neuestes Release", "heute" if alter == 0 else "gestern" if alter == 1 else f"vor {alter} Tagen", letzte[1], "#9d8cff"),
    ]


def bild(teile: list, jetzt: datetime.datetime) -> str:
    b, h, rand = 280, 104, 12
    breite, hoehe = 3 * b + 4 * rand, 2 * h + 3 * rand + 20
    schrift = "font-family='ui-sans-serif,system-ui,Segoe UI,Roboto,Noto Sans,sans-serif'"
    aus = [f"<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 {breite} {hoehe}' width='{breite}' height='{hoehe}' role='img' {schrift}>",
           "<title>FamilienWölkchen in Zahlen: " + "; ".join(f"{n}: {w} ({z})" for n, w, z, _ in teile) + "</title>",
           f"<rect width='{breite}' height='{hoehe}' rx='14' fill='#0f0820'/>"]
    for i, (name, wert, zusatz, farbe) in enumerate(teile):
        x, y = rand + (i % 3) * (b + rand), rand + (i // 3) * (h + rand)
        aus.append(f"<rect x='{x}' y='{y}' width='{b}' height='{h}' rx='9' fill='#1c0f36' stroke='{farbe}' stroke-opacity='.6'/>"
                   f"<rect x='{x}' y='{y + 14}' width='5' height='{h - 28}' rx='2.5' fill='{farbe}'/>"
                   f"<text x='{x + 20}' y='{y + 28}' font-size='14' fill='#cbbde8'>{name}</text>"
                   f"<text x='{x + 20}' y='{y + 62}' font-size='27' font-weight='700' fill='{farbe}'>{wert}</text>"
                   f"<text x='{x + 20}' y='{y + 86}' font-size='13' fill='#cbbde8'>{zusatz}</text>")
    aus.append(f"<text x='{breite - rand}' y='{hoehe - 11}' font-size='11' text-anchor='end' fill='#a898cc'>Stand {jetzt:%d.%m.%Y}, täglich neu gezählt</text></svg>")
    return "".join(aus) + "\n"


if __name__ == "__main__":
    if len(sys.argv) not in (2, 3):
        raise SystemExit(__doc__)
    nun = datetime.datetime.now(datetime.timezone.utc)
    werte = kacheln(*zeilen_und_groesse(), freigaben(sys.argv[2] if len(sys.argv) == 3 else None), nun)
    pathlib.Path(sys.argv[1]).write_text(bild(werte, nun), encoding="utf-8")
    for n, w, z, _ in werte:
        print(f"{n}: {w} ({z})")
