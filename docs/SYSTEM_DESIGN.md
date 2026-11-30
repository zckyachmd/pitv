# PiTV — Target system design

Target plan; existing upstream behavior is documented in ARCHITECTURE.md/API.md until implementation changes. PRD is normative for scope.

## Topology
```mermaid
flowchart TD
  W[Web remote / admin UI] <-->|Trusted HTTPS/WSS| G[Go authenticated gateway]
  G --> I[Bounded input plane]
  G --> C[Async control plane]
  I --> U[Restricted uinput backend]
  I --> D[CDP fallback / text]
  C --> B[Hybrid runtime manager / provider registry]
  C --> E[Config / Doctor / repair engine]
  E --> H[Restricted on-demand privilege helper]
  B --> L[Lightweight local launcher]
  B --> M[Qualified native media]
  B --> W2[Compatible web engine / Chromium]
  L --> K[labwc / KMS]
  M --> K
  W2 --> K
  U --> K
  E --> A[PipeWire / NetworkManager / DNS / systemd]
  CLI[Local CLI] --> E
```
One Go modular daemon and on-demand CLI/helper. Shared internal logic; no extra always-on DNS, frontend or telemetry server. Static web assets built in CI. Core transport interface independent of web so native Wi-Fi and BLE can be admitted later. Systemd owns process lifecycle; bounded retries, no overlapping supervisors.

## Input and protocol
Versioned messages, bounded lengths/rates/queues and finite validated numbers. Authenticate session with approved standard cryptography; bind to device, epoch, sequence and route. Keep baseline signed WSS until a reviewed alternative passes security/latency gates. No bespoke crypto. Separate input dispatch from CDP focus/state and slow control jobs. Coalesce relative movement without dropping net displacement within valid bounds; click/release barrier flushes relevant prior movement, never allow continuous motion to starve discrete commands. Key-down/up, repeat, reset on blur/disconnect/lease expiry; do not replay stale pointer or click. Define acceptance vs applied vs rejected outcomes; an ack is not proof of visible rendering. One active controller lease, administrator actions separate. On failover invalidate old epoch and reset held inputs; no silent insecure downgrade. Browser-specific text via CDP; never read/echo input values. Deterministic local launcher focus; provider-specific native navigation or bounded spatial fallback. uinput restricted via dedicated virtual-device permission; no arbitrary keyboard injection outside kiosk policy.

## Trust and privilege
TLS 1.3 preferred, >=1.2 if required; valid SAN/time/chain and hostname. Private CA setup requires authenticated out-of-band verification and explicit client trust; custom cert or public CA for owner domain (DNS challenge optional), never bypass warnings. Keep keys restricted, support expiry/rotation/recovery; certificate changes staged and confirmed. No public exposure by default. Web origin and Host allowlist, CSRF, DNS-rebinding defense, session expiration, revocation, replay checks and rate/size limits. QR carries short-lived single-use enrollment secret and trusted identity bootstrap; never log QR/token. No password values in state/logs, no arbitrary CDP/shell/flags. Loopback not sufficient for privileged endpoints accessed by provider pages: separate trusted launcher origin/API, strict origin/host/token authorization and deny untrusted provider access. CDP local-only with narrow origin policy. Daemon unprivileged; helper on-demand, fixed allowlisted operations, authenticated local IPC, scoped permissions. Backups contain sensitive state: access restrictions, explicit opt-in for secrets, never support-bundle them.

## Configuration and DNS
Schema-versioned desired/effective values, capability registry, validation, ownership, operation lock, apply/read-back/verify, durable atomic persistence and rollback journal. Distinguish unsupported, pending reboot, failed, applied. UI and CLI use same engine; admin-only privileged operations. Network/DNS/TLS/display change transaction with timeout, preserve old access and rollback even after daemon restart. Browser DoH via verified managed policy; device scope via supported OS resolver/network manager. Show active resolver, filtering/strict mode and reachability; preserve LAN name resolution; no silent plaintext fallback in strict mode. Presets are configuration data, not a bundled DNS proxy. Custom provider URL allowlist/validation and redirect/DNS checks; block unsafe local privileged destinations while allowing explicitly configured local media hosts.

## Runtime and UI
Browser-independent default Home, settings, pairing and recovery; Chromium only when needed by compatible web providers, with exclusive foreground runtime ownership. Use hardware decode evidence, no insecure flags. Profile resolution/refresh separately from playback codec. Resource-aware recovery based on measured pressure; zram proof before default. Native cursor candidate via labwc; CDP fallback. TV local UI toolkit selected via #53/#75, not dependent on Chromium; phone web UI TypeScript/static build, shared JSON semantic tokens with platform-specific components. Explicit focus graph, high contrast, reduced motion, touch targets, accessibility, device status. Remote haptic feedback is local and distinct from applied result. Offline Home and actionable provider fallback. Unified catalog routes TV and remote through same policy.

## Lifecycle
Proposed /usr/local/bin/pitv entry point, /opt/pitv/releases/<version> with current/previous, /etc/pitv config and ownership manifest, /var/lib/pitv persistent state, /var/cache/pitv disposable cache, /run/pitv IPC. System journal bounded. CLI/installer must work when daemon is dead. Verified bootstrap trust root independent of artifact checksum; signed release manifest, ARM64 artifact and version metadata. Stage then atomically switch, verify health, rollback binary AND compatible state; lock lifecycle operations, resume/rollback after interruption. Uninstall default preserves user state, purge explicit, restore only owned unchanged config, never blindly autoremove or stop unrelated services. Dedicated/shared profiles; shared avoids global boot/DNS/hostname changes by default. Doctor status READY/DEGRADED/BLOCKED/AWAITING_HARDWARE; do not claim actual audio from card enumeration alone. Repair classify diagnostic-only, safe automatic, reversible, approval-required, manual; verify or rollback, backoff/circuit breaker. Local recovery even if web/TLS/display broken.

## ADR gates
Before implementation: module boundaries, protocol/session trust, private CA bootstrap and rotation, native input privileges, network transaction, signed release trust and rollback. Before v0.2: React Native dependency/license/security feasibility and platform network permissions. Before v0.3: BLE authenticated encryption, MTU/fragmentation/flow control, reliable ordered discrete vs coalesced motion, radio coexistence, transport lease and revocation. BLE is not inherently faster. Benchmark native WSS before selecting another LAN transport.

## Refinement v2 — contract index
Read [module boundaries](ARCHITECTURE/MODULE_BOUNDARIES.md), [state model](ARCHITECTURE/STATE_MODEL.md), [privilege model](ARCHITECTURE/PRIVILEGE_MODEL.md), [remote protocol](SPECIFICATIONS/REMOTE_PROTOCOL.md), [configuration schema](SPECIFICATIONS/CONFIGURATION_SCHEMA.md), [TLS/pairing](SPECIFICATIONS/TLS_AND_PAIRING.md), [CLI](SPECIFICATIONS/CLI_CONTRACT.md), and [lifecycle](SPECIFICATIONS/LIFECYCLE_CONTRACT.md). These define invariants and failure contracts; exact wire formats, package versions, crypto/library choices and numeric limits remain owning-issue ADR decisions. Maintain one source of truth for config and independent state domains. See [ADR index](ADR/README.md), [design](DESIGN/DESIGN_SYSTEM.md), [operations](OPERATIONS/OPERATIONS_PLAN.md) and [benchmark](PERFORMANCE/BENCHMARK_PROTOCOL.md).

## Roadmap v3 runtime contract
[Runtime routing](ARCHITECTURE/RUNTIME_ROUTING.md) is normative for the hybrid target. #53 comparative research precedes #75 ADR, #76 common lifecycle, and #22 launcher. #23 optimizes provider-only Chromium; #24 measures peak switching and Home without browser; #77 evaluates native local-media. Reuse #7 merged recovery, do not introduce a second supervisor. Keep one foreground owner, release inputs on switch, reap prior browser, preserve profile, return to independent Home on failure. Secure remote/configuration and release admission remain unchanged. No candidate engine or toolkit has been selected or physically validated yet.
