# Appliance state and readiness contract

Status: proposed baseline; #57 finalizes transition fixtures before #11 implementation.

Independent domains, no single enum representing all combinations:

| Domain | States (illustrative) | Owner |
|---|---|---|
| Lifecycle | uninstalled, installing, initializing, running, updating, uninstalling, recovering | lifecycle |
| Browser | stopped, starting, ready, hung, recovering, failed | supervisor |
| Display | unknown, disconnected, connected, usable, unsupported | display adapter |
| Audio | unknown, unavailable, ready, muted, recovering | audio adapter |
| Remote | unpaired, paired_disconnected, authenticated, active_controller | session/lease |
| Security | unknown, clock_invalid, trust_pending, valid, expiring, invalid | TLS/auth |
| Configuration | applied, pending, verifying, rolling_back, failed, conflict | config engine |
| Resources | unknown, normal, pressured, critical | health |

Each transition records reason code, timestamp/monotonic elapsed where appropriate, operation ID and prior/new state. State update events are bounded and sanitized. A process alive is not browser ready; connected HDMI is not audible output; unverified physical evidence stays unknown. Readiness aggregate: READY only when required capabilities verified; DEGRADED when noncritical capability unavailable but safe core usable; BLOCKED when critical safety/config/auth fails; AWAITING_HARDWARE for unverified physical checks. Report machine-readable per-domain reasons. During update or rollback expose operation state instead of falsely claiming ready. Exact per-profile required capability list in #56/#57.

| Event | Transition/invariant |
|---|---|
| CDP lost while browser alive | browser recovering; bounded reattach or safe mode; no infinite skip |
| HDMI removed | display disconnected; audio unavailable/recovering; local control remains |
| TLS expired / invalid clock | security blocked; no plaintext; local recovery path |
| Disconnect/revoke/lease expiry | release all held inputs; old epoch invalid |
| Apply fails/timeout/reboot | recover journal, rollback known-good or explicit blocked |
| Repeated failures | circuit breaker; local actionable recovery, no restart storm |

Test event ordering, duplicates, shutdown, unknown capability and races; verify state read-back in TV, web and CLI. No hardware-ready inference from mocks.

## Runtime state domain (v3)
Represent desired/active runtime identity (local Home, native media, web provider), generation, stopped/starting/ready/recovering/failed, owner and readiness reason. Browser stopped while local Home is active is healthy, not degraded. Switch invalidates stale input and operations; release held keys before ownership change. Provider failure returns to independent Home; do not reset unrelated state domains. #57 defines fixtures, #76 implements transition and recovery.
