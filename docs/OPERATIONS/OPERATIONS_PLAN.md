# Operations and recovery plan

Target documentation, not runnable instructions for unimplemented CLI. See [CLI contract](../SPECIFICATIONS/CLI_CONTRACT.md) and [lifecycle](../SPECIFICATIONS/LIFECYCLE_CONTRACT.md).

| Runbook | Owner | Required coverage |
|---|---|---|
| Supported platform | #56 | [Compatibility matrix](../PLATFORM_COMPATIBILITY.md); OS image/version, arch, kernel, display/audio packages, storage, dependencies, upgrade compatibility, dedicated/shared |
| Shared-host development | #90 | [Dependency reuse and isolated development deployment](SHARED_HOST_DEVELOPMENT.md); test while MVP progresses; not production acceptance |
| Installation | #34 | verify release key/artifact, dry-run, profiles, preflight, actual trust setup, local recovery, readiness |
| Legacy migration | #61 | inventory upstream install, backup compatible config/browser state, conflicts, explicit re-pair/retrust if needed, disposable test |
| TLS onboarding | #58/#59/#65 | trusted root or custom cert, client OS steps, hostname/time, QR, lost-controller/expired cert recovery |
| Update/rollback | #35/#36/#62 | signed manifest, storage, interrupted activation, state compatibility, local rollback, downgrade policy |
| Uninstall | #37 | ownership restoration, preserve data default, explicit purge, shared dependencies |
| Recovery | #38/#39/#40/#42 | read-only Doctor, safe repairs, local CLI when browser/daemon/TLS unavailable, backup/restore |
| Storage | #63 | free-space and read-only detection, bounded cache/log/release retention |
| Release support | #70 | supported matrix, limitations, security reporting and regression/upgrade docs |

Use only owned resources and explicit approvals for destructive/global changes. No cloud requirement, plaintext fallback, broad shell interface or blind package cleanup. Never use the existing shared host as destructive test fixture. Each owner updates its runbook with verified commands, supported versions, expected output and error recovery before issue closure. Examples remain labeled proposed until implemented.

v3: document selected runtime packages and per-provider route in platform/install runbooks; optional candidate engines must not be installed by default. Doctor distinguishes inactive Chromium from failed required backend. Test Home→web→Home cleanup, browser profile preservation, native media/fallback and safe recovery. #53/#75/#76/#77 and #44 own evidence; no new host authorization implied.
