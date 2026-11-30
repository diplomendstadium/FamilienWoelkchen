# S2-Labor: Verwaltungsoberflächen in lokalen VMs

Skripte für die reproduzierbaren Nachweise aus [../stufenbericht.md](../stufenbericht.md).
**Kein Produktcode, nicht Teil einer Freigabe.** Alles läuft lokal mit Testbuilds;
es wird nichts veröffentlicht (SPEC.md 5.7, 22.3). Aufbau und Infrastruktur-VM wie in
[../../s1/labor/README.md](../../s1/labor/README.md).

Zusätzlich zu S1:

- Laborprofil `~/.cache/fw-labor/s2/testlabor.json` aus `docs/s1/labor/labor-profil.sh`
  mit `"tunnel_netze": ["198.51.100.3/32"]`: Die zweite Adresse der Infrastruktur-VM
  gilt als WireGuard-Tunnelquelle, bis es WireGuard gibt (S6). Nur Testbuilds laden das.
- Auf der Infrastruktur-VM `oathtool` (Debian, GPL-3.0) als von `pquerna/otp`
  unabhängige TOTP-Implementierung und die Aliasadressen 198.51.100.20 bis .59, damit
  jeder simulierte Browser eine eigene Quelladresse hat.

## Ablauf

```sh
docs/s1/labor/testbuild.sh v0.1 ~/.cache/fw-labor/s2/freigabe-v0.1
docs/s2/labor/abnahme.sh ~/.cache/fw-labor/s2/freigabe-v0.1
```

## Dateien

| Datei | Zweck |
|---|---|
| `abnahme.sh` | gesamter S2-Nachweis in einem Lauf auf frischer Ziel-VM |
| `interaktiv-installieren.sh` | Installation im Pseudoterminal wie ein Betreiber: Fingerprint „ja“, SSH-Bestätigung aus zweiter Verbindung, Passwortausgabe mit „notiert“; übernimmt die angezeigten Labor-Passwörter und löscht den Mitschnitt |
| `installieren.sh` | nichtinteraktive Installation mit `--zugangsdaten-fd 3` |
| `verwaltung-pruefen.py` | Prüfung von außen über Caddy wie ein Browser (Phasen `einrichten`, `kontingent`, `nach-reset`, `broker-aus`, `nach-neustart`) |
| `rohlog-test.sh` | Markierungen über Anmeldeversuche einspeisen, neu starten, Dateisystem und Rohdatenträger durchsuchen |
