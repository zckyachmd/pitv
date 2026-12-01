# Shared-host development deployment — #90

Status: target contract; isolated web-review deployment is active, while dependency resolution, browser/provider playback, stop/rollback exercise and hardware acceptance remain pending. Existing z-server is a Pi 4B 1GB Debian 13 ARM64 shared host, not a disposable appliance. The 2026-12-01 review build is recorded in [shared-host review evidence](../evidence/shared-host-review-2026-12-01.md). Do not run scripts/install.sh on this host: it is the legacy dedicated kiosk installer and changes global packages, boot, tty, hostname, network and browser policy.

## Read-only dependency plan

Build `cmd/pitv-deps-plan` for linux/arm64 on the development host and run it
on z-server as the unprivileged PiTV account before proposing dependencies. It
emits versioned JSON to stdout and never invokes APT or writes host state. A
missing origin/version policy or runtime capability remains `UNKNOWN`; do not
promote it to compatible by inference.

| Outcome | Meaning / action |
|---|---|
| REUSE_COMPATIBLE | Installed, verified architecture/version/provenance and required capability; do not reinstall, upgrade, change apt marks or claim ownership |
| INSTALL_MISSING | Required dependency absent; propose only missing packages, review complete apt simulation and authorize scoped transaction |
| INCOMPATIBLE | Present but fails documented requirement; provide exact reason, compatible alternative/upgrade plan; no forced change |
| UNKNOWN | Cannot verify status, version, provenance or capability; diagnose, do not assume compatibility |
| OPTIONAL_UNAVAILABLE | Optional feature unavailable; report disabled route, core can continue |

Use dpkg-query, dpkg --compare-versions and executable provenance/capability checks. A binary version check does not qualify GPU/decoder, sandbox or actual provider playback. Do not execute unknown binaries as root. Existing browser process is not a package conflict. Separately inspect free listeners, profile locks, Wayland/DRM seat, permissions, memory and storage; never attach to or terminate another owner's browser. Inspect apt simulation for transitive upgrade/removal/downgrade, package origin and possible service side effects; no blanket upgrades or autoremove. Preserve existing package marks. Uninstall must not remove reused packages, even purge.

## Parallel development lane

1. Reconcile main and existing local work; coordinate single deployment owner, independent worktree. Build ARM64 outside Pi and verify artifact provenance/hash and ELF. Record exact commit and tests.
2. Inventory via ssh z-server, read-only. Inspect staged release and existing process/resource ownership. Plan dependencies and deployment; ask only for materially expanded, destructive or unrelated changes. Install required missing deps only after reviewed scoped plan; don't install research candidates by default.
3. Stage versioned PiTV files in authorized /srv/pitv prefix with isolated state, config, browser profile, certificates and bounded logs; non-root identity, owner-only state. Reuse compatible Chromium binary, never another browser profile or CDP listener. Existing fixed 9222 managed port must be validated/fixed before coexistence. Choose explicit available loopback ports; no arbitrary exposed CDP/debug hooks or unauthenticated control. Manual start/stop default, no permanent autostart unless explicitly authorized. No global boot, tty, hostname, network, DNS or browser policy changes.
4. Verify isolated loopback runtime, process ownership, readiness, actual browser launch if safe, stop/reap only owned processes; preserve other host services. If no available display seat, headless smoke test is allowed but actual TV remains NOT RUN. Do not expose LAN control until required TLS trust/auth/provider-isolation contracts verified; authorized SSH forwarding for isolated checks does not waive security. Physical mobile/HDMI/audio needs appropriate actual setup.
5. Record reused package versions, installed packages and exact changes, previous release pointer and rollback, before/after readiness and memory/CPU; distinguish shared-host from dedicated evidence. Retain prior version and compatible state. If new release fails, stop owned process, restore previous PiTV pointer/state where compatible; report partial rollback. Do not roll back global package transactions blindly.
6. Continue MVP in parallel. Refresh selected dev revision at meaningful checkpoints, not every unverified commit; rerun relevant tests and preserve user state. #90 supplies resolver and manifest evidence to #34/#37/#38/#56, and workload evidence to #3/#53. Production signed installer, migration and clean-image tests remain separate.

## Initial review instance — 2026-12-01

This is the earlier connected-display snapshot, not the current host state. See the latest refresh below.

- Revision `10ab46e6b69117099ab8696b35f5809aa1015274` is staged at `/srv/pitv/releases/10ab46e6`; `/srv/pitv/current` selects it and `/srv/pitv/previous` retains `8f0ce553`.
- The daemon runs as `pitv-dev`, with state/config/logs and an isolated Chromium profile under owner-only `/srv/pitv/var/10ab46e6`, bound only to `127.0.0.1:28190`. `labwc` and Chromium are manually started as the same non-root account; there is no service manager/autostart and no browser profile is shared.
- The owner requested direct kiosk review. HDMI-A-1 reports connected; a temporary `labwc` session and Chromium kiosk now run locally on that seat. Supplemental `video`/`render` groups are granted only to those processes with `setpriv`; the account's group membership is unchanged. labwc continues without optional Xwayland because it is absent; Chromium emitted D-Bus/Vulkan warnings but remained running. No display manager, boot target, or unrelated service was changed. Do not change the daemon listener to a LAN address.
- Pairing QR initially returned 404 because `qrencode` was missing. APT simulation and exact package metadata were checked before installing only `qrencode` and `libqrencode4` from Debian Trixie arm64 (zero upgrades/removals; `ldconfig` trigger only). The endpoint now returns `image/png`; the owned Chromium kiosk was restarted with the same isolated profile to load the fixed QR.
- `/grid.html` and `/settings.html` serve successfully. `/ready` remains 503 because this standalone kiosk Chromium is not attached to the daemon's managed CDP runtime; direct UI/QR rendering is verified, provider/playback/control is not.
- Before stopping, verify each recorded PID belongs to `pitv-dev` and its executable resolves to the PiTV release, `/usr/bin/labwc`, or Chromium. Signal only the matching owned process. Rollback is not yet exercised: stop the owned Chromium/compositor and daemon, restore `/srv/pitv/current` to `/srv/pitv/previous`, then verify the old release. Keep the review instance available until the owner no longer needs it.

## Latest refresh — 2026-12-01

The following disconnected-display snapshot predates the owner reconnecting HDMI. The later [reconnection evidence](../evidence/shared-host-review-2026-12-01.md) records the current isolated kiosk session and its unverified visual/QR limitations.

- Local `main` is clean and synchronized at `87db970` (PR #98). `/srv/pitv/current` resolves to `/srv/pitv/releases/06ba4597`; the loopback daemon remains active as `pitv-dev`.
- `/grid.html` returns HTTP 200. HDMI-A-1 and HDMI-A-2 both report `disconnected`, and no PiTV Chromium or labwc process is running. Direct kiosk display review is blocked until a display is reconnected; do not start a display session without an attached display.
- `/api/pair/qr.png` currently returns 404. Pairing is closed in the latest recorded state, where 404 is expected. `qrencode` 4.1.1 is installed and rendered a PNG from a non-secret fixture; the output begins with the PNG signature. This verifies the renderer dependency only, not the active pairing endpoint, a phone scan, or displayed pixels.
- PR #93's QR fix is in the selected release: `grid.html` requests the PNG endpoint without a secret-bearing query string and presents a non-secret error when no QR image is available. Do not open pairing while the display is disconnected. HTTPS remains loopback-only pending trust qualification; do not expose the QR enrollment URL over LAN.
- `/ready` returns 503 because the daemon-managed browser is not running. This refresh did not alter host configuration or unrelated services. No provider playback, scan, rollback or physical kiosk verification is claimed.

## Regression fixtures
Compatible existing Chromium => no apt write; missing required => scoped simulated install; incompatible/unknown => reason and no mutation; optional missing => feature disabled; occupied CDP/profile/seat => isolated route or explicit blocker without touching foreign process; transitive apt upgrade/removal => stop plan; repeated deploy and rollback preserve unrelated state. CI runs planner tests. Actual on-Pi run is evidence only for the exercised revision/profile/workload. No release gate passed from staging or headless tests.
