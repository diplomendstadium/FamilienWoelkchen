'use strict';
// Reine Regeln des Plugins ohne Etherpad-Abhängigkeiten (SPEC.md 7.5, 11.1, 11.3).

// Grenzen für die Referenzabnahme (SPEC.md 11.3).
const GRENZEN = Object.freeze({
  pads: 1000,
  textBytes: 256 * 1024,
  verbindungen: 30,
});

// Padnamen: 1 bis 50 Zeichen aus Buchstaben, Ziffern, Bindestrich und
// Unterstrich, nicht mit Bindestrich oder Unterstrich beginnend. Großbuchstaben
// werden klein geschrieben, damit ein Name nicht in mehreren Schreibweisen
// verschiedene Pads ergibt. Alles andere (Steuerzeichen, Punkte, Schrägstriche,
// Prozentkodierung, Gruppenpads mit $, überlange Namen) wird abgelehnt.
const NAME_RE = /^[a-z0-9][a-z0-9_-]{0,49}$/;

const normalisiereName = (roh) => {
  if (typeof roh !== 'string') return null;
  const n = roh.trim().toLowerCase();
  return NAME_RE.test(n) ? n : null;
};

// Token-Bucket je Schlüssel, nur im Arbeitsspeicher, mit begrenzter Größe
// (SPEC.md 8.1: keine Persistenz von Client-Adressen).
class Begrenzer {
  constructor({proMinute, burst, maxSchluessel = 10000, jetzt = Date.now}) {
    this.rate = proMinute / 60000;
    this.burst = burst;
    this.max = maxSchluessel;
    this.jetzt = jetzt;
    this.buckets = new Map();
  }

  erlaubt(schluessel) {
    const t = this.jetzt();
    let b = this.buckets.get(schluessel);
    if (b == null) {
      if (this.buckets.size >= this.max) this.aufraeumen(t, true);
      b = {tokens: this.burst, zeit: t};
    } else {
      b.tokens = Math.min(this.burst, b.tokens + (t - b.zeit) * this.rate);
      b.zeit = t;
      this.buckets.delete(schluessel); // an das Ende (LRU)
    }
    this.buckets.set(schluessel, b);
    if (b.tokens < 1) return false;
    b.tokens -= 1;
    return true;
  }

  aufraeumen(t, erzwingen) {
    for (const [k, b] of this.buckets) {
      if (b.tokens + (t - b.zeit) * this.rate >= this.burst) this.buckets.delete(k);
    }
    // Ist die Tabelle immer noch voll, fallen die ältesten Einträge weg.
    while (erzwingen && this.buckets.size >= this.max) {
      this.buckets.delete(this.buckets.keys().next().value);
    }
  }
}

// adressSchluessel bündelt IPv6 auf /64 und lässt IPv4 unverändert (SPEC.md 7.5).
const adressSchluessel = (ip) => {
  if (typeof ip !== 'string' || ip === '') return 'unbekannt';
  let a = ip.trim();
  if (a.startsWith('::ffff:') && a.includes('.')) return a.slice(7);
  if (!a.includes(':')) return a;
  a = a.split('%')[0];
  // Auf acht Gruppen erweitern.
  const [kopf, rest] = a.split('::');
  const k = kopf ? kopf.split(':') : [];
  const r = rest != null && rest !== '' ? rest.split(':') : [];
  const gruppen = rest != null ? [...k, ...Array(8 - k.length - r.length).fill('0'), ...r] : k;
  if (gruppen.length !== 8) return 'ungueltig';
  return `${gruppen.slice(0, 4).map((g) => parseInt(g, 16).toString(16)).join(':')}::/64`;
};

// DOCX-Export ist gesperrt (docs/s8/etherpad-npm-luecken.md): html-to-docx
// bringt eingebündelte, nicht aktualisierbare Kopien von image-size und nanoid
// mit. ohneWordExport entfernt den Word-Link aus dem Exportbereich von Pad und
// Zeitleiste (Hook eejsBlock_exportColumn).
const WORD_LINK = /[ \t]*<a id="exportworda"[^>]*>[\s\S]*?<\/a>[ \t]*\r?\n?/g;
const ohneWordExport = (html) => String(html).replace(WORD_LINK, '');

// Exportformat, das nicht ausgeliefert wird; Vergleich wie in Etherpads Route
// /p/:pad{/:rev}/export/:type (exakt, nach Dekodierung durch Express).
const exportGesperrt = (typ) => typ === 'docx';

// verbindungGueltig: Darf eine bestehende Editorverbindung noch Nachrichten zu
// ihrem Pad senden? Nur, solange das Pad besteht, nicht gesperrt, nicht
// abgelaufen und nicht in Löschung ist. Etherpads Trennung („disconnect“) ist
// nur eine Nachricht an den Client; ein Client, der sie ignoriert, bliebe sonst
// verbunden und könnte etwa den Verlauf eines gesperrten Pads lesen oder ein
// gelöschtes Pad neu anlegen.
const verbindungGueltig = ({meta, existiert, imLoeschen, jetzt}) => {
  if (imLoeschen) return false;
  if (meta == null) return existiert === true;
  return meta.s == null && !(meta.x <= jetzt);
};

module.exports = {GRENZEN, normalisiereName, Begrenzer, adressSchluessel, ohneWordExport, exportGesperrt, verbindungGueltig};
