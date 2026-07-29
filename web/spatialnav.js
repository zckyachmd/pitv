// spatialnav.js — injected into every page by the daemon via CDP
// (Page.addScriptToEvaluateOnNewDocument). This is the "make an arbitrary,
// TV-hostile web page navigable with a D-pad" layer. It listens for the
// keydown events that the daemon injects over CDP and moves NATIVE focus to
// the geometrically-nearest focusable element in the pressed direction.
//
// This is a compact stand-in for the WICG spatial-navigation-polyfill; the
// technique (bounding-box centroid + directional scoring) is identical. The
// point of the proof is that injected keys reach the page and drive real focus.
(function () {
  if (window.__pitvNav) return;            // idempotent (injected on every nav)
  window.__pitvNav = true;

  var DIRS = { ArrowUp: 1, ArrowDown: 1, ArrowLeft: 1, ArrowRight: 1 };

  // Pages with their own 10-foot key handling (YouTube's TV / leanback UI) must
  // NOT have arrows/OK hijacked — our capture-phase preventDefault would break
  // their native D-pad nav. Detect them and yield key handling entirely (the
  // cursor sprite below is harmless and stays).
  var NATIVE_NAV = /(^|\.)youtube\.com$/.test(location.hostname) && /\/tv\b/.test(location.pathname);

  function focusables() {
    var sel = '[tabindex]:not([tabindex="-1"]), a[href], button:not([disabled]), input:not([disabled]), select, textarea, [role="button"], [role="link"]';
    return Array.prototype.slice.call(document.querySelectorAll(sel))
      .filter(function (el) {
        var r = el.getBoundingClientRect();
        return r.width > 0 && r.height > 0 && el.offsetParent !== null;
      });
  }

  function center(el) { var r = el.getBoundingClientRect(); return { x: r.left + r.width / 2, y: r.top + r.height / 2, el: el }; }

  function move(dir) {
    var items = focusables();
    if (!items.length) return;
    var cur = document.activeElement;
    if (!cur || cur === document.body || items.indexOf(cur) === -1) { items[0].focus(); return; }
    var c = center(cur), best = null, bestScore = Infinity;
    for (var i = 0; i < items.length; i++) {
      if (items[i] === cur) continue;
      var p = center(items[i]);
      var dx = p.x - c.x, dy = p.y - c.y, ok = false, along = 0, across = 0;
      if (dir === 'ArrowRight') { ok = dx > 1;  along = dx;  across = Math.abs(dy); }
      else if (dir === 'ArrowLeft')  { ok = dx < -1; along = -dx; across = Math.abs(dy); }
      else if (dir === 'ArrowDown')  { ok = dy > 1;  along = dy;  across = Math.abs(dx); }
      else if (dir === 'ArrowUp')    { ok = dy < -1; along = -dy; across = Math.abs(dx); }
      if (!ok) continue;
      var score = along + across * 2;       // penalise cross-axis drift
      if (score < bestScore) { bestScore = score; best = items[i]; }
    }
    if (best) best.focus();
  }

  window.addEventListener('keydown', function (e) {
    if (NATIVE_NAV) return; // let the page's own TV UI handle every key
    if (e.key === 'Enter') {
      // OK / SELECT: activate the focused element. Native controls (links,
      // buttons, form fields) already act on Enter themselves; generic
      // focusables — a div tile with tabindex, a [role="button"] — do NOT, so
      // synthesize a click for them. This is what makes "OK opens the app".
      var f = document.activeElement;
      if (f && f !== document.body) {
        var t = f.tagName;
        var nativeEnter = t === 'A' || t === 'BUTTON' || t === 'SELECT' ||
                          t === 'TEXTAREA' || t === 'INPUT';
        if (!nativeEnter) { f.click(); e.preventDefault(); }
      }
      return;
    }
    if (DIRS[e.key]) {
      // Don't hijack arrows while the user is typing in a text field.
      var a = document.activeElement, typing = a && (a.tagName === 'INPUT' || a.tagName === 'TEXTAREA');
      if (typing && (e.key === 'ArrowLeft' || e.key === 'ArrowRight')) return;
      move(e.key);
      e.preventDefault();
    }
  }, true);

  // Seed focus so the first arrow press has an anchor.
  function seed() { if (document.activeElement === document.body) { var f = focusables(); if (f[0]) f[0].focus(); } }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', seed);
  else seed();

  // ---- trackpad cursor sprite ----------------------------------------------
  // In trackpad mode the daemon dispatches synthetic CDP mouse events; those
  // fire real DOM 'mousemove' events, so we render a dot at the pointer so the
  // user can see where a tap will land. It stays hidden until the pointer moves
  // (D-pad-only use never shows it) and fades out when the pointer goes idle.
  var cursor = document.createElement('div');
  cursor.style.cssText = 'position:fixed;left:0;top:0;z-index:2147483647;' +
    'width:24px;height:24px;margin:-12px 0 0 -12px;border-radius:50%;' +
    'pointer-events:none;background:rgba(79,209,197,.35);border:2px solid #4fd1c5;' +
    'box-shadow:0 0 0 2px rgba(0,0,0,.45);opacity:0;transition:opacity .3s;' +
    'transform:translate(-100px,-100px);will-change:transform';
  function mountCursor() { if (document.body && !cursor.parentNode) document.body.appendChild(cursor); }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', mountCursor);
  else mountCursor();

  var hideT;
  document.addEventListener('mousemove', function (e) {
    mountCursor();
    cursor.style.transform = 'translate(' + e.clientX + 'px,' + e.clientY + 'px)';
    cursor.style.opacity = '1';
    clearTimeout(hideT);
    hideT = setTimeout(function () { cursor.style.opacity = '0'; }, 2500);
  }, true);
})();
