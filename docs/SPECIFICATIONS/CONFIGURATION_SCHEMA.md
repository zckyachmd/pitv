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
## Current Jellyfin file persistence (#6)

The daemon currently reads an unversioned Jellyfin file as revision 0, then writes schema version 1 with a positive increasing revision. It validates the candidate before writing and publishes the new value only after the same-directory replacement and directory sync succeed. Concurrent callers of this daemon are serialized. The cross-process configuration engine and OS apply/confirm workflow remain tracked by #27.

A `<config-path>.previous` file guards an interrupted transaction. Non-empty contents are the previous revision. An empty guard means the first transaction had no previous file. When the guard remains on restart, config reads and changes report HTTP 503 and prompt for local recovery. With PiTV stopped, preserve both files, validate the known-good revision or restore a trusted backup, then remove the guard and restart. If the previous revision did not exist, preserve the candidate for diagnosis and restore the unconfigured state. Check that Home remains available and verify config before trying another change.
