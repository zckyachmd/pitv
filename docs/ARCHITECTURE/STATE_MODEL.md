# Appliance state and readiness contract

Status: #57 specification candidate; transition fixtures and stable report codes are defined here for review. These are contracts, not claims that the API/UI/CLI implementation exists. #11 and the owning implementation issues wire them to runtime components.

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
| Runtime target (v3) | home, native_media, web_provider | runtime manager |
| Runtime lifecycle (v3) | stopped, starting, ready, recovering, failed | runtime manager |

Each transition records reason code, timestamp/monotonic elapsed where appropriate, operation ID and prior/new state. State update events are bounded and sanitized. A process alive is not browser ready; connected HDMI is not audible output; unverified physical evidence stays unknown. Readiness aggregate: READY only when required capabilities verified; DEGRADED when noncritical capability unavailable but safe core usable; BLOCKED when critical safety/config/auth fails; AWAITING_HARDWARE for unverified physical checks. Report machine-readable per-domain reasons. During update or rollback expose operation state instead of falsely claiming ready. Exact per-profile required capability list in #56/#57.

## Shared status contract

TV UI, remote API and CLI expose the same stable machine codes. Human wording may
change without changing a code. The versioned diagnostic representation is:

```json
{
  "schema_version": 1,
  "overall": "degraded",
  "domains": {
    "lifecycle": {"state": "running"},
    "runtime": {"state": "ready"},
    "browser": {"state": "stopped", "reason_code": "inactive_on_home"},
    "display": {"state": "usable", "reason_code": ""},
    "audio": {"state": "unavailable", "reason_code": "output_not_available"}
  },
  "operation": null
}
```

This shape is the target for `status` / `doctor --json` and UI/API status
consumers; it is not yet implemented. `overall` uses exactly `ready`,
`degraded`, `blocked`, or `awaiting_hardware`. Domain keys and state/reason
codes use lowercase `snake_case`; unknown observations use the literal `unknown`
and must not be inferred from process presence, mocks, or missing telemetry.
Reason codes are diagnostic identifiers, never free-form error text. Omit
unavailable measurements or use `unknown`; never encode them as zero. The
optional operation object carries an opaque correlation ID, state, and
generation, not an authorization token. Status serialization must omit secrets,
focused values, credentials, URLs containing user data, and raw provider errors.

Aggregate precedence is `blocked` > `awaiting_hardware` > `degraded` > `ready`.
Use `blocked` when a critical safety, trust, or state invariant fails. Use
`awaiting_hardware` when a required physical capability has not been observed or
the profile requires hardware evidence still marked unknown. Use `degraded`
when a safe core remains usable but an optional capability or provider is
unavailable. `ready` requires every capability required by the selected profile
to be verified. During a mutating operation, report the operation state; return
`degraded` only if the safe core remains available and `blocked` if it does not.

Transition events carry `domain`, `from`, `to`, stable `reason_code`, an opaque
`boot_id`, a per-boot monotonic `sequence`, and an optional operation correlation
ID. Events may include monotonic elapsed time for measurements, but wall-clock
time is not used to order events when the clock is invalid. A new boot resets
the sequence, expires remote controller leases, releases held input, and begins with
unobserved domains as `unknown` until re-checked. A stale event from an older
runtime generation or operation cannot overwrite current state. Equal-sequence
conflicts are rejected and surfaced as a diagnostic; they do not choose an
arbitrary winner.

| Event | Transition/invariant |
|---|---|
| CDP lost while browser alive | browser recovering; bounded reattach or safe mode; no infinite skip |
| HDMI removed | display disconnected; audio unavailable/recovering; local control remains |
| TLS expired / invalid clock | security blocked; no plaintext; local recovery path |
| Disconnect/revoke/lease expiry | release all held inputs; old epoch invalid |
| Apply fails/timeout/reboot | recover journal, rollback known-good or explicit blocked |
| Repeated failures | circuit breaker; local actionable recovery, no restart storm |

## Required transition fixtures for #57

These fixtures define expected contract behavior. They are specification
scenarios, not simulated or physical test results.

| Fixture | Ordered event(s) | Expected domains and readiness | Required invariant |
|---|---|---|---|
| Boot with unobserved hardware | reboot → initializing | lifecycle `initializing`; display/audio/resources `unknown`; `awaiting_hardware` | No prior-boot READY state is restored; remote leases and held inputs are cleared |
| HDMI disconnected | display probe → disconnected | display `disconnected`; TV profile `awaiting_hardware`; audio remains independently `unknown` until probed | Remote pairing/configuration state is not reset |
| Audio unavailable | audio probe → unavailable | audio `unavailable`; `degraded` when Home and control remain usable | Do not claim audible output from card/socket presence |
| Invalid clock or certificate | clock check → invalid; TLS check → invalid | security `clock_invalid` / `invalid`; `blocked` | No plaintext fallback; local recovery remains available |
| Active web provider hangs | browser heartbeat timeout → hung → recovering; bounded recovery fails | browser `failed`; runtime returns to Home `ready`; overall `degraded` | Stop and reap owned browser; Home does not depend on Chromium; preserve profile data |
| Update starts | install/update operation begins | lifecycle `updating`; operation `running`; overall `degraded` only while safe core remains available, otherwise `blocked` | Do not report READY during mutation; expose operation correlation ID |
| Update verification fails, rollback succeeds | verify → failed → rollback → verified previous version | lifecycle `recovering` then `running`; operation `rolled_back`; readiness recomputed from observed domains | State and binary return to the same known-good generation or remain blocked |
| Conflicting runtime completion | generation 8 starts; generation 9 becomes active; late generation 8 failure arrives | runtime remains generation 9 state; record a stale-event reason | Older operation cannot stop or overwrite the active runtime |
| Equal-order conflict | same domain and sequence has incompatible `to` states | retain last accepted state and emit `event_conflict`; readiness cannot improve | No arbitrary last-writer-wins behavior |

Test event ordering, duplicates, shutdown, unknown capability and races; verify state read-back in TV, web and CLI. No hardware-ready inference from mocks.

## Runtime state domain (v3)
Represent desired/active runtime identity (local Home, native media, web provider), generation, stopped/starting/ready/recovering/failed, owner and readiness reason. Browser stopped while local Home is active is healthy, not degraded. Switch invalidates stale input and operations; release held keys before ownership change. Provider failure returns to independent Home; do not reset unrelated state domains. #76 implements transition and recovery.
