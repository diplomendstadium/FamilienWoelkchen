/* FamilienWölkchen: Stand eines laufenden Updates ohne Neuladen (SPEC.md 18.4).
 * Fragt alle fünf Sekunden /updates/stand ab. Antwortet der Server nicht,
 * bleibt der letzte Stand stehen und die Seite sagt, seit wann; danach geht
 * es ohne Handgriff weiter. Ist das Update fertig, lädt die Seite einmal neu
 * und zeigt das Ergebnis. Endet die Anmeldung, weil die Verwaltung neu
 * gestartet wurde, bittet sie um eine neue Anmeldung. */
'use strict';
(function () {
  const box = document.getElementById('update-stand');
  if (!box) return;
  const el = (id) => document.getElementById(id);
  let letzteAntwort = new Date();
  el('update-neuladen').textContent = 'Diese Anzeige aktualisiert sich selbst.';

  function uhrzeit(d) {
    return d.toLocaleTimeString('de-DE', {timeZone: 'Europe/Berlin'});
  }

  function weiter() {
    setTimeout(fragen, 5000);
  }

  function pause() {
    const p = el('update-pause');
    p.hidden = false;
    p.textContent = 'Der Server antwortet seit ' + uhrzeit(letzteAntwort) +
      ' Uhr nicht. Während eines Updates ist das zu erwarten; diese Seite wartet und zeigt den Stand, sobald er wieder antwortet.';
    weiter();
  }

  function abgemeldet() {
    const p = el('update-pause');
    p.hidden = false;
    p.textContent = 'Die Verwaltung wurde für das Update neu gestartet; dabei endet jede Anmeldung. ';
    const a = document.createElement('a');
    a.href = '/updates';
    a.textContent = 'Neu anmelden und das Ergebnis ansehen';
    p.appendChild(a);
  }

  async function fragen() {
    let r;
    try {
      r = await fetch('/updates/stand', {credentials: 'same-origin', redirect: 'manual', cache: 'no-store'});
    } catch (e) {
      return pause();
    }
    if (r.status === 401 || r.type === 'opaqueredirect') return abgemeldet();
    let d;
    try {
      if (!r.ok) throw new Error(String(r.status));
      d = await r.json();
    } catch (e) {
      return pause(); // etwa die Wartungsseite von Caddy
    }
    letzteAntwort = new Date();
    el('update-pause').hidden = true;
    if (!d.laeuft) {
      location.reload();
      return;
    }
    el('update-schritt').textContent = d.schritt;
    el('update-prozent').textContent = String(d.prozent);
    el('update-balken').setAttribute('width', String(d.prozent));
    const ohne = el('update-ohne');
    ohne.hidden = !d.ohne_rueckmeldung;
    if (d.ohne_rueckmeldung) ohne.textContent = 'Seit ' + d.ohne_rueckmeldung + ' keine Rückmeldung vom Ausführungsdienst.';
    el('update-unterbrechung').textContent = d.unterbrechung;
    weiter();
  }

  weiter();
})();
