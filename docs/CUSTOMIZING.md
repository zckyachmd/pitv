# Customizing PiTV

PiTV is built to be forked. The daemon is a single Go binary and the UI is vanilla
HTML/CSS/JS with **no build step** — edit a file, redeploy, done. This guide covers
the changes people actually want to make.

> **The one rule that governs everything:** the UI is a **10-foot, D-pad-driven,
> self-contained** surface. Two constraints fall out of that and must survive any
> change you make:
>
> 1. **Every control is focusable and laid out on a geometric grid** so the injected
>    spatial-navigation can move between things predictably, and **focus is boldly
>    visible from across the room.**
> 2. **No external resources** — no CDN, no web fonts, no remote images, no `fetch()`
>    to the internet. Inline everything (the appliance may be offline). Icons are
>    inline SVG or data-URIs.

---

## Add an app

Two edits: add one daemon registry entry, then add a tile. TV and remote launches
share the registry policy.

### 1. Catalog entry — `daemon/main.go`

Add to `appCatalog`:

```go
var appCatalog = map[string]appEntry{
    // ...existing...
    "crunchyroll": {URL: "https://www.crunchyroll.com", Input: "trackpad"},
}
```

Fields (`appEntry`):

| Field | Meaning |
|---|---|
| `URL` | Where to navigate. Leave empty only if you fill it dynamically (like Jellyfin does from config). |
| `UA` | Optional user-agent override — use it to request a site's TV/10-foot UI (YouTube uses a PlayStation UA to get `youtube.com/tv`). |
| `H264` | `true` injects `h264ify.js` so the site serves H.264, which the Pi decodes in hardware. Set it for non-DRM video that would otherwise negotiate VP9/AV1. |
| `Input` | `"dpad"` (default) or `"trackpad"` — the phone remote auto-switches to this mode when the app launches. Use `trackpad` for mouse-driven / DRM sites. |

### 2. A tile — `web/grid.html`

Add a focusable tile inside `.grid`. `data-app` launches through the daemon
(`/api/launch`); `data-url` is a plain client-side navigation (use it for local
pages like Settings). `--tint` is the deep brand-color wash the tile floods to on
focus; give it a real SVG mark:

```html
<div class="tile" tabindex="0" role="button" id="app-crunchyroll" data-app="crunchyroll"
     data-cap="Best-effort &middot; <b>SD</b>" style="--tint:#1a0f06">
  <div class="art">
    <svg viewBox="0 0 64 64" aria-label="Crunchyroll"><!-- your inline mark --></svg>
  </div>
  <div class="label">Crunchyroll</div>
</div>
```

That's it — the launch handler and spatial-nav already cover the rest. **DRM caveat:**
commercial DRM on a Pi browser is Widevine L3 (SD). See the tiers in the README; don't
promise HD you can't deliver.

## Remove or hide an app

Just delete its `<div class="tile">` from `web/grid.html`. The catalog entry can stay
(harmless) or go. The default grid ships the five apps most people use (Jellyfin,
YouTube, Spotify, Netflix, Prime) plus Settings — trim or extend freely.

## The D-pad contract (for any page you add)

The injected `spatialnav.js` makes arbitrary pages navigable, but your *own* pages
should cooperate:

- **Make each control focusable:** a real `<button>`/`<a>`/`<input>`, or any element
  with `tabindex="0"`. Non-native focusables should carry `role="button"`.
- **OK/Enter** on a non-native focusable is turned into a `click()` — so wire your
  behavior to a `click` handler and it works for both remote and touch.
- **Lay controls out on rows/columns.** Spatial nav picks the geometrically nearest
  focusable in the pressed direction; clean grids navigate predictably, scattered
  absolute positioning does not.
- **Make focus unmistakable at 15 feet** — a thick bright ring + scale + elevation.
  A subtle 2px border is not enough on a couch-distance TV.
- Pages that ship their own 10-foot key handling (like `youtube.com/tv`) are detected
  and left alone; you rarely need to think about this.

## Restyle the UI

The look is the **SLATE** design system: a near-black slate background, a **white**
focus accent (apps supply the color), and app marks that rest as desaturated "pewter
medallions" and flood to full brand color on focus. It's all CSS custom properties at
the top of each web file:

```css
:root {
  --bg0:#0a0c10; --bg1:#101419;      /* background gradient stops */
  --tile:#12171e; --hair:#1d232c;    /* tile fill + hairline */
  --ink:#f5f7fa; --ink-dim:#8b93a1;  /* text */
  --ring:#f5f7fa;                    /* the focus ring — the loudest thing on screen */
}
```

Retheme by editing those tokens (keep the three surfaces consistent). Two focus
mechanics to preserve if you keep the medallion look — both are easy to get subtly
wrong:

- **Flood the mark with explicit filter values, never the `none` keyword.** Rest:
  `filter: grayscale(1) brightness(1.12) opacity(.62)`; focus:
  `filter: grayscale(0) brightness(1) opacity(1)`. Transitioning *to* `none` fails to
  resolve in some render paths and leaves the mark gray.
- **Dim only the *un*-focused tiles:** `.grid:focus-within .tile:not(:focus){opacity:.42}`.
  A plain `.grid:focus-within .tile{opacity:.5}` out-specifies `.tile:focus{opacity:1}`
  and dims the focused tile too.

## Add a config field

Config lives in `daemon/config.go` (`Config` struct, persisted to `config.json`) and
is read/written over `/api/config`. To add a setting: add the field to `Config`, read
it where you need it (e.g. in `supervisor.go`), and add a control to
`web/settings.html` that POSTs it. Keep `settings.html` controls focusable
(`role="button"` divs or real inputs) so the D-pad reaches them.

## Tuning knobs

- **Trackpad feel** — `web/phone.html`: `MOVE_GAIN` (pointer acceleration),
  `SCROLL_GAIN` (wheel travel), `TAP_MS`/`TAP_SLOP` (tap detection).
- **Pairing token lifetime** — daemon flag `-pair-ttl` (default 90 s).
- **Watchdog aggressiveness** — the ping interval and fail threshold in
  `supervisor.go` `healthLoop`.

## Build & deploy your changes

The daemon is built **on the Pi** (or cross-compiled — pure Go, no cgo):

```bash
# on the Pi, from the repo:
/usr/local/go/bin/go build -buildvcs=false -o ~/pitv-daemon-new ./daemon
sudo install -m755 ~/pitv-daemon-new /usr/local/bin/pitv-daemon
# warm restart (the supervising loop relaunches both):
sudo pkill -x pitv-daemon; sudo pkill -x chromium
```

Web files are served **fresh** — no daemon restart needed, just replace them:

```bash
sudo install -m644 web/grid.html /usr/share/pitv/web/grid.html
# if you edited phone.html, keep index.html a copy of it:
sudo cp /usr/share/pitv/web/phone.html /usr/share/pitv/web/index.html
```

A fresh flash reproduces your changes automatically: `install.sh` copies the whole
`web/` directory and builds the daemon from source.

## See-and-revise without a TV

You can iterate on the UI's look with a headless browser on your workstation — no Pi
required. `spatialnav.js` is injected by the daemon (absent locally), so seed focus
by hand to preview a focused state:

```bash
# render the launcher at TV resolution
google-chrome --headless --disable-gpu --window-size=1920,1080 \
  --screenshot=out.png web/grid.html
# render the phone remote at a phone viewport
google-chrome --headless --disable-gpu --window-size=390,844 \
  --screenshot=phone.png web/phone.html
```

To preview a *focused* tile, temporarily inject a focus call before `</body>`
(`document.getElementById('app-jellyfin').focus()`). On the real TV, screenshot with
`grim` as the compositor user — see [CONTRIBUTING.md](../CONTRIBUTING.md).
