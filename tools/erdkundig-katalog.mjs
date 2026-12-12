// tools/erdkundig-katalog.mjs – Fragenkatalog von Erdkundig für den Server (SPEC.md 10.5).
//
// Der Server prüft gemeldete Antworten gegen die festen Fragen-IDs und
// berechnet daraus Abzeichen und Kronen. Die IDs entstehen in erdkundig.html
// aus den Datentabellen (buildQuestions); dieses Skript führt genau diesen
// Teil der Seite in einer leeren Node-VM aus und schreibt die IDs je Spielart
// nach internal/lernen/erdkundig_katalog.json. Ein Go-Test prüft, dass die
// Datei zur Seite passt (wenn Node vorhanden ist).
//
// Aufruf aus dem Repository-Wurzelverzeichnis:
//   node tools/erdkundig-katalog.mjs            schreibt die Datei
//   node tools/erdkundig-katalog.mjs --pruefen  gibt den Katalog nur aus
import { readFileSync, writeFileSync } from 'node:fs';
import { runInNewContext } from 'node:vm';

const seite = readFileSync('internal/lernen/web/erdkundig.html', 'utf8');
const von = seite.indexOf('const STATES = [');
const bis = seite.indexOf('/* Symbole als Elementbeschreibungen.');
if (von < 0 || bis < 0 || bis < von) {
  console.error('Datenteil von Erdkundig nicht gefunden');
  process.exit(1);
}
const code = seite.slice(von, bis) +
  '\nconst Q = buildQuestions();\n' +
  'JSON.stringify({ varianten: VARIANTS.map((v) => ({ id: v.id, extreme: !!v.extreme, fragen: (Q[v.id] || []).map((q) => q.id) })) });';
const katalog = JSON.parse(runInNewContext(code, {}, { timeout: 5000 }));
const text = JSON.stringify(katalog, null, 1) + '\n';
if (process.argv.includes('--pruefen')) {
  process.stdout.write(text);
} else {
  writeFileSync('internal/lernen/erdkundig_katalog.json', text);
  const n = katalog.varianten.reduce((s, v) => s + v.fragen.length, 0);
  console.log(`${katalog.varianten.length} Spielarten, ${n} Fragen geschrieben`);
}
