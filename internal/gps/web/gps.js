// GPS (SPEC.md 10.8): Karte, Verlauf und Freigabelinks. Liegt ein Standort
// außerhalb der Karte dieses Servers, erscheint statt der Karte ein Link zu
// openstreetmap.org; erst der Klick darauf verrät den Ort dort.
"use strict";
(function () {
  const feld = document.getElementById("gps");
  if (!feld) return;
  const $ = (id) => document.getElementById(id);
  const kasten = $("gps-karte"), draussen = $("gps-ausserhalb"), lage = $("gps-lage");
  const freigabe = feld.dataset.modus === "freigabe";
  const farbeAlt = 15 * 60; // Sekunden, ab denen ein Standort als alt gilt
  let stand = null, wahl = "", verlauf = null, stelle = -1;
  let karte = null, bereit = false, kaputt = false, marken = [], gezeigt = "";

  const zeit = (t) => new Date(t * 1000).toLocaleString("de-DE", { day: "2-digit", month: "2-digit", hour: "2-digit", minute: "2-digit", timeZone: "Europe/Berlin" });
  function vor(sek) {
    if (sek < 90) return "gerade eben";
    if (sek < 5400) return "vor " + Math.round(sek / 60) + " Minuten";
    return "vor " + Math.round(sek / 3600) + " Stunden";
  }
  const genau = (p) => (p.genau >= 0 ? ", auf etwa " + (p.genau >= 1000 ? (p.genau / 1000).toFixed(1).replace(".", ",") + " km" : p.genau + " m") + " genau" : "");
  const osm = (p) => "https://www.openstreetmap.org/?mlat=" + p.lat.toFixed(6) + "&mlon=" + p.lon.toFixed(6) + "#map=16/" + p.lat.toFixed(6) + "/" + p.lon.toFixed(6);

  function knoten(typ, text, klasse) {
    const e = document.createElement(typ);
    if (text) e.textContent = text;
    if (klasse) e.className = klasse;
    return e;
  }

  // Karte anlegen, sobald der erste Standort auf ihr liegt.
  function karteBauen(mitte) {
    if (karte || kaputt) return;
    try {
      karte = new FWKarte.Map({
        container: kasten, style: FWKarte.stil(location.origin + feld.dataset.kacheln),
        center: mitte, zoom: 13, minZoom: 4, maxZoom: 18, attributionControl: false, dragRotate: false, pitchWithRotate: false, touchPitch: false,
        locale: { "NavigationControl.ZoomIn": "Vergrößern", "NavigationControl.ZoomOut": "Verkleinern", "Map.Title": "Karte" },
      });
    } catch (e) {
      kaputt = true; // etwa WebGL im Browser abgeschaltet
      karte = null;
      return;
    }
    karte.touchZoomRotate.disableRotation();
    karte.addControl(new FWKarte.NavigationControl({ showCompass: false }), "top-right");
    karte.addControl(new FWKarte.ScaleControl({ unit: "metric" }), "bottom-left");
    karte.addControl(new FWKarte.AttributionControl({ compact: false }), "bottom-right");
    karte.on("load", () => {
      karte.addSource("weg", { type: "geojson", data: { type: "FeatureCollection", features: [] } });
      karte.addLayer({ id: "weg-rand", type: "line", source: "weg", layout: { "line-join": "round", "line-cap": "round" }, paint: { "line-color": "#ffffff", "line-width": 7, "line-opacity": 0.8 } });
      karte.addLayer({ id: "weg", type: "line", source: "weg", layout: { "line-join": "round", "line-cap": "round" }, paint: { "line-color": "#d6006c", "line-width": 3.5 } });
      bereit = true;
      wegZeichnen();
    });
  }

  function wegZeichnen() {
    if (!bereit) return;
    const linien = [];
    let l = [];
    for (const p of verlauf || []) {
      if (p.in_karte) l.push([p.lon, p.lat]);
      else { if (l.length > 1) linien.push(l); l = []; }
    }
    if (l.length > 1) linien.push(l);
    karte.getSource("weg").setData({ type: "FeatureCollection", features: linien.map((c) => ({ type: "Feature", properties: {}, geometry: { type: "LineString", coordinates: c } })) });
  }

  // zeige bekommt die sichtbaren Standorte: [{name, ort}].
  function zeige(liste, neuerAusschnitt) {
    const kannKarte = stand.karte && !kaputt && typeof FWKarte !== "undefined";
    const drin = kannKarte ? liste.filter((g) => g.ort.in_karte) : [];
    if (drin.length) {
      kasten.hidden = false;
      karteBauen([drin[0].ort.lon, drin[0].ort.lat]);
    }
    const mitKarte = drin.length > 0 && karte !== null;
    kasten.hidden = !mitKarte;
    marken.forEach((m) => m.remove());
    marken = [];
    if (mitKarte) {
      karte.resize();
      for (const g of drin) {
        const e = knoten("div", "", "geraet-marke" + (stand.jetzt - g.ort.zeit > farbeAlt ? " alt" : ""));
        e.append(knoten("b", g.name), knoten("i"));
        marken.push(new FWKarte.Marker({ element: e, anchor: "bottom", offset: [0, 9] }).setLngLat([g.ort.lon, g.ort.lat]).addTo(karte));
      }
      if (neuerAusschnitt) {
        if (drin.length === 1) karte.jumpTo({ center: [drin[0].ort.lon, drin[0].ort.lat], zoom: Math.max(karte.getZoom(), 13) });
        else {
          const b = new FWKarte.LngLatBounds();
          drin.forEach((g) => b.extend([g.ort.lon, g.ort.lat]));
          karte.fitBounds(b, { padding: 70, maxZoom: 14, animate: false });
        }
      }
    }
    const weg = mitKarte ? liste.filter((g) => !g.ort.in_karte) : liste;
    draussen.replaceChildren();
    draussen.hidden = weg.length === 0;
    if (!weg.length) return;
    let grund = "Dieser Standort liegt außerhalb der Karte dieses Servers (sie zeigt nur Deutschland).";
    if (!stand.karte) grund = "Die Karte ist auf diesem Server noch nicht geladen.";
    else if (!kannKarte || (liste.some((g) => g.ort.in_karte) && !mitKarte)) grund = "Dieser Browser kann die Karte nicht anzeigen (WebGL ist abgeschaltet oder fehlt).";
    draussen.append(knoten("p", grund));
    for (const g of weg) {
      const p = knoten("p"), a = knoten("a", (weg.length > 1 || !freigabe ? g.name + ": " : "") + "Standort bei OpenStreetMap ansehen", "knopf");
      a.href = osm(g.ort);
      a.target = "_blank";
      a.rel = "noreferrer noopener";
      p.append(a);
      draussen.append(p);
    }
    draussen.append(knoten("p", "Der Link öffnet openstreetmap.org; erst mit dem Klick erfährt die Seite diesen Ort.", "leise"));
  }

  function darstellen(neuerAusschnitt) {
    const mitOrt = stand.geraete.filter((g) => g.ort);
    if (freigabe) {
      const g = stand.geraete[0];
      lage.textContent = g.ort ? "Stand: " + zeit(g.ort.zeit) + " (" + vor(stand.jetzt - g.ort.zeit) + ")" + genau(g.ort) : "In den letzten 24 Stunden hat das Gerät keinen Standort gesendet.";
      $("gps-ende").textContent = "Diese Freigabe endet am " + zeit(stand.ende) + ".";
      zeige(mitOrt, neuerAusschnitt);
      return;
    }
    const g = stand.geraete.find((x) => x.id === wahl);
    document.querySelectorAll("[data-geraet]").forEach((b) => b.setAttribute("aria-pressed", String(b.dataset.geraet === wahl)));
    $("gps-verlauf").hidden = !g;
    if (!g) {
      lage.textContent = mitOrt.length ? mitOrt.length + " von " + stand.geraete.length + " Geräten mit Standort in den letzten 24 Stunden." : "Kein Gerät hat in den letzten 24 Stunden einen Standort gesendet.";
      zeige(mitOrt, neuerAusschnitt);
      return;
    }
    const l = verlauf || [], letzter = stelle < 0 || stelle >= l.length - 1;
    const p = letzter ? g.ort : l[stelle];
    lage.textContent = p ? g.name + ": " + zeit(p.zeit) + " (" + vor(stand.jetzt - p.zeit) + ")" + genau(p) : g.name + ": kein Standort in den letzten 24 Stunden.";
    zeige(p ? [{ name: g.name, ort: p }] : [], neuerAusschnitt);
  }

  async function hole(url) {
    const r = await fetch(url, { credentials: "same-origin", redirect: "error", cache: "no-store" });
    if (!r.ok) throw r.status;
    return r.json();
  }

  async function verlaufLaden() {
    const id = wahl, l = await hole("/verlauf/" + id);
    if (id !== wahl) return;
    const amEnde = stelle < 0 || !verlauf || stelle >= verlauf.length - 1;
    const t = amEnde ? 0 : verlauf[stelle].zeit;
    verlauf = l;
    stelle = amEnde ? l.length - 1 : Math.max(0, l.findIndex((p) => p.zeit >= t));
    const r = $("gps-regler");
    r.max = Math.max(0, l.length - 1);
    r.value = Math.max(0, stelle);
    r.disabled = l.length < 2;
    $("gps-von").textContent = l.length ? zeit(l[0].zeit) + " bis " + zeit(l[l.length - 1].zeit) + ", " + (l.length === 1 ? "ein Punkt" : l.length + " Punkte") : "noch keine Punkte";
    wegZeichnen();
  }

  let uhr = 0;
  async function laden(neu) {
    clearTimeout(uhr);
    try {
      stand = await hole(feld.dataset.stand);
      if (wahl) await verlaufLaden();
      // Den Ausschnitt nur bei neuer Auswahl oder erster Anzeige setzen, sonst
      // spränge die Karte beim Lesen weg.
      const schluessel = wahl + "|" + stand.geraete.filter((g) => g.ort && g.ort.in_karte).length;
      darstellen(neu || schluessel !== gezeigt);
      gezeigt = schluessel;
    } catch (e) {
      if (freigabe && e === 404) {
        lage.textContent = "Diese Freigabe ist beendet.";
        kasten.hidden = draussen.hidden = true;
        $("gps-ende").textContent = "";
        return;
      }
      if (e === 401) { location.reload(); return; } // Sitzung abgelaufen: zur Anmeldung
      lage.textContent = "Der Standort ist gerade nicht abrufbar. Neuer Versuch in 30 Sekunden.";
    }
    uhr = setTimeout(() => laden(false), 30000);
  }

  if (!freigabe) {
    document.querySelectorAll("[data-geraet]").forEach((b) => {
      b.hidden = false;
      b.addEventListener("click", () => {
        wahl = b.dataset.geraet;
        verlauf = null;
        stelle = -1;
        wegZeichnen();
        laden(true);
      });
    });
    $("gps-regler").addEventListener("input", (e) => {
      stelle = Number(e.target.value);
      const p = verlauf[stelle];
      darstellen(false);
      if (p && p.in_karte && karte && !karte.getBounds().contains([p.lon, p.lat])) karte.panTo([p.lon, p.lat], { animate: false });
    });
    document.querySelectorAll("[data-kopieren]").forEach((b) => {
      b.hidden = false;
      b.addEventListener("click", async () => {
        const e = $(b.dataset.kopieren);
        e.select();
        try { await navigator.clipboard.writeText(e.value); b.textContent = "Kopiert"; } catch (x) { document.execCommand("copy"); }
      });
    });
  }
  laden(true);
})();
