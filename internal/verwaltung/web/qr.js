// FamilienWölkchen – QR-Code-Erzeugung im Browser (ISO/IEC 18004).
// Eigene, abhängigkeitsfreie Umsetzung: Bytemodus, Fehlerkorrektur M,
// Versionen 1 bis 40, Maske nach dem Strafpunktverfahren der Norm.
// Lizenz wie FamilienWölkchen (GPL-3.0-or-later).
"use strict";
(function (global) {
  // Fehlerkorrektur-Codewörter je Block und Zahl der Blöcke, Stufe M.
  var ECC_M = [-1, 10, 16, 26, 18, 24, 16, 18, 22, 22, 26, 30, 22, 22, 24, 24, 28, 28, 26, 26, 26,
    26, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28];
  var BLOECKE_M = [-1, 1, 1, 1, 2, 2, 4, 4, 4, 5, 5, 5, 8, 9, 9, 10, 10, 11, 13, 14, 16,
    17, 17, 18, 20, 21, 23, 25, 26, 28, 29, 31, 33, 35, 37, 38, 40, 43, 45, 47, 49];
  var FORMAT_M = 0; // Formatbits der Stufe M

  function rohModule(v) {
    var r = (16 * v + 128) * v + 64;
    if (v >= 2) {
      var n = Math.floor(v / 7) + 2;
      r -= (25 * n - 10) * n - 55;
      if (v >= 7) r -= 36;
    }
    return r;
  }
  function datenCodewoerter(v) {
    return Math.floor(rohModule(v) / 8) - ECC_M[v] * BLOECKE_M[v];
  }

  function gfMul(x, y) {
    var z = 0;
    for (var i = 7; i >= 0; i--) {
      z = (z << 1) ^ ((z >>> 7) * 0x11d);
      z ^= ((y >>> i) & 1) * x;
    }
    return z & 0xff;
  }
  function rsTeiler(grad) {
    var r = [];
    for (var i = 0; i < grad - 1; i++) r.push(0);
    r.push(1);
    var wurzel = 1;
    for (i = 0; i < grad; i++) {
      for (var j = 0; j < r.length; j++) {
        r[j] = gfMul(r[j], wurzel);
        if (j + 1 < r.length) r[j] ^= r[j + 1];
      }
      wurzel = gfMul(wurzel, 0x02);
    }
    return r;
  }
  function rsRest(daten, teiler) {
    var r = teiler.map(function () { return 0; });
    daten.forEach(function (b) {
      var f = b ^ r.shift();
      r.push(0);
      teiler.forEach(function (c, i) { r[i] ^= gfMul(c, f); });
    });
    return r;
  }

  function ausrichtung(v) {
    if (v === 1) return [];
    var n = Math.floor(v / 7) + 2;
    var groesse = v * 4 + 17;
    var schritt = Math.floor((v * 8 + n * 3 + 5) / (n * 4 - 4)) * 2;
    var r = [6];
    for (var pos = groesse - 7; r.length < n; pos -= schritt) r.splice(1, 0, pos);
    return r;
  }

  function maskiert(m, x, y) {
    switch (m) {
      case 0: return (x + y) % 2 === 0;
      case 1: return y % 2 === 0;
      case 2: return x % 3 === 0;
      case 3: return (x + y) % 3 === 0;
      case 4: return (Math.floor(x / 3) + Math.floor(y / 2)) % 2 === 0;
      case 5: return (x * y) % 2 + (x * y) % 3 === 0;
      case 6: return ((x * y) % 2 + (x * y) % 3) % 2 === 0;
      default: return ((x + y) % 2 + (x * y) % 3) % 2 === 0;
    }
  }

  // Strafpunkte (Norm, Abschnitt 7.8.3): Läufe, 2x2-Blöcke, Suchmuster-
  // ähnliche Folgen und Ungleichgewicht von hell und dunkel.
  function strafe(mod) {
    var n = mod.length, s = 0, dunkel = 0, x, y;
    function lauf(get) {
      for (var a = 0; a < n; a++) {
        var farbe = get(a, 0), len = 1;
        for (var b = 1; b < n; b++) {
          var c = get(a, b);
          if (c === farbe) {
            len++;
          } else {
            if (len >= 5) s += len - 2;
            farbe = c;
            len = 1;
          }
        }
        if (len >= 5) s += len - 2;
        // 1:1:3:1:1 mit vier hellen Modulen davor oder danach (außerhalb hell).
        for (b = -4; b < n; b++) {
          var muster = [1, 0, 1, 1, 1, 0, 1];
          var ok = true;
          for (var k = 0; k < 7 && ok; k++) {
            var p = b + 4 + k;
            ok = p < n && (get(a, p) ? 1 : 0) === muster[k];
          }
          if (!ok) continue;
          var vor = true, nach = true;
          for (k = 0; k < 4; k++) {
            var q1 = b + k, q2 = b + 11 + k;
            if (q1 >= 0 && q1 < n && get(a, q1)) vor = false;
            if (q2 < n && get(a, q2)) nach = false;
          }
          if (vor) s += 40;
          if (nach) s += 40;
        }
      }
    }
    lauf(function (a, b) { return mod[a][b]; });
    lauf(function (a, b) { return mod[b][a]; });
    for (y = 0; y < n - 1; y++) {
      for (x = 0; x < n - 1; x++) {
        var c = mod[y][x];
        if (c === mod[y][x + 1] && c === mod[y + 1][x] && c === mod[y + 1][x + 1]) s += 3;
      }
    }
    for (y = 0; y < n; y++) for (x = 0; x < n; x++) if (mod[y][x]) dunkel++;
    var k10 = Math.floor(Math.abs(dunkel * 20 - n * n * 10) / (n * n));
    return s + k10 * 10;
  }

  // matrix liefert die Module als Zeilen boolescher Werte (true = dunkel).
  // maske: 0–7 erzwingt eine Maske (nur für Tests), sonst Auswahl nach Norm.
  function matrix(bytes, maske) {
    var v;
    for (v = 1; v <= 40; v++) {
      var ccBits = v <= 9 ? 8 : 16;
      if (4 + ccBits + 8 * bytes.length <= datenCodewoerter(v) * 8) break;
    }
    if (v > 40) throw new Error("Daten zu lang für einen QR-Code");
    var bits = [];
    function anh(wert, len) { for (var i = len - 1; i >= 0; i--) bits.push((wert >>> i) & 1); }
    anh(4, 4);
    anh(bytes.length, v <= 9 ? 8 : 16);
    bytes.forEach(function (b) { anh(b, 8); });
    var kap = datenCodewoerter(v) * 8;
    anh(0, Math.min(4, kap - bits.length));
    anh(0, (8 - bits.length % 8) % 8);
    for (var pad = 0xec; bits.length < kap; pad ^= 0xec ^ 0x11) anh(pad, 8);
    var daten = [];
    for (var i = 0; i < bits.length; i += 8) {
      var w = 0;
      for (var j = 0; j < 8; j++) w = (w << 1) | bits[i + j];
      daten.push(w);
    }
    // Blöcke mit Fehlerkorrektur und Verschränkung.
    var nBl = BLOECKE_M[v], eccLen = ECC_M[v], roh = Math.floor(rohModule(v) / 8);
    var kurz = nBl - roh % nBl, kurzLen = Math.floor(roh / nBl);
    var teiler = rsTeiler(eccLen), bl = [], k = 0;
    for (i = 0; i < nBl; i++) {
      var d = daten.slice(k, k + kurzLen - eccLen + (i < kurz ? 0 : 1));
      k += d.length;
      var e = rsRest(d, teiler);
      if (i < kurz) d.push(0);
      bl.push(d.concat(e));
    }
    var cw = [];
    for (i = 0; i < bl[0].length; i++) {
      for (j = 0; j < bl.length; j++) {
        if (i !== kurzLen - eccLen || j >= kurz) cw.push(bl[j][i]);
      }
    }

    var n = v * 4 + 17, mod = [], fn = [];
    for (i = 0; i < n; i++) {
      mod.push(new Array(n).fill(false));
      fn.push(new Array(n).fill(false));
    }
    function setze(x, y, dk) { mod[y][x] = dk; fn[y][x] = true; }
    for (i = 0; i < n; i++) { setze(6, i, i % 2 === 0); setze(i, 6, i % 2 === 0); }
    [[3, 3], [n - 4, 3], [3, n - 4]].forEach(function (p) {
      for (var dy = -4; dy <= 4; dy++) {
        for (var dx = -4; dx <= 4; dx++) {
          var xx = p[0] + dx, yy = p[1] + dy, dist = Math.max(Math.abs(dx), Math.abs(dy));
          if (xx >= 0 && xx < n && yy >= 0 && yy < n) setze(xx, yy, dist !== 2 && dist !== 4);
        }
      }
    });
    var ap = ausrichtung(v), last = ap.length - 1;
    ap.forEach(function (ax, ia) {
      ap.forEach(function (ay, ib) {
        if ((ia === 0 && ib === 0) || (ia === 0 && ib === last) || (ia === last && ib === 0)) return;
        for (var dy = -2; dy <= 2; dy++) {
          for (var dx = -2; dx <= 2; dx++) setze(ax + dx, ay + dy, Math.max(Math.abs(dx), Math.abs(dy)) !== 1);
        }
      });
    });
    function format(m) {
      var dat = (FORMAT_M << 3) | m, rest = dat;
      for (var t = 0; t < 10; t++) rest = (rest << 1) ^ ((rest >>> 9) * 0x537);
      var f = ((dat << 10) | rest) ^ 0x5412;
      function bit(t) { return ((f >>> t) & 1) !== 0; }
      for (t = 0; t <= 5; t++) setze(8, t, bit(t));
      setze(8, 7, bit(6));
      setze(8, 8, bit(7));
      setze(7, 8, bit(8));
      for (t = 9; t < 15; t++) setze(14 - t, 8, bit(t));
      for (t = 0; t < 8; t++) setze(n - 1 - t, 8, bit(t));
      for (t = 8; t < 15; t++) setze(8, n - 15 + t, bit(t));
      setze(8, n - 8, true);
    }
    format(0); // reserviert die Formatbereiche vor dem Platzieren der Daten
    if (v >= 7) {
      var rest = v;
      for (i = 0; i < 12; i++) rest = (rest << 1) ^ ((rest >>> 11) * 0x1f25);
      var vb = (v << 12) | rest;
      for (i = 0; i < 18; i++) {
        var b = ((vb >>> i) & 1) !== 0, a = n - 11 + i % 3, c = Math.floor(i / 3);
        setze(a, c, b);
        setze(c, a, b);
      }
    }
    // Datenbits im Zickzack von rechts unten.
    i = 0;
    for (var rechts = n - 1; rechts >= 1; rechts -= 2) {
      if (rechts === 6) rechts = 5;
      for (var vert = 0; vert < n; vert++) {
        for (j = 0; j < 2; j++) {
          var x = rechts - j, hoch = ((rechts + 1) & 2) === 0, y = hoch ? n - 1 - vert : vert;
          if (!fn[y][x] && i < cw.length * 8) {
            mod[y][x] = ((cw[i >>> 3] >>> (7 - (i & 7))) & 1) !== 0;
            i++;
          }
        }
      }
    }
    function anwenden(m) {
      for (var yy = 0; yy < n; yy++) {
        for (var xx = 0; xx < n; xx++) if (!fn[yy][xx] && maskiert(m, xx, yy)) mod[yy][xx] = !mod[yy][xx];
      }
    }
    var wahl = maske;
    if (wahl === undefined) {
      var beste = Infinity;
      for (var m = 0; m < 8; m++) {
        anwenden(m);
        format(m);
        var p = strafe(mod);
        if (p < beste) { beste = p; wahl = m; }
        anwenden(m);
      }
    }
    anwenden(wahl);
    format(wahl);
    return mod;
  }

  function utf8(text) {
    return Array.from(new TextEncoder().encode(text));
  }

  // zeichne malt den Code mit vier Modulen Ruhezone in ein Canvas.
  function zeichne(canvas, text, groesse) {
    var mod = matrix(utf8(text));
    var n = mod.length + 8, s = Math.max(2, Math.floor(groesse / n));
    canvas.width = canvas.height = n * s;
    var g = canvas.getContext("2d");
    g.fillStyle = "#fff";
    g.fillRect(0, 0, n * s, n * s);
    g.fillStyle = "#000";
    for (var y = 0; y < mod.length; y++) {
      for (var x = 0; x < mod.length; x++) if (mod[y][x]) g.fillRect((x + 4) * s, (y + 4) * s, s, s);
    }
  }

  global.FWQR = { matrix: matrix, utf8: utf8, zeichne: zeichne };
})(typeof window !== "undefined" ? window : globalThis);
