# Vorgemerkt für die nächste Version

Dieser Zweig (`naechste-version`) enthält fertige Änderungen, die mit der nächsten
beauftragten Version ausgeliefert werden. Beim Start der Version: Zweig auf den Stand von
`main` bringen, übernehmen, die Texte unten in `CHANGELOG.md` und die Release-Notes
einarbeiten und diese Datei löschen.

## Neu

- **OwnTracks mit einem Tipp einrichten:** Beim Anlegen eines Geräts und bei „Neues
  Passwort“ zeigt GPS einen Knopf „In OwnTracks öffnen“ und einen QR-Code. Sie tragen
  Adresse, Benutzername und Passwort ein; Abtippen ist nicht mehr nötig, geht aber weiter.
  Vorher muss in der App „Remote Control“ → „Allow external configuration“ eingeschaltet
  sein (ab Werk aus), danach wieder ausschalten.
- Die Anleitung erklärt „HTTP code 401“ in der App.

Anlass: Das erste echte Handy meldete am 26. Dezember 2026 Status 401 (Benutzername oder
Passwort abgelehnt).

## Nicht Teil davon

- Eine tolerantere Passworteingabe (Leerzeichen statt Bindestriche) will der Herausgeber
  nicht.

## Noch zu prüfen

- Knopf und QR-Code auf einem echten Handy mit OwnTracks 2.6.0 oder neuer.
- Die üblichen Prüfungen der Version (`tools/test`, Labor).
