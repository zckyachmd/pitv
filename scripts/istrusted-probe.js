#!/usr/bin/env node
// Empirically measure event.isTrusted for each input source, over CDP.
// Settles whether CDP-injected input is "trusted" (browser-level) or not — i.e.
// whether a ydotool/uinput fallback is actually required, or CDP suffices.
//
// Speaks CDP directly (Node >=22 built-in WebSocket). No daemon, no npm.

const CDP = 'http://127.0.0.1:9222';
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function pageTarget() {
  for (let i = 0; i < 50; i++) {
    try {
      const list = await (await fetch(CDP + '/json/list')).json();
      const p = list.find((t) => t.type === 'page' && t.webSocketDebuggerUrl);
      if (p) return p.webSocketDebuggerUrl;
    } catch {}
    await sleep(200);
  }
  throw new Error('no CDP page target');
}

function client(url) {
  const ws = new WebSocket(url);
  let id = 0;
  const pending = new Map();
  ws.onmessage = (e) => {
    const m = JSON.parse(e.data);
    if (m.id && pending.has(m.id)) { pending.get(m.id)(m); pending.delete(m.id); }
  };
  const ready = new Promise((res) => (ws.onopen = res));
  function call(method, params = {}) {
    return new Promise((resolve, reject) => {
      const mid = ++id;
      pending.set(mid, (m) => (m.error ? reject(new Error(m.error.message)) : resolve(m.result)));
      ws.send(JSON.stringify({ id: mid, method, params }));
    });
  }
  return { ready, call, close: () => ws.close() };
}

async function main() {
  const c = client(await pageTarget());
  await c.ready;
  await c.call('Page.enable');
  await c.call('Runtime.enable');
  // Enable touch so touchstart can fire under headless.
  try { await c.call('Emulation.setTouchEmulationEnabled', { enabled: true, maxTouchPoints: 5 }); } catch {}
  await sleep(200);

  // CDP keyboard
  await c.call('Input.dispatchKeyEvent', { type: 'rawKeyDown', key: 'ArrowRight', code: 'ArrowRight', windowsVirtualKeyCode: 39 });
  await c.call('Input.dispatchKeyEvent', { type: 'keyUp', key: 'ArrowRight', code: 'ArrowRight', windowsVirtualKeyCode: 39 });

  // CDP mouse
  await c.call('Input.dispatchMouseEvent', { type: 'mousePressed', x: 60, y: 80, button: 'left', buttons: 1, clickCount: 1 });
  await c.call('Input.dispatchMouseEvent', { type: 'mouseReleased', x: 60, y: 80, button: 'left', buttons: 0, clickCount: 1 });

  // CDP touch
  try {
    await c.call('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x: 60, y: 120 }] });
    await c.call('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
  } catch (e) { /* recorded as missing below */ }

  // page-JS-dispatched event (contrast)
  await c.call('Runtime.evaluate', { expression: 'window.__dispatchJS()' });

  await sleep(100);
  const res = await c.call('Runtime.evaluate', { expression: 'JSON.stringify(window.__seen)', returnByValue: true });
  const seen = JSON.parse(res.result.value || '{}');
  c.close();

  const rows = [
    ['cdp_keyboard', 'CDP Input.dispatchKeyEvent'],
    ['cdp_mouse', 'CDP Input.dispatchMouseEvent'],
    ['cdp_touch', 'CDP Input.dispatchTouchEvent'],
    ['js_dispatched', 'page JS el.dispatchEvent(new KeyboardEvent)'],
  ];
  console.log('\n  source                                     fired  isTrusted');
  console.log('  ' + '-'.repeat(58));
  for (const [k, label] of rows) {
    const v = seen[k];
    const fired = v ? 'yes' : 'NO';
    const trusted = v ? String(v.isTrusted) : '—';
    console.log('  ' + label.padEnd(42) + fired.padEnd(6) + ' ' + trusted);
  }
  console.log('');

  // Assertions that encode the expected/claimed behaviour so this is a real test.
  const problems = [];
  if (!seen.cdp_keyboard || seen.cdp_keyboard.isTrusted !== true) problems.push('CDP keyboard not trusted');
  if (!seen.cdp_mouse || seen.cdp_mouse.isTrusted !== true) problems.push('CDP mouse not trusted');
  // touch: record but do not hard-fail if the headless build won't synthesize it.
  if (!seen.cdp_touch) console.log('  note: CDP touch did not fire in this headless build (record on Pi).');
  else if (seen.cdp_touch.isTrusted !== true) problems.push('CDP touch not trusted');
  if (!seen.js_dispatched || seen.js_dispatched.isTrusted !== false) problems.push('JS-dispatched unexpectedly trusted');

  if (problems.length) { console.error('MEASURED DEVIATION:', problems.join('; ')); process.exit(1); }
  console.log('  RESULT: CDP-injected input is isTrusted=true; only page-JS events are untrusted.');
  console.log('  => ydotool/uinput NOT required for trust on this build. Re-measure real uinput on the Pi.\n');
}

main().catch((e) => { console.error('ERROR:', e.message); process.exit(2); });
