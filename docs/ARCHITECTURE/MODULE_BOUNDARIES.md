# Module boundaries — target contract

Status: proposed normative constraints; concrete package names subject to ADR in #11. See [system design](../SYSTEM_DESIGN.md). Do not rewrite the daemon wholesale.

| Domain | Owns | Must not own |
|---|---|---|
| Gateway/session | transport adapters, identity, authorization, lease/epoch, size/rate limits | OS mutation, browser operations |
| Input | typed commands, bounded queue, coalescing/barriers, backend outcomes | Doctor, blocking status queries |
| Runtime/provider | hybrid runtime lifecycle, provider-specific CDP, app registry, capability/fallback | credentials from DOM, global config |
| Config | schema/revisions, desired/effective, journal, operation lock | direct shell or UI rendering |
| Platform | small typed Linux adapters (uinput, KMS, audio, network, services) | authorization decisions |
| Lifecycle | install/update/rollback/uninstall/backup orchestration | unowned host files |
| Doctor/repair | read-only checks, allowlisted repair plans, verification | unrestricted privileged execution |
| UI/CLI | presentation, validated requests, local recovery | independent persistence or privileged business logic |

Dependencies point inward toward contracts, not from input to UI or management. Shared internal modules for CLI and daemon; local CLI must work without daemon. On-demand helper is a separate privilege boundary, not an always-on root daemon. Use interfaces at actual I/O boundaries, not abstractions for every type. Operation locks coordinate across processes. Keep one owner for hybrid runtime lifecycle and systemd supervision; reuse #7 Chromium recovery. Test import cycles, mocks of platform errors, concurrent operations and before/after resource usage. Preserve existing behavior through small reviewable changes; #11 owns concrete layout and ADR, #57 owns state definitions.

v3: see [runtime routing](RUNTIME_ROUTING.md). Go runtime manager (#76) owns one active foreground backend; launcher/native-media/web adapters own specific start/stop/readiness/input behavior. #75 ADR defines minimal typed contract; do not create parallel supervisors, new permanent browser service or duplicated configuration engine.

## Implemented extraction checkpoint (#11)

The server-side provider ID allowlist and launch policy live in
`internal/providers`. It owns immutable provider metadata and deterministic ID
enumeration; `daemon.Supervisor` still owns launch, CDP, profile, recovery and
input-profile changes. The package has no dependency on the daemon, platform, or
UI. This is one bounded extraction, not completion of the planned module map.
