#!/usr/bin/env node
// Automated proof of the input-injection path, no human eyes required.
//
// Acts as a "phone": connects to the daemon's control WebSocket, sends a
// scripted sequence of semantic D-pad actions. A separate local browser
// probe verifies navigation and text entry without relying on remote state.
//
// Uses Node's built-in global WebSocket (Node >=22), so no npm install.

const { launcherEval, launcherFocus } = require('./verify-launcher');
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
      ws.onmessage = (e) => { try { const message = JSON.parse(e.data); if (message.type === 'state') latest = message; } catch (_) {} };

      // Wait for the state frame before probing the launcher separately.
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
      await act('DOWN'); // settle on a real tile
      await act('UP');
      const start = await launcherFocus();

      function check(name, cond, detail) {
        results.push({ name, pass: !!cond, detail });
        console.log(`${cond ? 'PASS' : 'FAIL'}  ${name}${detail ? '  — ' + detail : ''}`);
      }

      // 1. RIGHT moves focus to a different element.
      await act('RIGHT');
      const afterRight = await launcherFocus();
      check('RIGHT moves focus', afterRight && afterRight !== start,
        `${start} -> ${afterRight}`);

      // 2. LEFT returns toward the previous element (focus changes again).
      await act('LEFT');
      const afterLeft = await launcherFocus();
      check('LEFT moves focus back', afterLeft && afterLeft !== afterRight,
        `${afterRight} -> ${afterLeft}`);

      // The production launcher has one row. Add a lower target in this fixture.
      const lowerTarget = await launcherEval(`(() => {
        const rect = document.activeElement.getBoundingClientRect();
        const el = document.createElement("button");
        el.id = "verify-lower-tile";
        el.className = "tile";
        el.style.cssText = "position:absolute; width:40px; height:40px; padding:0; left:" +
          (rect.left + rect.width / 2 - 20) + "px; top:" + (rect.bottom + 20) + "px";
        document.body.append(el);
        return el.id;
      })()`);
      await act('DOWN');
      const afterDown = await launcherFocus();
      check('DOWN moves focus', afterDown === lowerTarget && lowerTarget === 'verify-lower-tile',
        `${afterLeft} -> ${afterDown}`);

      const cases = [
        ['text', 'text', false],
        ['password', 'password', false],
        ['email', 'email', true],
        ['contenteditable', 'contenteditable', false],
      ];
      for (const [kind, expected, autocomplete] of cases) {
        const initialized = await launcherEval(`(() => {
          document.getElementById("verify-field")?.remove();
          const el = document.createElement(${kind === 'contenteditable' ? '"div"' : '"input"'});
          el.id = "verify-field";
          el.setAttribute("style", "position:fixed;top:0;left:0;z-index:9999;width:200px;height:40px");
          if (${kind === 'contenteditable'}) {
            el.contentEditable = "true";
            el.textContent = "synthetic-fixture";
          } else {
            el.type = "${kind}";
            if (${autocomplete}) el.autocomplete = "email";
            el.value = "synthetic-fixture";
          }
          document.body.append(el);
          el.focus();
          return document.activeElement === el;
        })()`);
        const state = await act('TEXT', 'test');
        check(`${kind}: focus metadata only`, initialized && state.focus === expected &&
          Object.keys(state).sort().join(',') === 'focus,type');
        const typed = await launcherEval(`(() => {
          const el = document.getElementById("verify-field");
          const content = el.isContentEditable ? el.textContent : el.value;
          return content === "testsynthetic-fixture" || content === "synthetic-fixturetest";
        })()`);
        check(`${kind}: text entry forwarded`, typed);
      }

      ws.close();
      const passed = results.filter(r => r.pass).length;
      console.log(`\n${passed}/${results.length} checks passed`);
      process.exit(passed === results.length ? 0 : 1);
    })
    .catch((err) => { console.error('ERROR:', err.message); process.exit(2); });
}

main();
