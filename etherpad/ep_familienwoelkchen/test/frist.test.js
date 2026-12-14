'use strict';
// Aufruf: node --test etherpad/ep_familienwoelkchen/test/
const test = require('node:test');
const assert = require('node:assert/strict');
const f = require('../frist');

const utc = (s) => Date.parse(s);
const iso = (ms) => new Date(ms).toISOString();

test('zwei Kalendermonate mit Monatsende und Schaltjahr', () => {
  // 31. Dezember 10:00 MEZ -> 28. Februar 10:00 MEZ
  assert.equal(iso(f.zweiMonate(utc('2026-12-31T09:00:00Z'))), '2027-02-28T09:00:00.000Z');
  // Schaltjahr: 31. Dezember 2027 -> 29. Februar 2028
  assert.equal(iso(f.zweiMonate(utc('2027-12-31T09:00:00Z'))), '2028-02-29T09:00:00.000Z');
  // 31. August MESZ -> 31. Oktober nach Sommerzeitende (MEZ), gleiche Wanduhrzeit
  assert.equal(iso(f.zweiMonate(utc('2026-08-31T10:00:00Z'))), '2026-10-31T11:00:00.000Z');
  // 30. April -> 30. Juni; 31. Juli -> 30. September
  assert.equal(iso(f.zweiMonate(utc('2026-04-30T12:00:00Z'))), '2026-06-30T12:00:00.000Z');
  assert.equal(iso(f.zweiMonate(utc('2026-07-31T12:00:00Z'))), '2026-09-30T12:00:00.000Z');
  // Jahreswechsel in Berlin, aber nicht in UTC: 31.12. 23:30 UTC ist 1.1. 00:30 MEZ
  assert.equal(iso(f.zweiMonate(utc('2026-12-31T23:30:00Z'))), '2027-02-28T23:30:00.000Z');
  // Kein Addieren von 60 Tagen: 1. Januar -> 1. März
  assert.equal(iso(f.zweiMonate(utc('2027-01-01T11:00:00Z'))), '2027-03-01T11:00:00.000Z');
});

test('Sommerzeitbeginn: nicht existierende Uhrzeit wird zum ersten gültigen Zeitpunkt danach', () => {
  // 28. Januar 2027 02:30 MEZ -> 28. März 2027 02:30 existiert nicht -> 03:00 MESZ
  assert.equal(iso(f.zweiMonate(utc('2027-01-28T01:30:00Z'))), '2027-03-28T01:00:00.000Z');
  assert.equal(iso(f.zeitpunkt({jahr: 2027, monat: 3, tag: 28, stunde: 2, minute: 0, sekunde: 0, milli: 0})),
      '2027-03-28T01:00:00.000Z');
  assert.equal(iso(f.zeitpunkt({jahr: 2027, monat: 3, tag: 28, stunde: 3, minute: 0, sekunde: 0, milli: 0})),
      '2027-03-28T01:00:00.000Z');
});

test('Sommerzeitende: doppeldeutige Uhrzeit wird zum früheren Zeitpunkt', () => {
  // 31. August 2027 02:30 MESZ -> 31. Oktober 2027 02:30 doppelt -> MESZ (00:30 UTC)
  assert.equal(iso(f.zweiMonate(utc('2027-08-31T00:30:00Z'))), '2027-10-31T00:30:00.000Z');
  // Bearbeitung in der zweiten 02:30 (MEZ) am 25. Oktober 2026 -> 25. Dezember 02:30 MEZ
  assert.equal(iso(f.zweiMonate(utc('2026-10-25T01:30:00Z'))), '2026-12-25T01:30:00.000Z');
});

test('Millisekunden bleiben erhalten und der Ablauf liegt immer nach der Bearbeitung', () => {
  const start = utc('2026-01-01T00:00:00Z');
  for (let i = 0; i < 400; i++) {
    const t = start + i * 86400000 + Math.floor(i * 3600 * 1000 / 7) + 123;
    const a = f.zweiMonate(t);
    assert.ok(a > t + 55 * 86400000, `${iso(t)} -> ${iso(a)}`);
    assert.ok(a < t + 63 * 86400000, `${iso(t)} -> ${iso(a)}`);
    assert.equal(a % 1000, t % 1000);
  }
});

test('24 Stunden für unbearbeitete Pads, auch über die Zeitumstellung', () => {
  const t = utc('2027-03-27T12:00:00Z');
  assert.equal(f.nachAnlage(t) - t, 24 * 3600 * 1000);
});

test('Berliner Kalendermonat und Vormonat', () => {
  assert.equal(f.berlinMonat(utc('2026-11-30T23:30:00Z')), '2026-12');
  assert.equal(f.berlinMonat(utc('2026-12-31T22:59:59Z')), '2026-12');
  assert.equal(f.berlinMonat(utc('2026-12-31T23:00:00Z')), '2027-01');
  assert.equal(f.vormonat('2027-01'), '2026-12');
  assert.equal(f.vormonat('2026-10'), '2026-09');
});

test('Rollierendes Fenster der Topliste: 28 Berliner Kalendertage', () => {
  // 14. Dezember 2026, 00:30 MEZ ist in UTC noch der 13.
  assert.deepEqual(f.fenster(utc('2026-12-13T23:30:00Z')), {von: '2026-11-17', bis: '2026-12-14'});
  // Über Sommerzeitende und Jahreswechsel
  assert.deepEqual(f.fenster(utc('2027-01-10T12:00:00Z')), {von: '2026-12-14', bis: '2027-01-10'});
  assert.deepEqual(f.fenster(utc('2026-11-05T12:00:00Z')), {von: '2026-10-09', bis: '2026-11-05'});
  // Schaltjahr
  assert.equal(f.tageZurueck('2028-03-01', 1), '2028-02-29');
  assert.equal(f.FENSTER_TAGE, 28);
});

test('Tageszähler: alte Tage fallen heraus, altes Monatsformat beginnt neu', () => {
  const z = {t: {'2026-11-16': 9, '2026-11-17': 2, '2026-12-14': 3, 'kaputt': 4, '2026-12-01': -1, '2026-12-02': 1.5}};
  assert.deepEqual(f.tageszaehler(z, '2026-11-17'), {'2026-11-17': 2, '2026-12-14': 3});
  assert.equal(f.summe(f.tageszaehler(z, '2026-11-17')), 5);
  assert.deepEqual(f.tageszaehler({m: '2026-12', n: 40, vm: '2026-11', vn: 7}, '2026-11-17'), {});
  assert.deepEqual(f.tageszaehler(null, '2026-11-17'), {});
  assert.deepEqual(f.tageszaehler({t: null}, '2026-11-17'), {});
});
