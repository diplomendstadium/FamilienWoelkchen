// Große Tor-Freigabe im echten Browser (v2.9, nur Labor): Anmeldung unter tor.,
// Upload mit Verschlüsselung auf der Seite, dann Download und Entschlüsselung auf
// der Onion-Seite. Chromium wird über sein Debug-Protokoll gesteuert.
// Aufruf: node torfreigabe-browser.mjs HTTPS_PORT ONION_PORT INITIALPASSWORT DATEI ORDNER
// Die Ports führen per SSH zum Zielserver (torfreigabe-gross.sh).
import { spawn } from "node:child_process";
import { createHash, createHmac } from "node:crypto";
import { createReadStream, existsSync, mkdirSync, readdirSync, statSync } from "node:fs";
import { join } from "node:path";

const [, , https, onion, initial, datei, ordner] = process.argv;
const NEU = "labor-neues-passwort-tor-2029", TOR = "https://tor.familie.test";
const schlaf = (ms) => new Promise((r) => setTimeout(r, ms));
let fehler = 0;
const pruef = (ok, text) => { console.log(`${ok ? "OK     " : "FEHLER "} ${text}`); if (!ok) fehler++; };

function totp(seed) {
  let bits = "";
  for (const c of seed.replace(/[ =]/g, "")) bits += "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567".indexOf(c).toString(2).padStart(5, "0");
  const key = Buffer.from(bits.match(/.{8}/g).map((b) => parseInt(b, 2)));
  const t = Buffer.alloc(8);
  t.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30000)));
  const h = createHmac("sha1", key).update(t).digest(), o = h[19] & 15;
  return String((h.readUInt32BE(o) & 0x7fffffff) % 1e6).padStart(6, "0");
}
const summe = (p) => new Promise((ok, nein) => { const h = createHash("sha256"); createReadStream(p).on("data", (d) => h.update(d)).on("end", () => ok(h.digest("hex"))).on("error", nein); });

mkdirSync(ordner, { recursive: true });
const start = (extra) => spawn("chromium", ["--headless=new", "--remote-debugging-port=9333", `--user-data-dir=${join(ordner, "profil")}`, "--no-first-run",
  "--ignore-certificate-errors", `--host-resolver-rules=MAP tor.familie.test:443 127.0.0.1:${https},MAP *.onion:80 127.0.0.1:${onion},MAP * ~NOTFOUND,EXCLUDE 127.0.0.1`, ...extra, "about:blank"], { stdio: "ignore" });

async function verbinden() {
  for (let i = 0; i < 60; i++) {
    try {
      const l = await (await fetch("http://127.0.0.1:9333/json")).json();
      const ws = new WebSocket(l.find((x) => x.type === "page").webSocketDebuggerUrl);
      await new Promise((ok, nein) => { ws.onopen = ok; ws.onerror = nein; });
      const offen = new Map(); let n = 0;
      ws.onmessage = (e) => { const m = JSON.parse(e.data); if (m.id && offen.has(m.id)) { offen.get(m.id)(m); offen.delete(m.id); } };
      const cdp = (method, params = {}) => new Promise((ok, nein) => { offen.set(++n, (m) => m.error ? nein(new Error(method + ": " + m.error.message)) : ok(m.result)); ws.send(JSON.stringify({ id: n, method, params })); });
      const js = async (ausdruck) => (await cdp("Runtime.evaluate", { expression: ausdruck, returnByValue: true, awaitPromise: true })).result.value;
      const bis = async (ausdruck, s) => { const ende = Date.now() + s * 1000; for (;;) { try { const v = await js(ausdruck); if (v) return v; } catch { /* Seite wechselt */ } if (Date.now() > ende) throw new Error("Zeit: " + ausdruck + " / " + await js("location.href + ' ' + document.body.innerText.slice(0,400)")); await schlaf(300); } };
      const zu = async (u) => { await cdp("Page.navigate", { url: u }); await schlaf(300); await bis("document.readyState === 'complete'", 60); };
      const bild = async (name) => { const b = await cdp("Page.captureScreenshot", { format: "png", captureBeyondViewport: true }); (await import("node:fs")).writeFileSync(join(ordner, name), Buffer.from(b.data, "base64")); };
      return { cdp, js, bis, zu, bild, ws };
    } catch { await schlaf(250); }
  }
  throw new Error("Chromium nicht erreichbar");
}
const fuellen = (w) => Object.entries(w).map(([k, v]) => `document.querySelector('[name=${k}]').value=${JSON.stringify(v)};`).join("") + "document.querySelector('main form button[type=submit]').click(); true";

let c = start([]);
let b = await verbinden();
await b.zu(TOR + "/anmelden");
await b.js(fuellen({ benutzer: "hausmeister", passwort: initial }));
await b.bis("location.pathname === '/einrichtung/passwort'", 20);
await b.js(fuellen({ neu: NEU, neu2: NEU }));
await b.bis("location.pathname === '/einrichtung/faktor'", 20);
const seed = await b.bis("(document.querySelector('p.geheim')||{}).textContent", 20);
await b.js(fuellen({ code: totp(seed) }));
await b.bis("location.pathname === '/einrichtung/codes'", 20);
await b.zu(TOR + "/neu");
const groesse = statSync(datei).size;
console.log("  Seite: " + await b.js("document.querySelector('label[for=datei]').textContent"));
await b.bis("document.getElementById('vorschlag').value.length > 11", 20);
await b.bild("neu.png");
const { root } = await b.cdp("DOM.getDocument");
const { nodeId } = await b.cdp("DOM.querySelector", { nodeId: root.nodeId, selector: "#datei" });
await b.cdp("DOM.setFileInputFiles", { files: [datei], nodeId });
let t = Date.now();
await b.js("document.querySelector('[name=grenze][value=\"0\"]').checked = true; document.querySelector('#neu button[type=submit]').click(); true");
const link = await b.bis("(document.getElementById('ergebnis').hidden ? (document.getElementById('neu').querySelector('button[type=submit]').disabled ? '' : 'Fehler: ' + document.getElementById('meldung').textContent) : document.getElementById('link').value)", 900);
const passwort = await b.js("document.getElementById('passwort').value");
pruef(link.startsWith("http://"), `Upload von ${(groesse / 1e9).toFixed(2)} GB im Browser (${Math.round((Date.now() - t) / 1000)} s) ${link.startsWith("http") ? "" : link}`);
await b.bild("ergebnis.png");
await b.zu(TOR + "/");
pruef(/aktiv/.test(await b.js("document.body.innerText")), "Freigabe steht in der Liste als aktiv");
b.ws.close(); c.kill(); await schlaf(1500);
if (link.startsWith("http://")) {
  // Wie im Tor Browser gilt die Onion-Adresse als sicherer Kontext.
  c = start(["--unsafely-treat-insecure-origin-as-secure=" + link.replace(/\/$/, "")]);
  b = await verbinden();
  await b.cdp("Browser.setDownloadBehavior", { behavior: "allow", downloadPath: ordner });
  await b.zu(link);
  pruef(await b.js("document.querySelector('details').open && document.body.innerText.includes('Die Datei ist groß')") === groesse >= 1e9, "Hinweis auf age bei großen Dateien");
  await b.js("document.getElementById('passwort').value = 'falsch-falsch-falsch'; document.querySelector('#pruefen button').click(); true");
  await b.bis("document.getElementById('meldung').textContent.length > 5 && !document.querySelector('#pruefen button').disabled", 60);
  pruef(await b.js("document.getElementById('bereit').hidden"), "falsches Passwort abgelehnt: " + await b.js("document.getElementById('meldung').textContent"));
  await b.js(`document.getElementById('passwort').value = ${JSON.stringify(passwort)}; document.querySelector('#pruefen button').click(); true`);
  await b.bis("!document.getElementById('bereit').hidden", 60);
  await b.bild("onion.png");
  t = Date.now();
  await b.js("document.getElementById('laden').click(); true");
  await b.bis("!document.getElementById('fertig').hidden || document.getElementById('laden').disabled === false", 900);
  console.log("  entschlüsselt nach " + Math.round((Date.now() - t) / 1000) + " s " + await b.js("document.getElementById('meldung').textContent"));
  await b.js("document.getElementById('speichern').click(); true");
  const ziel = join(ordner, datei.split("/").pop());
  for (let i = 0; i < 240 && !(existsSync(ziel) && statSync(ziel).size === groesse && !readdirSync(ordner).some((n) => n.endsWith(".crdownload"))); i++) await schlaf(500);
  pruef(existsSync(ziel) && await summe(ziel) === await summe(datei), "im Browser entschlüsselte Datei ist unverändert, mit richtigem Namen");
  b.ws.close(); c.kill();
}
console.log(`${fehler} Fehler`);
process.exit(fehler ? 1 : 0);
