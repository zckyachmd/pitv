# Configuration contract

Status: target schema semantics; #27 owns concrete versioned JSON/API and generated fixtures. No arbitrary command, flags or unknown key passthrough.

Each setting declares key, type, schema version, constraints, capability predicate, required role, secret flag, restart/confirmation requirements, scope and ownership. Read result returns desired, effective, supported, reason, status, revision and pending operation ID. Secret values are write-only and redacted; reads expose configured/not configured. Unsupported values not silently accepted. UI and CLI share validation and engine.

Transaction: validate role/capability/revision -> plan -> lock (cross-process) -> journal/snapshot -> apply adapter -> read-back -> verify -> commit durable revision or rollback. Network, DNS, display and TLS require explicit confirmation deadline where appropriate; local recovery if access lost. Persist enough journal for restart recovery, use monotonic timers within process and conservative safe expiry after reboot. Distinguish applied/pending/restart_required/failed/rollback_failed/conflict/unsupported. No success if effective state not verified. Reject stale revision, overlapping mutations, invalid inputs, insufficient disk space. Preserve unowned or externally modified settings; report conflict. Backups carry schema version and migration path.

| Slice | Owner |
|---|---|
| Shell, schema forms, status, authorization | #28 |
| General/appearance/catalog/browser/performance | #64 |
| Network/DNS | #66 |
| Display/audio/input | #67 |
| Security/maintenance | #68 |

DNS: system or explicit custom resolver, filtering presets/external Pi-hole/AdGuard Home, browser vs device scope; verified Chromium DoH capability; strict encrypted policy no silent downgrade; local names and route rollback. DNS is not guaranteed YouTube ad blocking. Do not add DNS server. Test invalid resolver, network timeout, DNS policy failure, concurrent UI/CLI/repair, disk full, restart, unsupported hardware. 