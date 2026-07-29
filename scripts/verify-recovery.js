#!/usr/bin/env node
// Automated proof of crash-recovery + the Home invariant.
//
// Acts as the phone AND as a fault injector (via the daemon's local /debug
// hooks). It induces each failure mode and asserts the appliance heals itself
// and remains navigable — no browser restart from the user, no Pi reboot.
//
//   1. process death   -> watchdog relaunches, launcher navigable again
//   2. off-launcher     -> HOME forces a return to the launcher
//   3. renderer hang    -> watchdog detects the wedge, recovers
//
// Node >=22 built-in WebSocket + fetch, so no npm install.

const BASE = 'http://127.0.0.1:8090';
const WS = 'ws://127.0.0.1:8090/ws';
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function status() {
  try { return await (await fetch(BASE + '/debug/status')).json(); }
  catch { return {}; }
}
async function hit(path) { try { await fetch(BASE + path, { method: 'POST' }); } catch {} }

async function waitReady() {
  for (let i = 0; i < 100; i++) {
    try { if ((await fetch(BASE + '/ready')).ok) return; } catch {}
    await sleep(200);
  }
  throw new Error('daemon /ready never came up');
}

// Poll until predicate(status) is true, or timeout.
async function until(pred, timeoutMs, label) {
  const t0 = Date.now();
  while (Date.now() - t0 < timeoutMs) {
    const s = await status();
    if (pred(s)) return s;
    await sleep(250);
  }
  throw new Error('timeout waiting for: ' + label);
}

function onLauncher(s) { return typeof s.url === 'string' && s.url.includes('grid.html'); }

function connectWS() {
  return new Promise((resolve, reject) => {
    const ws = new WebSocket(WS);
    ws.onopen = () => resolve(ws);
    ws.onerror = (e) => reject(new Error('ws error: ' + (e.message || e.type)));
  });
}

async function main() {
  const results = [];
  const check = (name, cond, detail) => {
    results.push(cond);
    console.log(`${cond ? 'PASS' : 'FAIL'}  ${name}${detail ? '  — ' + detail : ''}`);
  };

  await waitReady();
  const ws = await connectWS();
  let latest = null;
  ws.onmessage = (e) => { try { latest = JSON.parse(e.data); } catch {} };

  // Send a semantic action; return the focus id the daemon echoes back.
  async function act(action, text) {
    latest = null;
    ws.send(JSON.stringify(text !== undefined ? { action, text } : { action }));
    for (let i = 0; i < 60 && latest === null; i++) await sleep(20);
    await sleep(30);
    return (latest && latest.focus) || '';
  }
  // After a recovery the WS stays up but focus may be "(recovering)"; retry until
  // a real tile responds, proving input works end-to-end again.
  async function inputWorks() {
    for (let i = 0; i < 20; i++) {
      const a = await act('RIGHT');
      const b = await act('LEFT');
      if (a && a !== '(recovering)' && a !== '(none)' && a.startsWith('app-')) return `${a}/${b}`;
      await sleep(250);
    }
    return '';
  }

  // ---- baseline -----------------------------------------------------------
  await until(onLauncher, 15000, 'initial launcher');
  check('baseline: launcher navigable', !!(await inputWorks()));

  // ---- 1. process death ---------------------------------------------------
  const r0 = (await status()).recoveries || 0;
  await hit('/debug/kill');
  const s1 = await until((s) => s.recoveries > r0 && s.alive && onLauncher(s), 25000, 'recovery after kill');
  check('recover from browser crash (no reboot)', !!(await inputWorks()),
    `recoveries ${r0}->${s1.recoveries}`);

  // ---- 2. Home invariant --------------------------------------------------
  await hit('/debug/leave');                 // navigate away to about:blank
  await until((s) => !onLauncher(s), 8000, 'left the launcher');
  await act('HOME');                         // phone presses Home
  const s2 = await until(onLauncher, 12000, 'HOME returned to launcher');
  check('HOME always returns to launcher', !!(await inputWorks()), `url=${s2.url}`);

  // ---- 3. renderer hang ---------------------------------------------------
  const r2 = (await status()).recoveries || 0;
  await hit('/debug/hang');                  // wedge the main thread
  const s3 = await until((s) => s.recoveries > r2 && s.alive && onLauncher(s), 30000, 'recovery after hang');
  check('recover from renderer hang (watchdog)', !!(await inputWorks()),
    `recoveries ${r2}->${s3.recoveries}`);

  ws.close();
  const passed = results.filter(Boolean).length;
  console.log(`\n${passed}/${results.length} checks passed`);
  process.exit(passed === results.length ? 0 : 1);
}

main().catch((e) => { console.error('ERROR:', e.message); process.exit(2); });
