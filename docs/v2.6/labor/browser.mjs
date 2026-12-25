// Prüft die Freigabeseiten von GPS in echtem Chromium (nur Labor). Läuft auf
// dem Entwicklungsrechner durch einen SSH-Tunnel zur Labor-VM.
// Aufruf: node browser.mjs PORT AUSGABE LINK_KARTE LINK_AUSSEN
// puppeteer-core muss im Arbeitsverzeichnis installiert sein.
import { createRequire } from "node:module";
import { writeFileSync } from "node:fs";
import path from "node:path";
const puppeteer = createRequire(path.join(process.cwd(), "x.js"))("puppeteer-core");
const [port, aus, karte, aussen] = process.argv.slice(2);
let fehler = 0;
const ok = (b, t) => { console.log((b ? "OK      " : "FEHLER  ") + t); if (!b) fehler++; };
const b = await puppeteer.launch({ executablePath: "/usr/bin/chromium", headless: true, args: ["--no-sandbox", "--use-angle=swiftshader", "--enable-unsafe-swiftshader", "--ignore-certificate-errors", "--host-resolver-rules=MAP *.familie.test 127.0.0.1"] });
async function seite(link, name) {
  const p = await b.newPage(), ziele = [], meldungen = [];
  await p.setViewport({ width: 420, height: 900 });
  p.on("request", (r) => ziele.push(r.url()));
  p.on("console", (m) => { if (m.type() === "error" && !/favicon|404/.test(m.text())) meldungen.push(m.text().slice(0, 200)); });
  p.on("pageerror", (e) => meldungen.push(String(e).slice(0, 200)));
  await p.goto(`https://gps.familie.test:${port}${link}`);
  await new Promise((r) => setTimeout(r, 7000));
  const bild = await p.screenshot({ path: path.join(aus, `gps-${name}.png`) });
  const dom = await p.evaluate(() => ({ karte: !document.getElementById("gps-karte").hidden, draussen: !document.getElementById("gps-ausserhalb").hidden, link: document.querySelector("#gps-ausserhalb a")?.href || "", lage: document.getElementById("gps-lage").textContent, quelle: document.querySelector(".maplibregl-ctrl-attrib")?.textContent || "" }));
  // Verschiedene Farben im Kartenfeld: ein leeres Feld hat nur eine Handvoll.
  const farben = await p.evaluate(async (b64) => {
    const i = new Image(); i.src = "data:image/png;base64," + b64; await i.decode();
    const c = document.createElement("canvas"); c.width = i.width; c.height = i.height;
    const x = c.getContext("2d"); x.drawImage(i, 0, 0);
    const d = x.getImageData(30, 260, 340, 300).data, s = new Set();
    for (let k = 0; k < d.length; k += 4) s.add((d[k] >> 3) << 10 | (d[k + 1] >> 3) << 5 | d[k + 2] >> 3);
    return s.size;
  }, Buffer.from(bild).toString("base64"));
  await p.close();
  return { ziele, meldungen, dom, farben };
}
const k = await seite(karte, "karte"), a = await seite(aussen, "aussen");
console.log(`  Farben im Kartenfeld: ${k.farben}; ${k.dom.lage}`);
ok(k.dom.karte && !k.dom.draussen && k.farben > 60 && /OpenStreetMap/.test(k.dom.quelle), "Köln: Karte gezeichnet, Quelle genannt, kein OSM-Link");
ok(!a.dom.karte && a.dom.draussen && a.dom.link.startsWith("https://www.openstreetmap.org/?mlat=39.57"), "Mallorca: Link zu OpenStreetMap statt der Karte");
const fremd = [...k.ziele, ...a.ziele].filter((u) => !u.startsWith("data:") && !u.startsWith("blob:") && new URL(u).hostname !== "gps.familie.test");
ok(k.ziele.some((u) => /\/kachel\/\d+\/\d+\/\d+$/.test(u)) && fremd.length === 0, `alle ${k.ziele.length + a.ziele.length} Anfragen beider Seiten gehen an den eigenen Server${fremd.length ? ": " + fremd[0] : ""}`);
ok(k.meldungen.length + a.meldungen.length === 0, `keine Fehler und Verstöße gegen die Richtlinie ${[...k.meldungen, ...a.meldungen].join(" | ")}`);
await b.close();
process.exit(fehler ? 1 : 0);
