'use strict';
// ep_familienwoelkchen: eng begrenztes Etherpad-Plugin für Fristen,
// Aufrufzähler, Sperren, Grenzen und die interne Verwaltungsschnittstelle
// (SPEC.md 5.1, 11). Keine Außenkontakte, keine Speicherung von Adressen.

const crypto = require('node:crypto');
const fs = require('node:fs');
const frist = require('./frist');
const {GRENZEN, normalisiereName, Begrenzer, adressSchluessel, ohneWordExport, exportGesperrt, verbindungGueltig} = require('./regeln');

const DB = require('ep_etherpad-lite/node/db/DB');
const padManager = require('ep_etherpad-lite/node/db/PadManager');
// ReadOnlyManager hat in Etherpad 3.3.22 nur einen Default-Export.
const readOnlyMod = require('ep_etherpad-lite/node/db/ReadOnlyManager');
const readOnlyManager = readOnlyMod.default || readOnlyMod;
const padMessageHandler = require('ep_etherpad-lite/node/handler/PadMessageHandler');
const settings = require('ep_etherpad-lite/node/utils/Settings');
const {unpack} = require('ep_etherpad-lite/static/js/Changeset');

const log = require('log4js').getLogger('ep_familienwoelkchen');

// Konfiguration aus settings.json ("ep_familienwoelkchen": {...}).
const konf = () => ({
  schluessel: '', // interner API-Schlüssel der Verwaltung
  sperrDatei: '/run/familienwoelkchen-etherpad/sperre',
  datenPfad: '',
  ...(settings.ep_familienwoelkchen || {}),
});

const MINUTE = 60 * 1000;
const BEREINIGUNG_MS = 5 * MINUTE;

// Schlüssel im Etherpad-Datenspeicher.
const META = 'fw:meta:';
const ZAHL = 'fw:zahl:';

const db = () => DB.db;

// --- Zustand im Arbeitsspeicher (keine Persistenz) ---------------------------

const begrenzer = {
  neuJeAdresse: new Begrenzer({proMinute: 3, burst: 5}),
  neuGesamt: new Begrenzer({proMinute: 10, burst: 10}),
  oeffnenJeAdresse: new Begrenzer({proMinute: 30, burst: 60}),
};
// Plattenschutz: "offen", "keine-neuen" (D2 oder knappes Volume) oder
// "schreibsperre" (D3 oder volles Volume).
let schutz = 'offen';
let schutzBroker = 'offen';
let schutzVolume = 'offen';
// Pads, deren Löschung gerade läuft: Nachrichten werden verworfen.
const imLoeschen = new Set();

// --- Metadaten --------------------------------------------------------------

const metaLesen = async (id) => (await db().get(META + id)) || null;
const metaSchreiben = (id, m) => db().set(META + id, m);

const abgelaufen = (m, jetzt = Date.now()) => m != null && m.x <= jetzt;

// metaSicherstellen legt Metadaten für ein Pad ohne Eintrag an (etwa nach
// einer Wiederherstellung aus einer älteren Sicherung): Ablauf zwei Monate
// nach der letzten Revision.
const metaSicherstellen = async (pad) => {
  let m = await metaLesen(pad.id);
  if (m != null) return m;
  const zuletzt = (await pad.getLastEdit()) || Date.now();
  // Revision 0 ist die Neuanlage: ohne echte Änderung gilt die 24-Stunden-Frist.
  m = pad.head === 0
    ? {a: zuletzt, e: null, x: frist.nachAnlage(zuletzt), s: null}
    : {a: zuletzt, e: zuletzt, x: frist.zweiMonate(zuletzt), s: null};
  await metaSchreiben(pad.id, m);
  return m;
};

const alleMeta = async () => {
  const keys = (await db().findKeys(`${META}*`, null)) || [];
  const out = [];
  for (const k of keys) {
    const m = await db().get(k);
    if (m != null) out.push([k.slice(META.length), m]);
  }
  return out;
};

// --- Löschen -----------------------------------------------------------------

const trennen = (id, grund) => {
  // Offene Editorverbindungen sofort sperren (SPEC.md 11.2, 11.4).
  padMessageHandler.kickSessionsFromPad(id);
  log.info(`Verbindungen getrennt (${grund})`);
};

// padEntfernen entfernt ein Pad mit Revisionen, Chat, Autorenbezügen,
// Metadaten und Zähler. pruefeFrist: nur löschen, wenn der zuletzt gespeicherte
// Ablauf erreicht ist (eine gleichzeitige letzte Bearbeitung gewinnt).
const padEntfernen = async (id, {pruefeFrist}) => {
  if (imLoeschen.has(id)) return false;
  imLoeschen.add(id);
  try {
    trennen(id, 'Löschung');
    // Laufende Änderungen dieses Pads abschließen lassen.
    await new Promise((r) => setTimeout(r, 200));
    if (pruefeFrist) {
      const m = await metaLesen(id);
      if (m != null && !abgelaufen(m)) return false;
    }
    if (await padManager.doesPadExist(id)) {
      const pad = await padManager.getPad(id);
      await pad.remove();
    }
    // Pad.remove legt die Readonly-Zuordnung parallel zum Löschen neu an
    // (Wettlauf in Etherpad 3.3.22); deshalb danach selbst entfernen.
    const ro = await db().get(`pad2readonly:${id}`);
    if (ro) await db().remove(`readonly2pad:${ro}`);
    await db().remove(`pad2readonly:${id}`);
    await db().remove(META + id);
    await db().remove(ZAHL + id);
    trennen(id, 'nach der Löschung');
    return true;
  } finally {
    imLoeschen.delete(id);
  }
};

// autorenBereinigen entfernt pseudonyme Autoren ohne Pad und die
// Cookie-Zuordnungen auf sie (SPEC.md 11.2: nicht mehr nötige Autorenbezüge).
const autorenBereinigen = async () => {
  const geloescht = new Set();
  // Autoren offener Verbindungen bleiben, auch wenn sie noch nichts schreiben.
  const verbunden = new Set(Object.values(padMessageHandler.sessioninfos).map((x) => x && x.author).filter(Boolean));
  for (const k of (await db().findKeys('globalAuthor:*', null)) || []) {
    if (verbunden.has(k.slice('globalAuthor:'.length))) continue;
    const a = await db().get(k);
    if (a == null || a.padIDs == null || Object.keys(a.padIDs).length === 0) {
      await db().remove(k);
      geloescht.add(k.slice('globalAuthor:'.length));
    }
  }
  for (const k of (await db().findKeys('token2author:*', null)) || []) {
    const id = await db().get(k);
    if (id == null || geloescht.has(id) || (await db().get(`globalAuthor:${id}`)) == null) await db().remove(k);
  }
  // Verwaiste Readonly-Zuordnungen (etwa aus älteren Löschungen).
  for (const k of (await db().findKeys('pad2readonly:*', null)) || []) {
    const id = k.slice('pad2readonly:'.length);
    if (!(await padManager.doesPadExist(id))) {
      const ro = await db().get(k);
      if (ro) await db().remove(`readonly2pad:${ro}`);
      await db().remove(k);
    }
  }
};

let bereinigungLaeuft = null;
const bereinigen = async () => {
  if (bereinigungLaeuft) return bereinigungLaeuft;
  bereinigungLaeuft = (async () => {
    let n = 0;
    const jetzt = Date.now();
    for (const [id, m] of await alleMeta()) {
      if (abgelaufen(m, jetzt) && await padEntfernen(id, {pruefeFrist: true})) n++;
    }
    // Pads ohne Metadaten (fremd angelegt) erhalten eine Frist.
    const {padIDs} = await padManager.listAllPads();
    for (const id of padIDs) {
      if ((await metaLesen(id)) == null) await metaSicherstellen(await padManager.getPad(id));
    }
    await autorenBereinigen();
    if (n > 0) log.info(`${n} abgelaufene Pads entfernt`);
    return n;
  })();
  try {
    return await bereinigungLaeuft;
  } finally {
    bereinigungLaeuft = null;
  }
};

// --- Plattenschutz -----------------------------------------------------------

const schutzAktualisieren = () => {
  const k = konf();
  try {
    const t = fs.readFileSync(k.sperrDatei, 'utf8').trim();
    schutzBroker = ['offen', 'keine-neuen', 'schreibsperre'].includes(t) ? t : 'schreibsperre';
  } catch (err) {
    // Fehlt die Datei, gilt der Broker-Zustand als offen; der Broker legt
    // sie bei jeder Stufe an (SPEC.md 19.2).
    schutzBroker = err.code === 'ENOENT' ? 'offen' : 'schreibsperre';
  }
  if (k.datenPfad) {
    try {
      const s = fs.statfsSync(k.datenPfad);
      const frei = s.bavail * s.bsize;
      const gesamt = s.blocks * s.bsize;
      // Hartes Budget des Datenvolumes: unter 5 % keine Schreibzugriffe mehr,
      // unter 15 % keine neuen Pads.
      if (frei < gesamt * 0.05 || frei < 32 * 1024 * 1024) schutzVolume = 'schreibsperre';
      else if (frei < gesamt * 0.15) schutzVolume = 'keine-neuen';
      else schutzVolume = 'offen';
    } catch {
      schutzVolume = 'schreibsperre';
    }
  }
  const rang = {'offen': 0, 'keine-neuen': 1, 'schreibsperre': 2};
  const neu = rang[schutzBroker] >= rang[schutzVolume] ? schutzBroker : schutzVolume;
  if (neu !== schutz) {
    log.warn(`Plattenschutz: ${schutz} -> ${neu}`);
    schutz = neu;
    if (schutz === 'schreibsperre') {
      // Bestehende Editorverbindungen schreiben nicht weiter.
      for (const id of Object.values(padMessageHandler.sessioninfos).map((s) => s && s.padId)) {
        if (id) padMessageHandler.kickSessionsFromPad(id);
      }
    }
  }
};

// --- Zähler ------------------------------------------------------------------

const zaehlen = async (id) => {
  const monat = frist.berlinMonat(Date.now());
  const z = (await db().get(ZAHL + id)) || {m: monat, n: 0, vm: null, vn: 0};
  if (z.m !== monat) {
    // Nur der laufende und der vorherige Monat (SPEC.md 8.1, 11.3).
    if (z.m === frist.vormonat(monat)) {
      z.vm = z.m;
      z.vn = z.n;
    } else {
      z.vm = null;
      z.vn = 0;
    }
    z.m = monat;
    z.n = 0;
  }
  z.n += 1;
  await db().set(ZAHL + id, z);
};

const uebersicht = async () => {
  const jetzt = Date.now();
  const monat = frist.berlinMonat(jetzt);
  const vormonat = frist.vormonat(monat);
  const metas = await alleMeta();
  const lebend = metas.filter(([, m]) => !abgelaufen(m, jetzt));
  const top = [];
  for (const [id] of lebend) {
    const z = await db().get(ZAHL + id);
    if (z == null) continue;
    const n = z.m === vormonat ? z.n : (z.vm === vormonat ? z.vn : 0);
    if (n > 0) top.push({pad: id, aufrufe: n});
  }
  top.sort((a, b) => b.aufrufe - a.aufrufe || (a.pad < b.pad ? -1 : a.pad > b.pad ? 1 : 0));
  return {
    pads: lebend.length,
    gesperrt: lebend.filter(([, m]) => m.s != null).length,
    grenze: GRENZEN.pads,
    monat, vormonat,
    top: top.slice(0, 5),
    verbindungen: padMessageHandler.getTotalActiveUsers(),
    schutz,
  };
};

// --- Zugriffsregeln ----------------------------------------------------------

// zugang prüft ein Pad vor dem Öffnen. Liefert "ok", "gesperrt", "voll"
// (Padgrenze oder Plattenschutz) oder "ungueltig".
const zugang = async (id) => {
  if (normalisiereName(id) !== id) return 'ungueltig';
  if (imLoeschen.has(id)) return 'gesperrt';
  let m = await metaLesen(id);
  if (abgelaufen(m)) {
    // Abgelaufen ist wie nicht vorhanden: sofort entfernen, dann neu anlegbar.
    await padEntfernen(id, {pruefeFrist: true});
    m = await metaLesen(id);
  }
  if (m != null && m.s != null) return 'gesperrt';
  if (m == null && !(await padManager.doesPadExist(id))) {
    if (schutz !== 'offen') return 'voll';
    if ((await uebersicht()).pads >= GRENZEN.pads) return 'voll';
  }
  return 'ok';
};

const NEUTRAL = (titel, text) => `<!doctype html><html lang="de"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1"><title>${titel}</title>
<style>body{font-family:system-ui,sans-serif;background:#16181d;color:#e6e6e6;max-width:36rem;margin:4rem auto;padding:0 1rem;line-height:1.5}a{color:#8ab4f8}</style>
</head><body><h1>${titel}</h1><p>${text}</p><p><a href="/">Zur Startseite</a></p></body></html>`;

const seiten = {
  gesperrt: [410, NEUTRAL('Pad nicht verfügbar', 'Dieses Pad ist nicht verfügbar.')],
  voll: [503, NEUTRAL('Gerade keine neuen Pads', 'Im Moment können keine neuen Pads angelegt werden. Bitte später erneut versuchen.')],
  ungueltig: [404, NEUTRAL('Ungültiger Padname', 'Padnamen bestehen aus 1 bis 50 Buchstaben (a–z), Ziffern, Bindestrichen und Unterstrichen.')],
  zuviel: [429, NEUTRAL('Zu viele Aufrufe', 'Bitte einen Moment warten und dann erneut versuchen.')],
};

const sende = (res, art) => {
  const [code, html] = seiten[art];
  res.status(code).set({'Content-Type': 'text/html; charset=utf-8', 'Cache-Control': 'no-store'}).send(html);
};

const clientAdresse = (req) => adressSchluessel(req.ip);
// Wie trust proxy = 1: der rechte Eintrag stammt von Caddy, linke kann der
// Client selbst mitschicken.
const socketAdresse = (socket) => {
  const h = socket.request && socket.request.headers && socket.request.headers['x-forwarded-for'];
  return adressSchluessel(typeof h === 'string' ? h.split(',').pop().trim() : socket.request && socket.request.ip);
};

// --- Interne Verwaltungsschnittstelle -----------------------------------------

const schluesselOk = (req) => {
  const k = konf().schluessel;
  const h = req.get('x-fw-schluessel') || '';
  if (!k || h.length !== k.length) return false;
  return crypto.timingSafeEqual(Buffer.from(h), Buffer.from(k));
};

const jsonBody = (req) => new Promise((resolve, reject) => {
  // Etherpad parst JSON-Bodies teils schon global (express.json); dann ist der
  // Datenstrom verbraucht (S5-Laborbefund).
  if (req.body != null && typeof req.body === 'object' && !Buffer.isBuffer(req.body)) return resolve(req.body);
  if (req.readableEnded) return resolve({});
  let s = '';
  req.setEncoding('utf8');
  req.on('data', (c) => {
    s += c;
    if (s.length > 4096) reject(new Error('zu groß'));
  });
  req.on('end', () => {
    try {
      resolve(s ? JSON.parse(s) : {});
    } catch (err) {
      reject(err);
    }
  });
  req.on('error', reject);
});

const intern = async (req, res) => {
  if (!schluesselOk(req)) return res.status(404).end();
  const pfad = req.path.slice('/fw-intern/'.length);
  try {
    if (req.method === 'GET' && pfad === 'uebersicht') return res.json(await uebersicht());
    if (req.method === 'GET' && pfad === 'pad') {
      const id = normalisiereName(String(req.query.name || ''));
      if (id == null) return res.status(400).json({fehler: 'ungueltiger_name'});
      const m = await metaLesen(id);
      const existiert = m != null && !abgelaufen(m) && await padManager.doesPadExist(id);
      if (!existiert) return res.json({name: id, existiert: false});
      const z = await db().get(ZAHL + id);
      return res.json({name: id, existiert: true, angelegt: m.a, zuletzt: m.e, ablauf: m.x,
        gesperrt: m.s, aufrufeMonat: z && z.m === frist.berlinMonat(Date.now()) ? z.n : 0});
    }
    if (req.method !== 'POST') return res.status(405).end();
    const body = await jsonBody(req);
    if (pfad === 'bereinigen') return res.json({entfernt: await bereinigen()});
    if (pfad === 'alle-loeschen') {
      // Abwahl von Etherpad (SPEC.md 3.3.1): alles aus dem Livebestand.
      let n = 0;
      const ids = new Set([...(await padManager.listAllPads()).padIDs, ...(await alleMeta()).map(([id]) => id)]);
      for (const id of ids) if (await padEntfernen(id, {pruefeFrist: false})) n++;
      return res.json({geloescht: n});
    }
    const id = normalisiereName(String(body.name || ''));
    if (id == null) return res.status(400).json({fehler: 'ungueltiger_name'});
    const m = await metaLesen(id);
    if (m == null || abgelaufen(m) || !(await padManager.doesPadExist(id))) {
      return res.status(404).json({fehler: 'nicht_gefunden'});
    }
    if (pfad === 'sperren') {
      m.s = Date.now();
      await metaSchreiben(id, m);
      trennen(id, 'Sperre');
      return res.json({name: id, gesperrt: m.s});
    }
    if (pfad === 'entsperren') {
      m.s = null;
      await metaSchreiben(id, m);
      return res.json({name: id, gesperrt: null});
    }
    if (pfad === 'loeschen') return res.json({name: id, geloescht: await padEntfernen(id, {pruefeFrist: false})});
    return res.status(404).end();
  } catch (err) {
    log.error(`interne Schnittstelle: ${err && err.message}`);
    return res.status(500).json({fehler: 'intern'});
  }
};

// --- Hooks -------------------------------------------------------------------

let zeitgeber = [];

exports.init_ep_familienwoelkchen = async () => {
  schutzAktualisieren();
};

exports.expressPreSession = async (hookName, {app}) => {
  // Etherpad setzt bei trustProxy `trust proxy = true`; Express nimmt dann den
  // linken Eintrag aus X-Forwarded-For, den ein Client selbst mitschicken kann
  // (Meldung ERR_ERL_PERMISSIVE_TRUST_PROXY von express-rate-limit). Vor
  // Etherpad steht genau ein Proxy (Caddy über den Unix-Socket); es zählt nur
  // dessen Eintrag. Gilt auch für socket.io, das die Vertrauensfunktion der App
  // verwendet.
  if (settings.trustProxy) app.set('trust proxy', 1);
  app.use(async (req, res, next) => {
    try {
      if (req.path.startsWith('/fw-intern/')) return await intern(req, res);
      // Öffentliche Pfade: nur /p/NAME und die Unterseiten des Editors.
      const t = /^\/p\/([^/]*)(\/.*)?$/.exec(req.path);
      if (t == null) return next();
      if (t[2] != null && /^\/import/.test(t[2])) return res.status(404).end();
      let roh;
      try {
        roh = decodeURIComponent(t[1]);
      } catch {
        return sende(res, 'ungueltig');
      }
      // Nur-Lesen-Links: Kennung r.<32 hex> auf das echte Pad abbilden und
      // dessen Frist und Sperre prüfen; nie ein Pad neu anlegen.
      if (/^r\.[0-9a-f]{32}$/.test(roh)) {
        const echt = await readOnlyManager.getPadId(roh);
        if (!echt || normalisiereName(echt) !== echt || !(await padManager.doesPadExist(echt))) return sende(res, 'ungueltig');
        if (t[2] == null && !begrenzer.oeffnenJeAdresse.erlaubt(clientAdresse(req))) return sende(res, 'zuviel');
        const z = await zugang(echt);
        if (z !== 'ok') return sende(res, z);
        return next();
      }
      const id = normalisiereName(roh);
      if (id == null) return sende(res, 'ungueltig');
      if (id !== roh) return res.redirect(301, `/p/${id}${t[2] || ''}`);
      if (t[2] == null && !begrenzer.oeffnenJeAdresse.erlaubt(clientAdresse(req))) return sende(res, 'zuviel');
      const z = await zugang(id);
      if (z !== 'ok') return sende(res, z);
      return next();
    } catch (err) {
      return next(err);
    }
  });
  // DOCX-Export gesperrt. Gleiches Muster wie Etherpads Exportroute, damit
  // Groß-/Kleinschreibung, Schrägstrich am Ende und Prozentkodierung genauso
  // ausgewertet werden; die Route liegt vor der von Etherpad.
  app.get('/p/:pad{/:rev}/export/:type', (req, res, next) => {
    if (exportGesperrt(req.params.type)) return res.status(404).end();
    return next();
  });
};

exports.eejsBlock_exportColumn = (hookName, args) => {
  args.content = ohneWordExport(args.content);
};

exports.expressCreateServer = async () => {
  // Vor der Freigabe: abgelaufene Pads entfernen (SPEC.md 11.2, auch nach
  // Neustart oder Wiederherstellung).
  await bereinigen();
  for (const z of zeitgeber) clearInterval(z);
  zeitgeber = [
    setInterval(() => bereinigen().catch((err) => log.error(`Bereinigung: ${err && err.message}`)), BEREINIGUNG_MS),
    setInterval(schutzAktualisieren, 5000),
  ];
  for (const z of zeitgeber) z.unref();
};

exports.shutdown = async () => {
  for (const z of zeitgeber) clearInterval(z);
  zeitgeber = [];
};

// Etherpad ruft onAccessCheck synchron auf (für jede Socket-Nachricht und jeden
// Export) und wertet nur ein direkt geliefertes false aus; ein Promise würde
// übergangen. Synchron bekannt ist nur eine laufende Löschung. Sperre, Ablauf und
// Grenzen prüfen expressPreSession (HTTP unter /p/) und handleMessage (jede
// Socket-Nachricht).
exports.onAccessCheck = (hookName, {padID}) => (imLoeschen.has(padID) ? false : undefined);

const abweisen = (socket, grund) => {
  socket.emit('message', {disconnect: grund});
  socket.disconnect(true);
  return null;
};

exports.handleMessage = async (hookName, {message, sessionInfo, socket}) => {
  const id = sessionInfo && sessionInfo.padId;
  if (message.type === 'CLIENT_READY') {
    if (id == null) return undefined;
    if (padMessageHandler.getTotalActiveUsers() >= GRENZEN.verbindungen) return abweisen(socket, 'rateLimited');
    if ((await zugang(id)) !== 'ok') return abweisen(socket, 'deleted');
    if (!(await padManager.doesPadExist(id))) {
      const a = socketAdresse(socket);
      if (!begrenzer.neuJeAdresse.erlaubt(a) || !begrenzer.neuGesamt.erlaubt('alle')) return abweisen(socket, 'rateLimited');
    }
    return undefined;
  }
  // Jede weitere Nachricht (Bearbeiten, Verlauf, Namensänderung, …) nur, solange
  // das Pad besteht und frei ist; sonst die Verbindung wirklich trennen.
  if (id == null) return abweisen(socket, 'deleted');
  const m = await metaLesen(id);
  const existiert = m != null || (await padManager.doesPadExist(id));
  if (!verbindungGueltig({meta: m, existiert, imLoeschen: imLoeschen.has(id), jetzt: Date.now()})) {
    return abweisen(socket, 'deleted');
  }
  if (message.type !== 'COLLABROOM' || message.data == null) return undefined;
  const art = message.data.type;
  if (art === 'CHAT_MESSAGE') return null; // Chat ist abgeschaltet
  if (art !== 'USER_CHANGES') return undefined;
  if (schutz === 'schreibsperre') return abweisen(socket, 'deleted');
  try {
    if (unpack(message.data.changeset).newLen > GRENZEN.textBytes) return abweisen(socket, 'badChangeset');
  } catch {
    return abweisen(socket, 'badChangeset');
  }
  return undefined;
};

exports.padCreate = async (hookName, {pad}) => {
  const jetzt = Date.now();
  await metaSchreiben(pad.id, {a: jetzt, e: null, x: frist.nachAnlage(jetzt), s: null});
};

exports.padUpdate = async (hookName, {pad}) => {
  // Echte Inhaltsänderung: Frist zwei Kalendermonate ab jetzt (SPEC.md 11.2).
  const jetzt = Date.now();
  const m = (await metaLesen(pad.id)) || {a: jetzt, s: null};
  m.e = jetzt;
  m.x = frist.zweiMonate(jetzt);
  await metaSchreiben(pad.id, m);
};

exports.padLoad = async (hookName, {pad}) => {
  await metaSicherstellen(pad);
};

exports.padRemove = async (hookName, {pad}) => {
  await db().remove(META + pad.id);
  await db().remove(ZAHL + pad.id);
};

exports.userJoin = async (hookName, {padId}) => {
  await zaehlen(padId);
};

exports.clientVars = async () => ({
  // Chat ist abgeschaltet; die Oberfläche blendet ihn aus.
  fwChatAus: true,
});

// Für Tests.
exports._intern = {zugang, bereinigen, uebersicht, padEntfernen, schutzAktualisieren, zaehlen};
