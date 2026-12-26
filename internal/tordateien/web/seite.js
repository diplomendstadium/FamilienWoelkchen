// Seite einer Freigabe. Prüft das
// Passwort am Kopf des age-Chiffrats (ungezählt), lädt danach das Chiffrat
// (gezählt), entschlüsselt es im Browser und packt die eine Datei aus dem
// tar-Archiv. Das Passwort verlässt den Browser nie.
"use strict";
(function () {
  var form = document.getElementById("pruefen");
  var feld = document.getElementById("passwort");
  var bereit = document.getElementById("bereit");
  var laden = document.getElementById("laden");
  var balken = document.getElementById("fortschritt");
  var meldung = document.getElementById("meldung");
  var fertig = document.getElementById("fertig");
  var speichern = document.getElementById("speichern");
  if (!form || typeof age === "undefined") return;
  form.hidden = false;
  var passwort = "";

  function sage(t) { meldung.textContent = t; }
  // Eigene Meldungen werden angezeigt, fremde Fehlertexte nie.
  function Meldung(t) { var e = new Error(t); e.eigen = true; return e; }

  function stromAus(bytes) {
    return new ReadableStream({ start: function (c) { c.enqueue(bytes); c.close(); } });
  }

  form.addEventListener("submit", async function (e) {
    e.preventDefault();
    var knopf = form.querySelector("button");
    knopf.disabled = true;
    sage("Passwort wird geprüft …");
    try {
      var r = await fetch("/kopf", { cache: "no-store" });
      if (!r.ok) throw new Error("netz");
      var kopf = new Uint8Array(await r.arrayBuffer());
      var d = new age.Decrypter();
      d.addPassphrase(feld.value);
      try {
        await d.decrypt(stromAus(kopf));
      } catch (err) {
        sage("Das Passwort stimmt nicht.");
        knopf.disabled = false;
        feld.focus();
        return;
      }
      passwort = feld.value;
      form.hidden = true;
      bereit.hidden = false;
      sage("");
    } catch (err) {
      sage("Die Datei ist gerade nicht erreichbar. Bitte später erneut versuchen.");
      knopf.disabled = false;
    }
  });

  // Liest aus einem ReadableStream genau n Bytes oder Teile davon.
  function leser(strom) {
    var reader = strom.getReader();
    var rest = new Uint8Array(0);
    async function mehr() {
      var x = await reader.read();
      if (x.done) throw Meldung("Die Datei ist unvollständig angekommen.");
      return x.value;
    }
    return {
      genau: async function (n) {
        while (rest.length < n) {
          var v = await mehr();
          var neu = new Uint8Array(rest.length + v.length);
          neu.set(rest); neu.set(v, rest.length);
          rest = neu;
        }
        var out = rest.slice(0, n);
        rest = rest.slice(n);
        return out;
      },
      teile: async function (n, nimm) {
        while (n > 0) {
          var v = rest.length ? rest : await mehr();
          rest = new Uint8Array(0);
          if (v.length > n) { rest = v.slice(n); v = v.subarray(0, n); }
          nimm(v);
          n -= v.length;
        }
      },
      ende: function () { reader.cancel().catch(function () {}); }
    };
  }

  function text(b) { return new TextDecoder().decode(b); }
  function oktal(b) { var t = text(b).replace(/\0.*$/, "").trim(); return t ? parseInt(t, 8) : 0; }
  function block(n) { return Math.ceil(n / 512) * 512; }

  // PAX-Einträge „LÄNGE schlüssel=wert\n“.
  function pax(b) {
    var out = {}, i = 0;
    while (i < b.length) {
      var leer = b.indexOf(32, i);
      if (leer < 0) break;
      var laenge = parseInt(text(b.subarray(i, leer)), 10);
      if (!(laenge > 0)) break;
      var eintrag = text(b.subarray(leer + 1, i + laenge - 1));
      var gl = eintrag.indexOf("=");
      if (gl > 0) out[eintrag.slice(0, gl)] = eintrag.slice(gl + 1);
      i += laenge;
    }
    return out;
  }

  // Nur der letzte Pfadteil, ohne Steuerzeichen.
  function sichererName(n) {
    n = (n || "").split(/[\\/]/).pop().replace(/[\u0000-\u001f\u007f]/g, "").trim();
    return n && n !== "." && n !== ".." ? n.slice(0, 200) : "datei";
  }

  laden.addEventListener("click", async function () {
    laden.disabled = true;
    balken.hidden = false;
    sage("Herunterladen und entschlüsseln …");
    var lese;
    try {
      var r = await fetch("/datei.age", { cache: "no-store" });
      if (r.status === 503) throw Meldung("Gerade läuft ein anderer Download dieser Datei. Bitte später erneut versuchen.");
      if (!r.ok) throw Meldung("Die Datei ist nicht mehr verfügbar.");
      var gesamt = parseInt(r.headers.get("Content-Length") || "0", 10);
      var gelesen = 0;
      var zaehler = new TransformStream({
        transform: function (c, ctl) {
          gelesen += c.length;
          if (gesamt) balken.value = Math.floor(gelesen * 100 / gesamt);
          ctl.enqueue(c);
        }
      });
      var d = new age.Decrypter();
      d.addPassphrase(passwort);
      var klar = await d.decrypt(r.body.pipeThrough(zaehler));
      lese = leser(klar);
      var name = "", typ = "application/octet-stream", paxGroesse = -1;
      for (;;) {
        var kopf = await lese.genau(512);
        var art = String.fromCharCode(kopf[156]);
        var groesse = oktal(kopf.subarray(124, 136));
        if (art === "x") {
          var p = pax(await lese.genau(block(groesse)).then(function (b) { return b.subarray(0, groesse); }));
          if (p.path) name = p.path;
          // Ab 8 GiB steht die Größe nur hier; das Feld im Kopf ist zu klein.
          if (/^[0-9]{1,15}$/.test(p.size || "")) paxGroesse = parseInt(p.size, 10);
          const t = p[Object.keys(p).find((k) => k.endsWith(".typ"))];
          if (t && /^[a-z0-9.+-]+\/[a-z0-9.+-]+$/i.test(t)) typ = t;
          continue;
        }
        if (art !== "0" && art !== "\0") throw Meldung("Die entschlüsselte Datei hat einen unerwarteten Inhalt.");
        if (!name) {
          var praefix = text(kopf.subarray(345, 500)).replace(/\0.*$/, "");
          name = (praefix ? praefix + "/" : "") + text(kopf.subarray(0, 100)).replace(/\0.*$/, "");
        }
        if (paxGroesse >= 0) groesse = paxGroesse;
        // Alle 64 MB zu einem Blob zusammenfassen: Der Browser verwaltet Blobs
        // außerhalb des begrenzten Speichers für Skripte.
        var teile = [], fertigeTeile = [], offen = 0;
        await lese.teile(groesse, function (v) {
          teile.push(v.slice());
          offen += v.length;
          if (offen >= 64 << 20) { fertigeTeile.push(new Blob(teile)); teile = []; offen = 0; }
        });
        lese.ende();
        var blob = new Blob(fertigeTeile.concat(teile), { type: typ });
        speichern.href = URL.createObjectURL(blob);
        speichern.download = sichererName(name);
        speichern.textContent = sichererName(name) + " speichern";
        fertig.hidden = false;
        bereit.hidden = true;
        sage("Fertig entschlüsselt.");
        speichern.click();
        return;
      }
    } catch (err) {
      if (lese) lese.ende();
      sage(err && err.eigen ? err.message : "Entschlüsseln fehlgeschlagen. Die Datei ist unvollständig angekommen, oder der Arbeitsspeicher reicht nicht. Dann hilft der Weg mit dem Programm age (siehe unten).");
      laden.disabled = false;
    }
  });
})();
