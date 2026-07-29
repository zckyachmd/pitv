# Contributing to PiTV

Thanks for hacking on PiTV. It's intentionally small and dependency-light — you can
be productive in minutes.

## Prerequisites

- **Go 1.22+** (the daemon; pure Go, no cgo).
- **A Chromium or Chrome binary** for the TV surface (and for headless UI previews).
- **Node 22+** — only to run the automated verifier scripts (`scripts/verify*.js`),
  which act as a reference "phone" over CDP.
- Optional: a **Raspberry Pi 4** to deploy to. Much of the work (UI, protocol, the
  verifiers) can be done entirely on a workstation.

## Repo layout

See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for the full tour. Briefly:
`daemon/` is the Go binary, `web/` is the self-contained UI, `scripts/` holds the
installer + the verify suites, `docs/` is this documentation.

## Build

```bash
go build -buildvcs=false -o pitv-daemon ./daemon
```

Cross-compile for the Pi (arm64):

```bash
GOOS=linux GOARCH=arm64 go build -buildvcs=false -o pitv-daemon ./daemon
```

## Run the automated proofs

These are headless and require no TV, no phone, and no eyes — the Node verifier drives
CDP as the phone and asserts real effects (focus moved, state recovered, auth held):

```bash
scripts/verify.sh            # input injection + spatial-nav + text entry   (5/5)
scripts/verify-recovery.sh   # crash / hang / off-launcher recovery         (4/4)
scripts/verify-security.sh   # pairing, control auth, and all negative paths (14/14)
scripts/verify-istrusted.sh  # records event.isTrusted for CDP vs page-JS input
```

Use another browser with `CHROME=brave-browser scripts/verify.sh`. **Keep these green
in any PR that touches the daemon or the injected scripts.**

## The UI dev loop (no Pi needed)

The web surfaces are plain files — edit and preview with a headless browser:

```bash
google-chrome --headless --disable-gpu --window-size=1920,1080 \
  --screenshot=out.png web/grid.html          # launcher / settings at TV res
google-chrome --headless --disable-gpu --window-size=390,844 \
  --screenshot=phone.png web/phone.html       # the remote at a phone viewport
```

`spatialnav.js` is injected by the daemon (absent in a bare file load), so to preview
a *focused* state, temporarily add `document.getElementById('app-jellyfin').focus()`
before `</body>`. To preview the daemon-dependent states (Jellyfin discovery, pairing
overlay), stub `window.fetch` in a throwaway copy. See
[docs/CUSTOMIZING.md](docs/CUSTOMIZING.md) for details.

## Deploy to a Pi and see it live

Build on the Pi, install, warm-restart (the supervising loop relaunches both daemon
and browser):

```bash
/usr/local/go/bin/go build -buildvcs=false -o ~/pitv-daemon-new ./daemon
sudo install -m755 ~/pitv-daemon-new /usr/local/bin/pitv-daemon
sudo install -m644 web/*.html web/*.js /usr/share/pitv/web/     # web is served fresh
sudo cp /usr/share/pitv/web/phone.html /usr/share/pitv/web/index.html
sudo pkill -x pitv-daemon; sudo pkill -x chromium
```

Screenshot the real TV (run `grim` as the compositor user):

```bash
sudo -u pitv XDG_RUNTIME_DIR=/run/user/1001 \
  WAYLAND_DISPLAY=$(ls /run/user/1001 | grep -m1 '^wayland-[0-9]') \
  grim /tmp/tv.png
```

## Conventions

- **The web UI is self-contained.** No CDN, no web fonts, no remote images, no
  runtime `fetch()` to the internet. Inline CSS/JS; icons are inline SVG or data-URIs.
  The appliance may run offline.
- **Honor the D-pad contract** (see [docs/CUSTOMIZING.md](docs/CUSTOMIZING.md)):
  focusable controls on a geometric grid, bold 15-foot-visible focus.
- **`index.html` must stay a copy of `phone.html`** (the pairing/remote entry point).
- **Never commit secrets or runtime state** — `devices.json`, `config.json`, `*.pem`,
  and the built binary are gitignored. Keep it that way.
- **Two Chromium flags are load-bearing** and documented inline: keep
  `--password-store=basic`, and never add `--use-gl=egl` (see ARCHITECTURE §flags).
- **Be honest in user-facing copy.** If something is best-effort SD or blocked, say so.

## Submitting changes

Open a PR with a clear description. If you touched the daemon or injected scripts,
run the verify suites and note the results. UI changes benefit from a before/after
screenshot. Small, focused PRs review fastest.
