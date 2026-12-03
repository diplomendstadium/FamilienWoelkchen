'use strict';
// S5-Labor (kein Produktcode): echte Editorverbindungen über Caddy gegen
// https://pad.familie.test. Läuft auf der Ziel-VM mit dem Etherpad-Bündel:
//   cd /opt/familienwoelkchen-etherpad/aktuell/src &&
//   NODE_EXTRA_CA_CERTS=/home/labor/pebble.pem node --require tsx/cjs /home/labor/pad-pruefen.cjs PHASE [NAME]
// Phasen: editor (Neuanlage, Starttext, zwei Editoren, gleichzeitiges Schreiben,
// Nur-Lesen, Textgrenze, Chat), offen NAME (Editor offen halten, meldet Trennung),
// oeffnen NAME (Beitritt muss scheitern), anlegen N (N neue Pads schnell).
const path = require('node:path');
const fs = require('node:fs');
const crypto = require('node:crypto');

const pnpm = path.join(process.cwd(), '..', 'node_modules', '.pnpm');
const sioDir = fs.readdirSync(pnpm).find((d) => d.startsWith('socket.io-client@'));
const {io} = require(path.join(pnpm, sioDir, 'node_modules', 'socket.io-client'));
// Etherpad-Module aus dem Bündel (Arbeitsverzeichnis src/ des Bündels).
const Changeset = require(path.join(process.cwd(), 'static', 'js', 'Changeset'));
const AttributePoolMod = require(path.join(process.cwd(), 'static', 'js', 'AttributePool'));
const AttributePool = AttributePoolMod.default || AttributePoolMod;

const BASIS = 'https://pad.familie.test';
let fehler = 0;
const pruef = (ok, text) => {
  console.log(`${ok ? 'OK    ' : 'FEHLER'}  ${text}`);
  if (!ok) fehler++;
};

const token = () => `t.${crypto.randomBytes(10).toString('hex')}`;

const verbinden = (pad) => new Promise((resolve, reject) => {
  const s = io(`${BASIS}/`, {path: '/socket.io', forceNew: true, transports: ['websocket'], query: {padId: pad},
    reconnection: false, rejectUnauthorized: true});
  const t = setTimeout(() => reject(new Error('connect timeout')), 8000);
  s.on('connect', () => { clearTimeout(t); resolve(s); });
  s.on('connect_error', (e) => { clearTimeout(t); reject(e); });
});

const naechste = (s, pruefe, ms = 8000) => new Promise((resolve, reject) => {
  const t = setTimeout(() => { s.off('message', h); reject(new Error('timeout')); }, ms);
  const h = (m) => { if (pruefe(m)) { clearTimeout(t); s.off('message', h); resolve(m); } };
  s.on('message', h);
});

const beitreten = async (pad, tok = token()) => {
  const s = await verbinden(pad);
  const p = naechste(s, (m) => m.type === 'CLIENT_VARS' || m.accessStatus || m.disconnect);
  s.emit('message', {component: 'pad', type: 'CLIENT_READY', padId: pad, sessionID: null, token: tok});
  const m = await p;
  return {s, m};
};

// Änderung als Changeset gegen den aktuellen Stand des Clients.
class Editor {
  constructor(s, cv) {
    this.s = s;
    this.rev = cv.collab_client_vars.rev;
    this.text = cv.collab_client_vars.initialAttributedText.text;
    this.getrennt = null;
    this.autor = cv.userId;
    s.on('message', (m) => {
      if (m.disconnect) this.getrennt = m.disconnect;
      if (m.type === 'COLLABROOM' && m.data.type === 'NEW_CHANGES') {
        this.text = Changeset.applyToText(m.data.changeset, this.text);
        this.rev = m.data.newRev;
      }
    });
    s.on('disconnect', () => { if (!this.getrennt) this.getrennt = 'socket'; });
  }

  async einfuegen(pos, ins) {
    // Etherpad 3 verlangt das eigene Autorattribut an eingefügtem Text.
    const pool = new AttributePool();
    const cs = Changeset.makeSplice(this.text, pos, 0, ins, [['author', this.autor]], pool);
    const p = naechste(this.s, (m) => (m.type === 'COLLABROOM' && m.data.type === 'ACCEPT_COMMIT') || m.disconnect);
    this.s.emit('message', {type: 'COLLABROOM', component: 'pad',
      data: {type: 'USER_CHANGES', baseRev: this.rev, changeset: cs, apool: pool.toJsonable()}});
    const m = await p;
    if (m.disconnect) throw new Error(`getrennt: ${m.disconnect}`);
    this.text = Changeset.applyToText(cs, this.text);
    this.rev = m.data.newRev;
  }
}

const warte = (ms) => new Promise((r) => setTimeout(r, ms));

const phaseEditor = async () => {
  const pad = `labor-${crypto.randomBytes(4).toString('hex')}`;
  const a = await beitreten(pad);
  pruef(a.m.type === 'CLIENT_VARS', `Neues Pad ${pad} per Editorbeitritt angelegt`);
  const A = new Editor(a.s, a.m.data);
  pruef(A.text.startsWith('Willkommen im Etherpad!') && A.text.includes('zwei Monate nach der letzten Bearbeitung'),
      'Starttext nach SPEC 11.1');
  pruef(a.m.data.readOnlyId && a.m.data.readOnlyId.startsWith('r.'), 'Nur-Lesen-Kennung vorhanden');
  const b = await beitreten(pad);
  const B = new Editor(b.s, b.m.data);
  await A.einfuegen(0, 'Hallo von A\n');
  await warte(500);
  pruef(B.text.startsWith('Hallo von A'), 'Änderung von A erscheint live bei B');
  // Gleichzeitig: beide senden, ohne auf den anderen zu warten.
  await Promise.all([A.einfuegen(0, 'A2\n').catch((e) => e), B.einfuegen(0, 'B2\n').catch((e) => e)]);
  await warte(1500);
  const c = await beitreten(pad);
  const t = c.m.data.collab_client_vars.initialAttributedText.text;
  pruef(t.includes('A2\n') && t.includes('B2\n') && t.includes('Hallo von A'), 'Gleichzeitiges Schreiben: beide Änderungen erhalten');
  c.s.close();
  // Nur lesen: Beitritt mit der Readonly-Kennung, Änderung abgewiesen.
  const r = await beitreten(a.m.data.readOnlyId);
  pruef(r.m.type === 'CLIENT_VARS' && r.m.data.readonly === true, 'Nur-Lesen-Link öffnet das Pad nur lesend');
  const R = new Editor(r.s, r.m.data);
  let rAbgelehnt = false;
  try {
    await R.einfuegen(0, 'darf nicht\n');
  } catch {
    rAbgelehnt = true;
  }
  await warte(500);
  const d = await beitreten(pad);
  pruef((rAbgelehnt || R.getrennt) && !d.m.data.collab_client_vars.initialAttributedText.text.includes('darf nicht'),
      'Schreiben über den Nur-Lesen-Link abgewiesen');
  d.s.close();
  r.s.close();
  // Chat: Nachricht wird verworfen.
  A.s.emit('message', {type: 'COLLABROOM', component: 'pad', data: {type: 'CHAT_MESSAGE', message: {text: 'chat', time: Date.now()}}});
  await warte(800);
  const e = await beitreten(pad);
  pruef((e.m.data.chatHead === -1 || e.m.data.chatHead == null), 'Chatnachricht verworfen, kein Chatverlauf');
  e.s.close();
  // Textgrenze 256 KiB: zu großer Text trennt den Editor, nichts wird gespeichert.
  let gross = false;
  try {
    await B.einfuegen(0, 'x'.repeat(260 * 1024));
  } catch (err) {
    gross = /badChangeset|getrennt/.test(String(err));
  }
  const f = await beitreten(pad);
  pruef(gross && f.m.data.collab_client_vars.initialAttributedText.text.length < 256 * 1024, 'Text über 256 KiB abgewiesen');
  f.s.close();
  A.s.close();
  B.s.close();
  console.log(`PAD ${pad}`);
  console.log(`RO ${a.m.data.readOnlyId}`);
};

const phaseOffen = async (pad, sekunden) => {
  const a = await beitreten(pad);
  if (a.m.type !== 'CLIENT_VARS') {
    pruef(false, `Editor für ${pad} geöffnet`);
    return;
  }
  const A = new Editor(a.s, a.m.data);
  // Eine Änderung, damit das Pad nicht unbearbeitet ist.
  await A.einfuegen(0, 'offen\n');
  console.log('BEREIT');
  const ende = Date.now() + sekunden * 1000;
  while (Date.now() < ende && !A.getrennt) await warte(500);
  pruef(A.getrennt != null, `Offener Editor von ${pad} getrennt (${A.getrennt || 'nein'})`);
  a.s.close();
};

// beobachten NAME SEKUNDEN: nur beitreten (keine Änderung) und melden, ob und
// wann der Server den Editor trennt.
const phaseBeobachten = async (pad, sekunden) => {
  const a = await beitreten(pad);
  if (a.m.type !== 'CLIENT_VARS') {
    pruef(false, `Editor für ${pad} geöffnet`);
    return;
  }
  const A = new Editor(a.s, a.m.data);
  const t0 = Date.now();
  console.log('BEREIT');
  while (Date.now() - t0 < sekunden * 1000 && !A.getrennt) await warte(500);
  console.log(`GETRENNT ${A.getrennt || 'nein'} nach ${Math.round((Date.now() - t0) / 1000)} s`);
  pruef(A.getrennt != null, `Beobachteter Editor von ${pad} getrennt`);
  a.s.close();
};

const phaseOeffnen = async (pad, erwartet) => {
  let ergebnis = 'unbekannt';
  try {
    const a = await beitreten(pad);
    ergebnis = a.m.type === 'CLIENT_VARS' ? 'offen' : 'abgewiesen';
    a.s.close();
  } catch (e) {
    ergebnis = 'abgewiesen';
  }
  pruef(ergebnis === erwartet, `Beitritt zu ${pad}: ${ergebnis} (erwartet ${erwartet})`);
};

const phaseAnlegen = async (n) => {
  const ok = [];
  for (let i = 0; i < n; i++) {
    const pad = `menge-${crypto.randomBytes(4).toString('hex')}`;
    try {
      const a = await beitreten(pad);
      ok.push(a.m.type === 'CLIENT_VARS');
      a.s.close();
    } catch {
      ok.push(false);
    }
  }
  console.log(`ANGELEGT ${ok.filter(Boolean).length} von ${n}`);
};

(async () => {
  const [phase, arg, arg2] = process.argv.slice(2);
  try {
    if (phase === 'editor') await phaseEditor();
    else if (phase === 'offen') await phaseOffen(arg, Number(arg2 || 60));
    else if (phase === 'beobachten') await phaseBeobachten(arg, Number(arg2 || 600));
    else if (phase === 'oeffnen') await phaseOeffnen(arg, arg2 || 'abgewiesen');
    else if (phase === 'anlegen') await phaseAnlegen(Number(arg));
    else throw new Error('unbekannte Phase');
  } catch (e) {
    pruef(false, `Ausnahme: ${e && e.message}`);
  }
  console.log(`Fehler: ${fehler}`);
  process.exit(fehler ? 1 : 0);
})();
