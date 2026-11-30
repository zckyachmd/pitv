# CLI contract

Status: proposed command surface, #33 finalizes syntax and JSON schema. Bootstrap from verified signed ARM64 release; no compiler on Pi. Local commands operate even when daemon/Chromium down.

| Command group | Required behavior |
|---|---|
| install [--profile dedicated/shared] [--dry-run] | preflight, ownership plan, verified install; explicit approval for sensitive host edits |
| uninstall [--purge] [--dry-run] | preserve state default; purge confirmation; owned resources only |
| update [--check] [--dry-run], rollback | verify release, stage/activate/verify or restore; explicit rollback authorization |
| start/stop/restart/status | managed service lifecycle; status per domain |
| doctor [subsystem] [--json], fix [--dry-run] | read-only diagnostics; safe repairs only by policy |
| config, backup, restore | versioned schema, validate/plan/apply; protect secrets and rollback |
| benchmark, logs, support-bundle | bounded, sanitized evidence; export explicit |
| version, help | deterministic offline metadata and usage |

Read-only commands never mutate host. Mutating operations report plan/operation ID, required privilege, results and actionable errors. Noninteractive mode must not silently approve destructive actions. Proposed stable exit categories: 0 success, 2 usage/validation, 3 unauthorized, 4 unsupported/blocked, 5 operation failed, 6 rollback failed; #33 ratifies exact codes, distinguish diagnostic degraded from execution error. JSON versioned schema; no secrets, stdout structured and stderr human diagnostics where appropriate. CLI and UI share engine; uninstall/purge CLI-only, local emergency recovery documented.

Test help, invalid args, missing privilege, JSON output, dry-run filesystem comparison, daemon down, operation conflict and rollback. 