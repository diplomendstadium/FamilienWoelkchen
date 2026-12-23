# Planung v2.5

Auftrag vom 23. Dezember 2026.

| Punkt | Entscheidung |
|---|---|
| Erscheinungsbild Matrix | Zwei animierte Entwürfe vorgelegt; gewählt ist A („Digitaler Regen“: dicht und hell, ruhige Mittelspalte, Terminalschrift). Standard bleibt die Neon-Werkstatt |
| Matrix in Nextcloud | stehendes Bild: bewegt gemessen 258 % eines Kerns ohne Grafikbeschleunigung, stehend 1 %. Auf den eigenen Seiten bewegt sich nur die fertige Ebene (gemessen 75 bis 88 % ohne, mit Grafikkarte übernimmt sie das) |
| Technik des Regens | `data:`-SVG im Stylesheet statt eigener Dateien: keine neuen Routen auf acht Hostnamen, nur `img-src data:` in der Content-Security-Policy |
| Fehlende Aufforderung beim Update | Ursache: Der Installer läuft im Auftragsdienst, dessen Ausgabe nur als Lebenszeichen zählte. Das Terminal liest den Stand jetzt selbst und fordert auf |
| Statistik im README | eigenes SVG, täglich per Workflow auf dem Zweig `statistik`; keine Commits auf `main`, kein Fremddienst |
| Satz unter „Für Paranoide“ | gestrichen |
