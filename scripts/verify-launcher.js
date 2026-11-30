// Local Chromium probe for the disposable headless verification suites.
const CDP = 'http://127.0.0.1:9222';
const LAUNCHER = 'http://127.0.0.1:8090/grid.html';

async function launcherEval(expression) {
  const res = await fetch(`${CDP}/json/list`, { signal: AbortSignal.timeout(2000) });
  const target = (await res.json()).find(t => t.type === 'page' && t.url === LAUNCHER);
  if (!target) return undefined;
  const ws = new WebSocket(target.webSocketDebuggerUrl);
  try {
    return await new Promise((resolve, reject) => {
      const timer = setTimeout(() => reject(new Error('launcher probe timed out')), 2000);
      ws.onopen = () => ws.send(JSON.stringify({ id: 1, method: 'Runtime.evaluate',
        params: { expression, returnByValue: true } }));
      ws.onerror = () => { clearTimeout(timer); reject(new Error('launcher probe disconnected')); };
      ws.onmessage = event => {
        const message = JSON.parse(event.data);
        if (message.id !== 1) return;
        clearTimeout(timer);
        if (message.error || message.result?.exceptionDetails) reject(new Error('launcher probe failed'));
        else resolve(message.result?.result?.value);
      };
    });
  } finally {
    ws.close();
  }
}

const launcherFocus = () => launcherEval('document.activeElement?.closest(".tile")?.id ?? ""');

module.exports = { launcherEval, launcherFocus };
