'use strict';
// Fristen der Pads (SPEC.md 11.2), ohne Fremdbibliothek: Nodes ICU kennt die
// Zeitzone Europe/Berlin.
//
// - Ein neu angelegtes Pad ohne echte Inhaltsänderung läuft 24 Stunden nach
//   der Anlage ab.
// - Jede echte Änderung setzt den Ablauf auf zwei Kalendermonate nach der
//   Änderung: Zielmonat plus zwei, Tag auf den letzten gültigen Tag des
//   Zielmonats begrenzt, Uhrzeit beibehalten. Eine nicht existierende
//   Uhrzeit (Sommerzeitbeginn) wird zum ersten gültigen Zeitpunkt danach, eine
//   doppeldeutige (Sommerzeitende) zum früheren Zeitpunkt.
// Alle Zeitpunkte sind Millisekunden seit 1970 in UTC.

const ZONE = 'Europe/Berlin';
const STUNDE = 3600 * 1000;
const TAG = 24 * STUNDE;
const UNBEARBEITET_MS = TAG;

const fmt = new Intl.DateTimeFormat('en-GB', {
  timeZone: ZONE, hourCycle: 'h23',
  year: 'numeric', month: '2-digit', day: '2-digit',
  hour: '2-digit', minute: '2-digit', second: '2-digit',
});

// wand liefert die Berliner Uhrzeit eines UTC-Zeitpunkts als Bestandteile.
const wand = (ms) => {
  const t = {};
  for (const p of fmt.formatToParts(new Date(ms))) {
    if (p.type !== 'literal') t[p.type] = Number(p.value);
  }
  return {
    jahr: t.year, monat: t.month, tag: t.day,
    stunde: t.hour, minute: t.minute, sekunde: t.second,
    milli: ((ms % 1000) + 1000) % 1000,
  };
};

// alsZahl ordnet eine Wanduhrzeit monoton auf eine Zahl ab (UTC-Kodierung
// derselben Bestandteile, ohne Zeitzonenbedeutung).
const alsZahl = (w) => Date.UTC(w.jahr, w.monat - 1, w.tag, w.stunde, w.minute, w.sekunde, w.milli);

// zeitpunkt wandelt eine Berliner Wanduhrzeit in UTC: bei Doppeldeutigkeit
// der frühere, bei einer Lücke der erste gültige Zeitpunkt danach.
const zeitpunkt = (w) => {
  const ziel = alsZahl(w);
  // Berlin liegt eine (MEZ) oder zwei (MESZ) Stunden vor UTC.
  const kandidaten = [ziel - 2 * STUNDE, ziel - STUNDE].filter((u) => alsZahl(wand(u)) === ziel);
  if (kandidaten.length > 0) return Math.min(...kandidaten);
  // Lücke: kleinster Zeitpunkt, dessen Wanduhrzeit nicht vor dem Ziel liegt.
  let lo = ziel - 2 * STUNDE; // Wanduhrzeit davor
  let hi = ziel - STUNDE; // Wanduhrzeit danach
  while (hi - lo > 1) {
    const mid = Math.floor((lo + hi) / 2);
    if (alsZahl(wand(mid)) >= ziel) hi = mid; else lo = mid;
  }
  return hi;
};

const tageImMonat = (jahr, monat) => new Date(Date.UTC(jahr, monat, 0)).getUTCDate();

// zweiMonate berechnet den Ablauf zwei Kalendermonate nach ms.
const zweiMonate = (ms) => {
  const w = wand(ms);
  let monat = w.monat + 2;
  let jahr = w.jahr;
  if (monat > 12) {
    monat -= 12;
    jahr += 1;
  }
  const tag = Math.min(w.tag, tageImMonat(jahr, monat));
  return zeitpunkt({...w, jahr, monat, tag});
};

// nachAnlage ist der Ablauf eines neu angelegten, unbearbeiteten Pads.
const nachAnlage = (ms) => ms + UNBEARBEITET_MS;

// berlinMonat liefert den Kalendermonat in Berlin als "JJJJ-MM".
const berlinMonat = (ms) => {
  const w = wand(ms);
  return `${w.jahr}-${String(w.monat).padStart(2, '0')}`;
};

// vormonat liefert den Kalendermonat vor "JJJJ-MM".
const vormonat = (m) => {
  let [j, mo] = m.split('-').map(Number);
  mo -= 1;
  if (mo === 0) {
    mo = 12;
    j -= 1;
  }
  return `${j}-${String(mo).padStart(2, '0')}`;
};

module.exports = {ZONE, UNBEARBEITET_MS, wand, zeitpunkt, zweiMonate, nachAnlage, berlinMonat, vormonat};
