# Planung v2.6

Auftrag vom 25. Dezember 2026.

| Punkt | Entscheidung |
|---|---|
| README | Das einzelne Bild `matrix-nextcloud.png` unter der Tabelle der Erscheinungsbilder entfällt |
| Statistik im README | bleibt unverändert; GitHub startet den Lauf oft Stunden später als geplant, das ist hingenommen |
| GPS | neue wählbare Komponente unter `gps.HAUPTDOMAIN`: Karte der eigenen Geräte, Verlauf höchstens 24 Stunden, Freigabelinks für 4, 8, 12 oder 24 Stunden |
| App | OwnTracks aus F-Droid (seit 2014, deutsch, Fassung ohne Google-Dienste). Colota sendet dasselbe Format, ist aber erst seit Januar 2026 da und fast nur von einer Person gepflegt |
| Server | eigener kleiner Empfänger für das HTTP-Format von OwnTracks. Geprüft und verworfen: OwnTracks Recorder (kein Zugangsschutz, Monatsdateien, im November 2026 fünf Sicherheitsmeldungen, zwei davon ohne veröffentlichte Korrektur), Traccar (Flottensystem in Java, elf Sicherheitsmeldungen 2026), Dawarich und Reitti (Container, PostGIS, Redis), PhoneTrack (braucht Nextcloud, keine ablaufenden Links gefunden), FMD (kein Teilen), Hauk (keine Übersicht der Geräte) |
| Karte | nur Deutschland, auf dem eigenen Server: Ausschnitt der Protomaps-Karte (OpenStreetMap, ODbL) nach dem Grenzverlauf von Geofabrik bis Zoomstufe 13, dazu aus Stufe 14 nur die benannten Straßen für die Beschriftung, zusammen 1,4 GB (Stufe 14 vollständig wären 2,6 GB; ohne sie fehlten die Namen kleiner Straßen) |
| Außerhalb der Karte | statt der Karte ein Link auf den Ort bei openstreetmap.org; erst der Klick verrät den Ort dort |
| Bezug der Karte | Datei der Freigabe v2.6 auf GitHub, SHA-256 und Größe stehen im signierten Programm; nur Server mit gewählter Komponente laden sie. Spätere Versionen verweisen auf dieselbe Datei, bis eine neue Karte beiliegt |
| Freigabelink | zeigt nur den aktuellen Standort eines Geräts, nie den Verlauf; jederzeit beendbar |
