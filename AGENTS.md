# PiTV engineering instructions

Read docs/PRD.md, docs/SYSTEM_DESIGN.md, docs/AUDIT_AND_VALIDATION.md and docs/EXECUTION_PLAN.md first. Existing upstream docs describe baseline, not promised target. Roadmap #2 controls release order: web MVP -> native Wi-Fi mobile MVP -> BLE. Do not implement later scope early.

- Work one focused issue at a time; inspect current code and dependencies, establish regression test before broad refactor. Keep Go and Chromium unless measured evidence and an ADR justify change. Preserve MIT notices and upstream history.
- Pi 4B 1GB is mandatory. No extra permanent service, Node runtime, root daemon, arbitrary shell/UI flags, disabled sandbox, exposed CDP or insecure TLS/DNS fallback. Keep input hot path separate from slow management. Bound queues, timeouts, memory, logging and recovery.
- Treat remote/provider pages and LAN as untrusted. Never read/log focused values, credentials, enrollment secrets or keys. Least privilege for native input and repair. State writes must fail closed, verify and rollback; no unrelated host changes.
- Tests must distinguish static, simulated and physical. Record benchmark methodology, evidence and remaining gaps; no claim of hardware validation without actual hardware. Do not silently loosen targets. Report blockers honestly.
- Maintain PRD, ADRs, protocol/config specs and issue status when changing behavior. Include test commands/results, risk/rollback notes and dependencies in each PR. Do not close an issue without acceptance evidence.
