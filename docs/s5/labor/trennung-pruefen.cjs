// Laborwerkzeug (kein Produktcode): prüft, dass eine bestehende Editorverbindung nach
// Sperren oder Löschen eines Pads nichts mehr erhält, auch wenn der Client die
// Trennungsnachricht des Servers ignoriert (Befund in docs/s8/plan.md, Plugin 0.2.1).
// Gegen ein lokal gestartetes Etherpad aus dem Bündel; SCHLUESSEL ist der interne
// Schlüssel aus settings.json (ep_familienwoelkchen.schluessel), AKTION sperren|loeschen.
// Aufruf: node trennung-pruefen.cjs SRC_DIR URL PAD SCHLUESSEL AKTION
const {createRequire} = require('module');
const [srcDir, url, pad, schluessel, aktion] = process.argv.slice(2);
const r = createRequire(srcDir + '/package.json');
const {io} = r('socket.io-client');
const jar = [];
const merke = (res) => { for (const c of res.headers.getSetCookie()) jar.push(c.split(';')[0]); };
const intern = (pfad, body) => fetch(`${url}/fw-intern/${pfad}`, {method: body ? 'POST' : 'GET',
  headers: {'x-fw-schluessel': schluessel, 'content-type': 'application/json'}, body: body && JSON.stringify(body)}).then((x) => x.json());
(async () => {
  merke(await fetch(`${url}/p/${pad}`));
  const tr = await fetch(`${url}/pad-socket-token`, {headers: {cookie: jar.join('; ')}});
  const {token} = await tr.json();
  const s = io(url + '/', {path: '/socket.io', transports: ['websocket'], extraHeaders: {cookie: jar.join('; ')},
    auth: {padSocketToken: token}, query: {padId: pad}, reconnection: false});
  const log = (...a) => console.log(new Date().toISOString().slice(17, 23), ...a);
  let phase = 'start';
  s.on('disconnect', (g) => log('Socket getrennt:', g));
  s.on('message', async (m) => {
    if (m.type === 'CLIENT_VARS') {
      log('verbunden, Pad-Text:', JSON.stringify(m.data.collab_client_vars.initialAttributedText.text));
      log(aktion, '->', JSON.stringify(await intern(aktion, {name: pad})));
      phase = 'gesperrt';
      setTimeout(() => {
        log('sende CHANGESET_REQ trotz Trennung');
        s.emit('message', {component: 'pad', type: 'CHANGESET_REQ', data: {granularity: 1, start: 0, requestID: 'x'}});
      }, 800);
      setTimeout(async () => { log('Pad danach:', JSON.stringify(await intern(`pad?name=${pad}`))); s.close(); process.exit(0); }, 2500);
    } else if (m.disconnect) {
      log('Server sagt disconnect:', m.disconnect, '(ignoriert)');
    } else if (m.type === 'CHANGESET_REQ') {
      log('VERLAUF ERHALTEN, Revisionen bis', m.data.actualEndNum, 'Text-Änderungen:', JSON.stringify(m.data.forwardsChangesets).slice(0, 80));
    } else if (m.accessStatus) {
      log('accessStatus', m.accessStatus);
    }
  });
  s.on('connect', () => s.emit('message', {component: 'pad', type: 'CLIENT_READY', padId: pad,
    token: 't.' + Math.random().toString(36).slice(2, 22).padEnd(20, 'a'), userInfo: {colorId: null, name: null}}));
  s.on('connect_error', (e) => { console.log('connect_error', e.message); process.exit(1); });
})();
