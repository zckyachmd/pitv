# Shared-host development deployment — #90

Status: target contract and owner-directed development lane; implementation and actual activation pending. Existing z-server is a Pi 4B 1GB Debian 13 ARM64 shared host, not a disposable appliance. PR #88 staged /srv/pitv/current; PR #89 observed existing Chromium executable and process, exact compatibility unknown. Do not run scripts/install.sh on this host: it is the legacy dedicated kiosk installer and changes global packages, boot, tty, hostname, network and browser policy.

## Read-only dependency plan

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

## Regression fixtures
Compatible existing Chromium => no apt write; missing required => scoped simulated install; incompatible/unknown => reason and no mutation; optional missing => feature disabled; occupied CDP/profile/seat => isolated route or explicit blocker without touching foreign process; transitive apt upgrade/removal => stop plan; repeated deploy and rollback preserve unrelated state. CI runs planner tests. Actual on-Pi run is evidence only for the exercised revision/profile/workload. No release gate passed from staging or headless tests.
