#!/usr/bin/env node
// Automated security tests for the pairing + control-auth slice.
// Implements the REAL client crypto (ECDSA P-256 + HMAC via WebCrypto), then
// exercises the positive path and every required negative path.
//
// Node >=22: globalThis.crypto (WebCrypto) + built-in WebSocket + fetch.

const { launcherFocus } = require('./verify-launcher');
const BASE = 'http://127.0.0.1:8090';
const WS = 'ws://127.0.0.1:8090/ws';
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const enc = (s) => new TextEncoder().encode(s);
const b64u = (buf) => Buffer.from(buf).toString('base64url');
const fromB64u = (s) => new Uint8Array(Buffer.from(s, 'base64url'));

const results = [];
function check(name, cond, detail) {
  results.push(!!cond);
  console.log(`${cond ? 'PASS' : 'FAIL'}  ${name}${detail ? '  — ' + detail : ''}`);
}

async function postJSON(path, body, rawBody) {
  const res = await fetch(BASE + path, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: rawBody !== undefined ? rawBody : JSON.stringify(body || {}),
  });
  let json = null;
  try { json = await res.json(); } catch {}
  return { status: res.status, json };
}

// ---- crypto client --------------------------------------------------------
async function genKey() {
  return crypto.subtle.generateKey({ name: 'ECDSA', namedCurve: 'P-256' }, true, ['sign', 'verify']);
}
async function exportPub(kp) {
  return b64u(new Uint8Array(await crypto.subtle.exportKey('raw', kp.publicKey)));
}
async function sign(kp, msg) {
  const sig = await crypto.subtle.sign({ name: 'ECDSA', hash: 'SHA-256' }, kp.privateKey, enc(msg));
  return b64u(new Uint8Array(sig));
}
async function hmac(secretBytes, msg) {
  const k = await crypto.subtle.importKey('raw', secretBytes, { name: 'HMAC', hash: 'SHA-256' }, false, ['sign']);
  return b64u(new Uint8Array(await crypto.subtle.sign('HMAC', k, enc(msg))));
}

// ---- ws helper (auto-answers ping; filters it out of the queue) -----------
function mkWS() {
  const ws = new WebSocket(WS);
  const q = [], waiters = [];
  let closed = false;
  ws.onmessage = (e) => {
    const m = JSON.parse(e.data);
    if (m.type === 'ping') { try { ws.send(JSON.stringify({ type: 'pong' })); } catch {} return; }
    if (waiters.length) waiters.shift()(m); else q.push(m);
  };
  ws.onclose = () => { closed = true; while (waiters.length) waiters.shift()(null); };
  const opened = new Promise((res, rej) => { ws.onopen = () => res(); ws.onerror = () => rej(new Error('ws error')); });
  function next(timeoutMs = 3000) {
    return new Promise((res) => {
      if (q.length) return res(q.shift());
      // Remove the waiter on BOTH resolve and timeout, else a timed-out next()
      // leaves a dead waiter that swallows the following message.
      const w = (m) => { clearTimeout(t); const i = waiters.indexOf(w); if (i >= 0) waiters.splice(i, 1); res(m); };
      const t = setTimeout(() => { const i = waiters.indexOf(w); if (i >= 0) waiters.splice(i, 1); res(null); }, timeoutMs);
      waiters.push(w);
    });
  }
  function waitClose(ms = 3000) {
    return new Promise((res) => {
      if (closed) return res(true);
      const t = setTimeout(() => res(closed), ms);
      const iv = setInterval(() => { if (closed) { clearInterval(iv); clearTimeout(t); res(true); } }, 30);
    });
  }
  return { ws, opened, next, waitClose, isClosed: () => closed,
    send: (o) => ws.send(JSON.stringify(o)), sendRaw: (s) => ws.send(s), close: () => ws.close() };
}

// Full pair + authenticate; returns a session with a signed-cmd sender.
async function pairAndAuth(name = 'TestPhone') {
  const pair = await postJSON('/api/pair/new', {});
  const { enrollId, enrollSecret } = pair.json;
  const kp = await genKey();
  const pub = await exportPub(kp);
  const chal = await postJSON('/api/enroll/challenge', { enrollId });
  const nonce = chal.json.nonce;
  const proof = await hmac(fromB64u(enrollSecret), `enroll|${nonce}|${pub}|${name}`);
  const enr = await postJSON('/api/enroll', { enrollId, nonce, deviceName: name, publicKey: pub, proof });
  const deviceId = enr.json.deviceId;

  const c = mkWS();
  await c.opened;
  const challenge = await c.next();
  const sig = await sign(kp, `auth|${challenge.sid}|${challenge.challenge}`);
  c.send({ type: 'auth', device: deviceId, sig });
  const authok = await c.next();
  if (authok && authok.type === 'authok') {
    for (let i = 0; i < 3; i++) {
      const initial = await c.next();
      if (!initial || initial.type === 'state') break;
    }
  }
  let seq = 0;
  async function cmd(action, text = '') {
    seq++;
    const s = await sign(kp, `cmd|${challenge.sid}|${seq}|${action}|${text}`);
    c.send({ type: 'cmd', seq, action, text, sig: s });
    const result = await c.next();
    if (result && result.type === 'result' && (result.status === 'applied' || (result.status === 'accepted' && action !== 'POINTER' && action !== 'SCROLL'))) await c.next();
    return result;
  }
  return { c, deviceId, kp, sid: challenge.sid, authok, cmd, nextSeq: () => ++seq,
    signCmd: (seqN, action, text = '') => sign(kp, `cmd|${challenge.sid}|${seqN}|${action}|${text}`) };
}

async function main() {
  // 1) POSITIVE: paired+authenticated device can control.
  {
    const s = await pairAndAuth('Pixel-A');
    check('paired+authed device controls', s.authok && s.authok.type === 'authok');
    const st = await s.cmd('RIGHT');
    check('authed control moves focus', st && st.type === 'result' && st.status === 'applied' && /^app-/.test(await launcherFocus() || ''));
    s.c.close();
  }

  // 2) UNAUTHENTICATED phone cannot control.
  {
    const c = mkWS(); await c.opened;
    await c.next();                       // challenge
    c.send({ type: 'cmd', seq: 1, action: 'RIGHT' }); // skip auth, try to control
    const closed = await c.waitClose(4000);
    check('unauthenticated phone cannot control', closed, 'connection closed without authok');
    c.close();
  }

  // 3) BAD auth signature is rejected.
  {
    const pair = await postJSON('/api/pair/new', {});
    const kp = await genKey(); const pub = await exportPub(kp);
    const chal = await postJSON('/api/enroll/challenge', { enrollId: pair.json.enrollId });
    const proof = await hmac(fromB64u(pair.json.enrollSecret), `enroll|${chal.json.nonce}|${pub}|BadSig`);
    const enr = await postJSON('/api/enroll', { enrollId: pair.json.enrollId, nonce: chal.json.nonce, deviceName: 'BadSig', publicKey: pub, proof });
    const c = mkWS(); await c.opened;
    await c.next();
    c.send({ type: 'auth', device: enr.json.deviceId, sig: b64u(new Uint8Array(64)) }); // zero sig
    const m = await c.next();
    const closed = await c.waitClose(3000);
    check('forged auth signature rejected', (m && m.type === 'error') || closed, `msg=${m && m.type}`);
    c.close();
  }

  // 4) EXPIRED pairing token fails (daemon started with a short -pair-ttl).
  {
    const pair = await postJSON('/api/pair/new', {});
    await sleep(2300);
    const chal = await postJSON('/api/enroll/challenge', { enrollId: pair.json.enrollId });
    check('expired pairing token fails', chal.status === 400, `status=${chal.status} err=${chal.json && chal.json.error}`);
  }

  // 5) REUSED pairing token fails (one-use).
  {
    const s = await pairAndAuth('OneUse'); // consumes a token fully
    s.c.close();
    // (pairAndAuth minted+used its own token; now prove a *fresh* token can't be reused)
    const pair = await postJSON('/api/pair/new', {});
    const kp = await genKey(); const pub = await exportPub(kp);
    const c1 = await postJSON('/api/enroll/challenge', { enrollId: pair.json.enrollId });
    const proof = await hmac(fromB64u(pair.json.enrollSecret), `enroll|${c1.json.nonce}|${pub}|Reuse`);
    const e1 = await postJSON('/api/enroll', { enrollId: pair.json.enrollId, nonce: c1.json.nonce, deviceName: 'Reuse', publicKey: pub, proof });
    const firstOk = e1.status === 200 && e1.json.deviceId;
    const c2 = await postJSON('/api/enroll/challenge', { enrollId: pair.json.enrollId }); // reuse same token
    check('reused pairing token fails', firstOk && c2.status === 400, `first=${e1.status} reuse=${c2.status}`);
  }

  // 6) REVOKED device is disconnected AND cannot reconnect.
  {
    const s = await pairAndAuth('Revokee');
    const rev = await postJSON('/api/devices/revoke', { deviceId: s.deviceId });
    const disconnected = await s.c.waitClose(4000);
    check('revoked device disconnected', rev.json && rev.json.ok && disconnected);

    // try to reconnect with the same (now-revoked) key
    const c = mkWS(); await c.opened;
    const ch = await c.next();
    const sig = await sign(s.kp, `auth|${ch.sid}|${ch.challenge}`);
    c.send({ type: 'auth', device: s.deviceId, sig });
    const m = await c.next();
    const closed = await c.waitClose(3000);
    check('revoked device cannot reconnect', (m && m.type === 'error') || closed, `msg=${m && m.type}`);
    c.close();
  }

  // 7) MALFORMED message is rejected safely; daemon survives on the same connection.
  {
    const s = await pairAndAuth('Malformed');
    s.c.sendRaw('{ this is not json ');
    const result = await s.c.next();
    check('malformed message rejected safely', result && result.type === 'result' && result.status === 'rejected' && result.code === 'invalid_payload');
    s.c.close();
  }

  // 8) OVERSIZED message is rejected safely (2 KB read limit).
  {
    const s = await pairAndAuth('Oversized');
    const big = 'x'.repeat(5000);
    s.c.sendRaw(JSON.stringify({ type: 'cmd', seq: 1, action: 'TEXT', text: big, sig: 'x' }));
    const closed = await s.c.waitClose(3000);
    check('oversized message rejected safely', closed);
  }

  // 9) REPLAY of a signed command is ignored; later seq still works.
  {
    const s = await pairAndAuth('Replay');
    const first = await s.cmd('RIGHT');
    const sig1 = await s.signCmd(1, 'RIGHT', '');
    s.c.send({ type: 'cmd', seq: 1, action: 'RIGHT', text: '', sig: sig1 }); // replay
    const replayEcho = await s.c.next(1200);
    const third = await s.cmd('LEFT');
    check('replayed command ignored, fresh seq works',
      first && first.type === 'result' && first.status === 'applied' && replayEcho && replayEcho.status === 'rejected' && replayEcho.code === 'sequence_rejected' && third && third.type === 'result' && third.status === 'applied',
      `first=${first && first.status} replay=${replayEcho && replayEcho.code} third=${third && third.status}`);
    s.c.close();
  }

  // 10) ACTION AUTHORIZATION: unknown action / non-allowlisted app id rejected;
  //     no shell or arbitrary URL is ever accepted.
  {
    const s = await pairAndAuth('Authz');
    const e1 = await s.cmd('SHELL', 'rm -rf /');        // unknown action
    const e2 = await s.cmd('LAUNCH', 'https://evil');    // arbitrary URL as app id
    const e3 = await s.cmd('LAUNCH', 'netflix');         // unknown app id
    const ok = await s.cmd('RIGHT');                     // still works afterward
    check('unknown action rejected', e1 && e1.type === 'result' && e1.status === 'rejected' && e1.code === 'action_rejected');
    check('arbitrary URL / unknown app id rejected', e2 && e2.status === 'rejected' && e2.code === 'app_rejected' && e3 && e3.status === 'rejected' && e3.code === 'app_rejected');
    check('valid action still works after rejects', ok && ok.type === 'result' && ok.status === 'applied' && /^app-/.test(await launcherFocus() || ''));
    s.c.close();
  }

  const passed = results.filter(Boolean).length;
  console.log(`\n${passed}/${results.length} security checks passed`);
  process.exit(passed === results.length ? 0 : 1);
}

main().catch((e) => { console.error('ERROR:', e.stack || e.message); process.exit(2); });
