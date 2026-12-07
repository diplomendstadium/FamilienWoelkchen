// FamilienWölkchen – Schlüsselerzeugung im Browser (SPEC.md 12.1).
// Der private WireGuard-Schlüssel entsteht mit WebCrypto (X25519) nur in
// diesem Browser; an den Server geht allein der öffentliche Schlüssel. Die
// fertige Konfiguration, der QR-Code und die Datei entstehen hier und werden
// nirgends gespeichert. Lizenz wie FamilienWölkchen (GPL-3.0-or-later).
"use strict";
(function () {
  var form = document.getElementById("neu-form");
  if (!form || !window.crypto || !crypto.subtle) return;
  var radio = document.getElementById("verfahren-browser");
  var hinweis = document.getElementById("browser-hinweis");

  function b64(bytes) {
    var s = "";
    for (var i = 0; i < bytes.length; i++) s += String.fromCharCode(bytes[i]);
    return btoa(s);
  }

  // X25519 im Browser: öffentlicher Schlüssel roh, privater aus PKCS#8
  // (die letzten 32 Bytes sind der Skalar, RFC 8410).
  function schluesselpaar() {
    return crypto.subtle.generateKey({ name: "X25519" }, true, ["deriveBits"]).then(function (k) {
      return Promise.all([crypto.subtle.exportKey("raw", k.publicKey), crypto.subtle.exportKey("pkcs8", k.privateKey)]);
    }).then(function (x) {
      var pub = new Uint8Array(x[0]), pk = new Uint8Array(x[1]);
      if (pub.length !== 32 || pk.length < 32) throw new Error("unerwartetes Schlüsselformat");
      return { pub: b64(pub), priv: b64(pk.slice(pk.length - 32)) };
    });
  }

  // Unterstützung prüfen, ohne einen Schlüssel aufzubewahren.
  schluesselpaar().then(function () {
    radio.disabled = false;
    if (!document.querySelector('input[name="verfahren"][value="eigen"]:checked')) radio.checked = true;
    hinweis.textContent = "– der private Schlüssel verlässt diesen Browser nie";
  }, function () {
    hinweis.textContent = "– dieser Browser kann keine WireGuard-Schlüssel erzeugen; bitte ein anderes Verfahren wählen";
  });

  function fehler(text) {
    var p = document.getElementById("js-fehler");
    if (!p) {
      p = document.createElement("p");
      p.id = "js-fehler";
      p.className = "meldung fehler";
      p.setAttribute("role", "alert");
      form.parentNode.insertBefore(p, form);
    }
    p.textContent = text;
  }

  form.addEventListener("submit", function (ev) {
    if (!radio.checked) return; // Server oder eigener Schlüssel: normales Formular
    ev.preventDefault();
    var knopf = form.querySelector('button[type="submit"]');
    knopf.disabled = true;
    var priv = null;
    schluesselpaar().then(function (p) {
      priv = p.priv;
      var daten = new URLSearchParams(new FormData(form));
      daten.set("public_key", p.pub);
      daten.set("antwort", "json");
      return fetch("/geraete/neu", {
        method: "POST", body: daten, credentials: "same-origin",
        headers: { "Content-Type": "application/x-www-form-urlencoded" }
      });
    }).then(function (r) {
      if (!r.ok) throw new Error("Status " + r.status);
      return r.json();
    }).then(function (j) {
      if (!j.ok) {
        fehler(j.fehler || "Das Gerät konnte nicht angelegt werden.");
        knopf.disabled = false;
        return;
      }
      var text = j.konfig.replace(j.platzhalter, priv);
      priv = null;
      document.getElementById("neu-bereich").hidden = true;
      document.getElementById("ergebnis").hidden = false;
      document.getElementById("konfig-text").textContent = text;
      FWQR.zeichne(document.getElementById("qr-bild"), text, 300);
      var a = document.getElementById("download");
      a.href = URL.createObjectURL(new Blob([text], { type: "application/octet-stream" }));
      a.download = j.dateiname;
      document.getElementById("zum-geraet").href = "/geraete/" + encodeURIComponent(j.id);
      document.getElementById("tor-hinweis").hidden = !j.tor || j.tor_offen;
      document.getElementById("tor-offen").hidden = !j.tor_offen;
      document.getElementById("anbieter-hinweis").hidden = !j.anbieter || j.anbieter_offen;
      document.getElementById("anbieter-offen").hidden = !j.anbieter_offen;
      var alt = document.getElementById("js-fehler");
      if (alt) alt.remove();
    }).catch(function () {
      priv = null;
      fehler("Die Anfrage ist fehlgeschlagen. Bitte die Seite neu laden; ist die Sitzung abgelaufen, erneut anmelden.");
      knopf.disabled = false;
    });
  });
})();
