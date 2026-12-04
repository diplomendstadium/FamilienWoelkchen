'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const r = require('../regeln');

test('Padnamen', () => {
  assert.equal(r.normalisiereName('Einkaufsliste'), 'einkaufsliste');
  assert.equal(r.normalisiereName(' urlaub-2027_plan '), 'urlaub-2027_plan');
  for (const bad of ['', '-x', '_x', 'a/b', '..', 'a.b', 'a%2Fb', 'g.abc$x', 'a\u0000b', 'ä', 'x'.repeat(51), null, 7, 'admin pad']) {
    assert.equal(r.normalisiereName(bad), null, String(bad));
  }
  assert.equal(r.normalisiereName('x'.repeat(50)), 'x'.repeat(50));
});

test('Begrenzer mit Burst und Nachfüllen', () => {
  let t = 0;
  const b = new r.Begrenzer({proMinute: 3, burst: 5, jetzt: () => t});
  for (let i = 0; i < 5; i++) assert.ok(b.erlaubt('a'));
  assert.equal(b.erlaubt('a'), false);
  assert.ok(b.erlaubt('b'), 'anderer Schlüssel unabhängig');
  t += 20000; // 20 s = ein Token bei 3/min
  assert.ok(b.erlaubt('a'));
  assert.equal(b.erlaubt('a'), false);
});

test('Begrenzer bleibt in der Größe begrenzt', () => {
  let t = 0;
  const b = new r.Begrenzer({proMinute: 1, burst: 1, maxSchluessel: 100, jetzt: () => t});
  for (let i = 0; i < 1000; i++) b.erlaubt(`k${i}`);
  assert.ok(b.buckets.size <= 100);
});

test('Adressschlüssel bündelt IPv6 auf /64', () => {
  assert.equal(r.adressSchluessel('203.0.113.7'), '203.0.113.7');
  assert.equal(r.adressSchluessel('::ffff:203.0.113.7'), '203.0.113.7');
  assert.equal(r.adressSchluessel('2001:db8:1:2:aaaa::1'), '2001:db8:1:2::/64');
  assert.equal(r.adressSchluessel('2001:0db8:0001:0002:ffff:ffff:ffff:ffff'), '2001:db8:1:2::/64');
  assert.equal(r.adressSchluessel('2001:db8::1'), '2001:db8:0:0::/64');
  assert.equal(r.adressSchluessel(''), 'unbekannt');
});

test('Word-Link wird aus dem Exportbereich entfernt', () => {
  // Ausschnitte wie in pad.html und timeslider.html von Etherpad 3.3.22.
  const pad = `              <a id="exportplaina" class="exportlink">
                <span id="exportplain"></span>
              </a>
              <a id="exportworda" data-l10n-id="pad.importExport.exportworda.title" target="_blank" rel="noopener" class="exportlink">
                <span class="exporttype buttonicon buttonicon-file-word" id="exportword" data-l10n-id="pad.importExport.exportword" aria-hidden="true"></span>
              </a>
              <a id="exportpdfa" class="exportlink">
                <span id="exportpdf"></span>
              </a>
`;
  const aus = r.ohneWordExport(pad);
  assert.ok(!aus.includes('exportword'));
  assert.ok(aus.includes('exportplaina') && aus.includes('exportpdfa'));
  assert.equal(aus.split('</a>').length, 3);
  const zeit = '<a id="exportworda" target="_blank" class="exportlink">\n  <span id="exportword"></span>\n</a>\n<a id="exportpdfa"></a>';
  assert.equal(r.ohneWordExport(zeit), '<a id="exportpdfa"></a>');
  assert.equal(r.ohneWordExport('<a id="exporthtmla"></a>'), '<a id="exporthtmla"></a>');
});

test('nur DOCX-Export gesperrt', () => {
  assert.ok(r.exportGesperrt('docx'));
  for (const t of ['pdf', 'txt', 'html', 'etherpad', 'doc', 'odt', 'DOCX', undefined]) assert.equal(r.exportGesperrt(t), false, String(t));
});

test('bestehende Verbindung nur zu freiem, bestehendem Pad', () => {
  const jetzt = 1000;
  const frei = {a: 0, e: null, x: 2000, s: null};
  assert.ok(r.verbindungGueltig({meta: frei, existiert: true, imLoeschen: false, jetzt}));
  assert.equal(r.verbindungGueltig({meta: frei, existiert: true, imLoeschen: true, jetzt}), false, 'in Löschung');
  assert.equal(r.verbindungGueltig({meta: {...frei, s: 500}, existiert: true, imLoeschen: false, jetzt}), false, 'gesperrt');
  assert.equal(r.verbindungGueltig({meta: {...frei, x: 1000}, existiert: true, imLoeschen: false, jetzt}), false, 'abgelaufen');
  assert.equal(r.verbindungGueltig({meta: null, existiert: false, imLoeschen: false, jetzt}), false, 'gelöscht');
  assert.ok(r.verbindungGueltig({meta: null, existiert: true, imLoeschen: false, jetzt}), 'Pad ohne Metadaten (vor padLoad)');
});
