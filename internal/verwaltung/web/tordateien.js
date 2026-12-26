// FamilienWölkchen – neue Tor-Freigabe (SPEC.md 10.6). Packt die gewählte
// Datei in ein tar-Archiv (Name und Typ stehen im Archiv), verschlüsselt es
// im Browser mit dem Passwort (age, scrypt) und lädt das Chiffrat in Teilen
// hoch. Passwort, Dateiname und Inhalt verlassen den Browser nie im Klartext.
"use strict";
var FWTar = (function () {
  function utf8(s) { return new TextEncoder().encode(s); }
  function block(n) { return Math.ceil(n / 512) * 512; }

  // PAX-Satz „LÄNGE schlüssel=wert\n“; die Länge zählt sich selbst mit.
  function paxSatz(k, v) {
    var n = utf8(" " + k + "=" + v + "\n").length;
    var l = n + 1;
    while (String(l).length + n !== l) l = String(l).length + n;
    return utf8(l + " " + k + "=" + v + "\n");
  }

  // Passt ein Wert nicht in das Feld (Dateien ab 8 GiB), steht dort 0; dann
  // gilt der PAX-Satz „size“.
  function oktal(feld, wert, laenge) {
    var t = wert.toString(8);
    if (t.length > laenge - 1) t = "0";
    while (t.length < laenge - 1) t = "0" + t;
    return t + "\0";
  }

  function schreib(b, ab, s) { for (var i = 0; i < s.length; i++) b[ab + i] = s.charCodeAt(i) & 0xff; }

  // ustar-Kopf; name ist ASCII.
  function kopf(name, groesse, art, mtime) {
    var b = new Uint8Array(512);
    schreib(b, 0, name.slice(0, 99));
    schreib(b, 100, oktal("mode", 0o644, 8));
    schreib(b, 108, oktal("uid", 0, 8));
    schreib(b, 116, oktal("gid", 0, 8));
    schreib(b, 124, oktal("size", groesse, 12));
    schreib(b, 136, oktal("mtime", mtime, 12));
    schreib(b, 148, "        ");
    schreib(b, 156, art);
    schreib(b, 257, "ustar\u000000");
    var summe = 0;
    for (var i = 0; i < 512; i++) summe += b[i];
    var t = summe.toString(8);
    while (t.length < 6) t = "0" + t;
    schreib(b, 148, t + "\0 ");
    return b;
  }

  // ASCII-Ersatzname für Programme ohne PAX.
  function ascii(name) {
    var n = name.replace(/[^A-Za-z0-9._-]+/g, "_").replace(/^[._]+/, "");
    return n.slice(-99) || "datei";
  }

  // Liefert Klartextgröße und Strom des Archivs mit genau einer Datei.
  function archiv(datei) {
    var mtime = Math.floor((datei.lastModified || Date.now()) / 1000);
    var typ = /^[a-z0-9.+-]+\/[a-z0-9.+-]+$/i.test(datei.type || "") ? datei.type : "application/octet-stream";
    var paxDaten = new Uint8Array(0);
    var saetze = [paxSatz("path", datei.name), paxSatz("size", String(datei.size)), paxSatz("FAMILIENWOELKCHEN.typ", typ)];
    saetze.forEach(function (s) {
      var neu = new Uint8Array(paxDaten.length + s.length);
      neu.set(paxDaten); neu.set(s, paxDaten.length);
      paxDaten = neu;
    });
    var paxBlock = new Uint8Array(block(paxDaten.length));
    paxBlock.set(paxDaten);
    var vorne = [kopf("PaxHeader/" + ascii(datei.name).slice(0, 80), paxDaten.length, "x", mtime), paxBlock,
      kopf(ascii(datei.name), datei.size, "0", mtime)];
    var hinten = new Uint8Array(block(datei.size) - datei.size + 1024);
    var groesse = 512 + paxBlock.length + 512 + block(datei.size) + 1024;
    var leser = null, phase = 0;
    var strom = new ReadableStream({
      pull: async function (ctl) {
        if (phase === 0) { vorne.forEach(function (b) { ctl.enqueue(b); }); phase = 1; leser = datei.stream().getReader(); return; }
        if (phase === 1) {
          var x = await leser.read();
          if (!x.done) { ctl.enqueue(x.value); return; }
          phase = 2;
        }
        ctl.enqueue(hinten);
        ctl.close();
      },
      cancel: function () { if (leser) leser.cancel(); }
    });
    return { groesse: groesse, strom: strom };
  }

  // Vorschlag aus fünf zufälligen Wörtern (gleichverteilt).
  function vorschlag(woerter) {
    var out = [];
    var grenze = Math.floor(0x100000000 / woerter.length) * woerter.length;
    var z = new Uint32Array(1);
    while (out.length < 5) {
      crypto.getRandomValues(z);
      if (z[0] < grenze) out.push(woerter[z[0] % woerter.length]);
    }
    return out.join("-");
  }

  return { archiv: archiv, vorschlag: vorschlag, paxSatz: paxSatz };
})();

(function () {
  if (typeof document === "undefined") return;
  var form = document.getElementById("neu");
  if (!form || typeof age === "undefined") return;
  var csrf = form.querySelector("input[name=csrf]").value;
  var feldDatei = document.getElementById("datei");
  var feldVorschlag = document.getElementById("vorschlag");
  var feldEigen = document.getElementById("eigen");
  var wahlEigen = document.getElementById("wahl-eigen");
  var knopfNeu = document.getElementById("anderer");
  var meldung = document.getElementById("meldung");
  var balken = document.getElementById("fortschritt");
  var weiterKnopf = document.getElementById("weiter");
  var ergebnis = document.getElementById("ergebnis");
  var maxDatei = parseInt(form.dataset.maxDatei, 10);
  var maxTeil = parseInt(form.dataset.maxTeil, 10);
  var woerter = [];
  document.getElementById("ohne-js").hidden = true;
  form.hidden = false;

  function sage(t) { meldung.textContent = t; }
  function Meldung(t) { var e = new Error(t); e.eigen = true; return e; }

  fetch("/woerter.txt", { credentials: "same-origin", cache: "no-store" }).then(function (r) {
    if (!r.ok) throw new Error("netz");
    return r.text();
  }).then(function (t) {
    woerter = t.split("\n").map(function (w) { return w.trim(); }).filter(Boolean);
    feldVorschlag.value = FWTar.vorschlag(woerter);
  }).catch(function () { sage("Der Passwortvorschlag ließ sich nicht laden; bitte ein eigenes Passwort wählen."); });

  knopfNeu.addEventListener("click", function () { if (woerter.length) feldVorschlag.value = FWTar.vorschlag(woerter); });
  wahlEigen.addEventListener("change", function () { feldEigen.disabled = !wahlEigen.checked; feldVorschlag.disabled = wahlEigen.checked; });

  async function antwort(r) {
    // Der Dienst startet gerade neu, etwa bei einem Update: wie ein Netzfehler.
    if (r.status >= 502 && r.status <= 504) throw new Error("netz");
    var d = null;
    try { d = await r.json(); } catch (e) { /* kein JSON */ }
    if (r.status === 401 || r.status === 403 || r.type === "opaqueredirect") {
      var e = Meldung("Die Sitzung ist abgelaufen. Bitte neu anmelden.");
      e.abgemeldet = true;
      throw e;
    }
    if (!r.ok || !d || !d.ok) throw Meldung((d && d.meldung) || "Der Server hat die Anfrage abgelehnt.");
    return d.daten;
  }

  function formular(werte) {
    var p = new URLSearchParams();
    p.set("csrf", csrf);
    Object.keys(werte).forEach(function (k) { p.set(k, werte[k]); });
    return { method: "POST", credentials: "same-origin", redirect: "manual", body: p.toString(),
      headers: { "Content-Type": "application/x-www-form-urlencoded" } };
  }

  form.addEventListener("submit", async function (e) {
    e.preventDefault();
    var datei = feldDatei.files[0];
    var passwort = wahlEigen.checked ? feldEigen.value : feldVorschlag.value;
    if (!datei) return sage("Bitte eine Datei wählen.");
    if (datei.size > maxDatei) return sage("Die Datei ist zu groß: Gerade passen Dateien bis " + form.dataset.maxText + ". Mehr Platz schaffen laufende Freigaben beenden oder den Speicher im Adminbereich unter „Tor-Freigaben“ vergrößern.");
    if ([...passwort].length < 12) return sage("Das Passwort braucht mindestens 12 Zeichen.");
    var knopf = form.querySelector("button[type=submit]");
    knopf.disabled = true;
    var id = "";
    try {
      sage("Verschlüsseln vorbereiten …");
      var a = FWTar.archiv(datei);
      var enc = new age.Encrypter();
      enc.setPassphrase(passwort);
      var chiffrat = await enc.encrypt(a.strom);
      var groesse = chiffrat.size(a.groesse);
      var neu = await antwort(await fetch("/freigaben/neu", formular({
        tage: form.tage.value, grenze: form.grenze.value, notiz: form.notiz.value, groesse: String(groesse)
      })));
      id = neu.id;
      balken.hidden = false;
      sage("Verschlüsseln und hochladen …");
      var reader = chiffrat.getReader();
      var puffer = new Uint8Array(maxTeil), fuell = 0, ab = 0, ende = false;
      while (!ende) {
        var x = await reader.read();
        if (x.done) ende = true;
        var v = x.value || new Uint8Array(0);
        while (v.length) {
          var n = Math.min(v.length, maxTeil - fuell);
          puffer.set(v.subarray(0, n), fuell);
          fuell += n;
          v = v.subarray(n);
          if (fuell === maxTeil) { ab = await senden(id, ab, puffer.subarray(0, fuell)); fuell = 0; }
        }
        if (ende && fuell) { ab = await senden(id, ab, puffer.subarray(0, fuell)); fuell = 0; }
        balken.value = Math.floor(ab * 100 / groesse);
      }
      sage("Onion-Dienst anlegen …");
      var f;
      for (var versuch = 0; ; versuch++) {
        try {
          f = await antwort(await fetch("/freigaben/" + id + "/fertig", formular({})));
          break;
        } catch (err) {
          if (err.abgemeldet) { await neuAnmelden(); continue; }
          if (err.eigen || versuch >= 5) throw err;
          await new Promise(function (ok) { setTimeout(ok, 5000); });
        }
      }
      zeigen(f, passwort);
    } catch (err) {
      if (id) fetch("/freigaben/" + id + "/beenden", formular({})).catch(function () {});
      sage(err && err.eigen ? err.message : "Verschlüsseln oder Hochladen ist fehlgeschlagen. Bitte erneut versuchen.");
      knopf.disabled = false;
      balken.hidden = true;
    }
  });

  // Die Sitzung endet spätestens nach acht Stunden; ein großer Upload über eine
  // langsame Leitung dauert länger. Nach einer neuen Anmeldung in einem anderen
  // Tab geht er an derselben Stelle weiter.
  function neuAnmelden() {
    return new Promise(function (weiter) {
      weiterKnopf.hidden = false;
      sage("Die Sitzung ist abgelaufen. Melde dich in einem neuen Tab wieder an und wähle dann hier „Upload fortsetzen“ (innerhalb einer Stunde).");
      weiterKnopf.onclick = async function () {
        var m = null;
        try {
          var r = await fetch("/neu", { credentials: "same-origin", redirect: "manual", cache: "no-store" });
          if (r.ok) m = /name="csrf" value="([^"]+)"/.exec(await r.text());
        } catch (e) { /* unten */ }
        if (!m) return sage("Noch nicht angemeldet. Bitte erst in einem neuen Tab anmelden, dann „Upload fortsetzen“ wählen.");
        csrf = m[1];
        weiterKnopf.hidden = true;
        sage("Verschlüsseln und hochladen …");
        weiter();
      };
    });
  }

  // Ein Teil; nach einem Netzfehler etwa zehn Minuten lang Wiederholungen ab
  // demselben Versatz.
  async function senden(id, ab, teil) {
    for (var versuch = 0; ; versuch++) {
      try {
        var r = await fetch("/freigaben/" + id + "/teil?ab=" + ab, { method: "POST", credentials: "same-origin", redirect: "manual",
          body: teil, headers: { "Content-Type": "application/octet-stream", "X-FW-CSRF": csrf } });
        var d = await antwort(r);
        if (d.hochgeladen !== ab + teil.length) throw Meldung("Der Upload ist durcheinandergeraten; bitte neu beginnen.");
        return d.hochgeladen;
      } catch (err) {
        if (err.abgemeldet) { await neuAnmelden(); versuch = -1; continue; }
        if (err.eigen || versuch >= 22) throw err;
        await new Promise(function (ok) { setTimeout(ok, Math.min(2000 * (versuch + 1), 30000)); });
      }
    }
  }

  function zeigen(f, passwort) {
    form.hidden = true;
    sage("");
    ergebnis.hidden = false;
    document.getElementById("link").value = "http://" + f.onion + ".onion/";
    document.getElementById("passwort").value = passwort;
    feldVorschlag.value = "";
    feldEigen.value = "";
  }

  Array.prototype.forEach.call(document.querySelectorAll("button[data-kopieren]"), function (b) {
    b.addEventListener("click", function () {
      var feld = document.getElementById(b.dataset.kopieren);
      feld.select();
      if (navigator.clipboard) navigator.clipboard.writeText(feld.value).catch(function () {});
    });
  });
})();

if (typeof module !== "undefined") module.exports = FWTar;
