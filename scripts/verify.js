#!/usr/bin/env node
// Automated proof of the input-injection path, no human eyes required.
//
// Acts as a "phone": connects to the daemon's control WebSocket, sends a
// scripted sequence of semantic D-pad actions, and asserts — using the focus
// state the daemon reads back over CDP — that injected keys actually moved
// native focus across the TV page, and that text entry landed in a field.
//
// Uses Node's built-in global WebSocket (Node >=22), so no npm install.

const WS = 'ws://127.0.0.1:8090/ws';

function sleep(ms) { return new Promise(r => setTimeout(r, ms)); }

async function waitReady() {
  for (let i = 0; i < 100; i++) {
    try {
      const r = await fetch('http://127.0.0.1:8090/ready');
      if (r.ok) return;
    } catch (_) {}
    await sleep(200);
  }
  throw new Error('daemon /ready never came up');
}

function connect() {
  return new Promise((resolve, reject) => {
    const ws = new WebSocket(WS);
    ws.onopen = () => resolve(ws);
    ws.onerror = (e) => reject(new Error('ws error: ' + (e.message || e.type)));
  });
}

function main() {
  const results = [];
  let latest = null;

  return waitReady()
    .then(connect)
    .then(async (ws) => {
      ws.onmessage = (e) => { try { latest = JSON.parse(e.data); } catch (_) {} };

      // Send an action, wait for the daemon's state echo to settle, return focus id.
      async function act(action, text) {
        latest = null;
        ws.send(JSON.stringify(text !== undefined ? { action, text } : { action }));
        for (let i = 0; i < 50 && latest === null; i++) await sleep(20);
        await sleep(30);
        return latest || {};
      }

      // Give the injected script a beat and grab the starting focus.
      await sleep(150);
      // Nudge focus to a known anchor: press LEFT then UP repeatedly to reach top-left.
      for (let i = 0; i < 4; i++) await act('UP');
      for (let i = 0; i < 4; i++) await act('LEFT');
      let s = await act('DOWN'); // settle on a real tile
      const start = (await act('UP')).focus;

      function check(name, cond, detail) {
        results.push({ name, pass: !!cond, detail });
        console.log(`${cond ? 'PASS' : 'FAIL'}  ${name}${detail ? '  — ' + detail : ''}`);
      }

      // 1. RIGHT moves focus to a different element.
      const afterRight = (await act('RIGHT')).focus;
      check('RIGHT moves focus', afterRight && afterRight !== start,
        `${start} -> ${afterRight}`);

      // 2. LEFT returns toward the previous element (focus changes again).
      const afterLeft = (await act('LEFT')).focus;
      check('LEFT moves focus back', afterLeft && afterLeft !== afterRight,
        `${afterRight} -> ${afterLeft}`);

      // 3. DOWN moves to a different row (focus changes).
      const beforeDown = afterLeft;
      const afterDown = (await act('DOWN')).focus;
      check('DOWN moves focus', afterDown && afterDown !== beforeDown,
        `${beforeDown} -> ${afterDown}`);

      // 4. Reach the search box and forward text into it.
      // Walk DOWN until we land on the input (id "searchbox"), max a few hops.
      let cur = afterDown;
      for (let i = 0; i < 6 && cur !== 'searchbox'; i++) cur = (await act('DOWN')).focus;
      check('reach text field via D-pad', cur === 'searchbox', `focus=${cur}`);

      const typed = (await act('TEXT', 'jelly')).value;
      check('text entry forwarded to field', typed === 'jelly', `value="${typed}"`);

      ws.close();
      const passed = results.filter(r => r.pass).length;
      console.log(`\n${passed}/${results.length} checks passed`);
      process.exit(passed === results.length ? 0 : 1);
    })
    .catch((err) => { console.error('ERROR:', err.message); process.exit(2); });
}

main();
