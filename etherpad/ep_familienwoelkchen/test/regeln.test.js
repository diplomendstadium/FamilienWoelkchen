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
