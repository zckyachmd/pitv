# Design system and interaction contract

Planning baseline for #21; implementation and visual review pending. TV is 10-foot focus-driven; phone web is touch-first, responsive, accessible. Share semantic design tokens (color, typography, spacing, radius, focus, motion) via versioned JSON; separate TV/mobile component variants. Prefer static HTML/CSS/JS or equivalently light build artifacts; no Node runtime on Pi. Measure animations; avoid expensive effects by default, honor reduced motion. Focus ring always visible, readable contrast (WCAG 2.2 AA where applicable), touch targets and screen-reader labels; keyboard-only TV navigation.

## Screen inventory
| TV | Web remote/admin |
|---|---|
| Home / app catalog / favorites | D-pad / trackpad / keyboard |
| App launch / loading / unavailable / fallback | App picker / current app / volume |
| Pairing / trust status / recovery | First-run trust / pairing / device selection |
| Quick settings / audio / display | Settings shell: general, network/DNS, display/audio/input, apps/browser/performance, security/maintenance |
| Device health / offline / error | Doctor / operation progress / failure / rollback |
| Safe mode / update state | Backup, update, restart, support export |

Focus graph: stable IDs, explicit neighbors, modal traps, focus restoration on Back/Home, no double activation. Pointer mode and D-pad mode switch deliberately; hold/repeat and cancellation tested. Web touch preserves fractional deltas and supports IME; local feedback differs from applied acknowledgement. Status must distinguish pending, unsupported, rejected, unknown, ready, degraded and blocked. No sensitive field echoes. Long tasks show progress/timeout and cancellation policy without blocking input.

#21 finalizes tokens, component examples, screen IDs, focus graph and visual acceptance at 720p/1080p and phone viewport. #20/#22 implement remote/launcher, #28 shared settings and #64/#66/#67/#68 domain slices; #69 qualifies actual mobile browsers. Native mobile design reuses tokens after web MVP only.