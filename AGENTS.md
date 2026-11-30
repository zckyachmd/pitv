# PiTV engineering instructions

Read docs/PRD.md, docs/SYSTEM_DESIGN.md, docs/AUDIT_AND_VALIDATION.md and docs/EXECUTION_PLAN.md first. Existing upstream docs describe baseline, not promised target. Roadmap #2 controls release order: web MVP -> native Wi-Fi mobile MVP -> BLE. Do not implement later scope early.

- Work one focused issue at a time; inspect current code and dependencies, establish regression test before broad refactor. Keep Go and Chromium unless measured evidence and an ADR justify change. Preserve MIT notices and upstream history.
- Pi 4B 1GB is mandatory. No extra permanent service, Node runtime, root daemon, arbitrary shell/UI flags, disabled sandbox, exposed CDP or insecure TLS/DNS fallback. Keep input hot path separate from slow management. Bound queues, timeouts, memory, logging and recovery.
- Treat remote/provider pages and LAN as untrusted. Never read/log focused values, credentials, enrollment secrets or keys. Least privilege for native input and repair. State writes must fail closed, verify and rollback; no unrelated host changes.
- Tests must distinguish static, simulated and physical. Record benchmark methodology, evidence and remaining gaps; no claim of hardware validation without actual hardware. Do not silently loosen targets. Report blockers honestly.
- Maintain PRD, ADRs, protocol/config specs and issue status when changing behavior. Include test commands/results, risk/rollback notes and dependencies in each PR. Do not close an issue without acceptance evidence.

## Refinement v2 execution rules
- Read docs/TRACEABILITY.md, docs/PERFORMANCE/BENCHMARK_PROTOCOL.md, relevant docs/ARCHITECTURE/, docs/SPECIFICATIONS/, docs/DESIGN/ and docs/ADR/ before related implementation. These are target contracts; concrete unapproved choices need owning-ticket ADR, not invention. Existing issue Refinement v2 supersedes overlapping old scope.
- Prioritize Critical, High, Normal, Low independently of release membership. Use actual linked dependency graph. Start #3–#10, #56/#57; do not postpone critical security fixes if baseline hardware is unavailable. #44 gates all web work, #47 native Wi-Fi, #51 BLE, #70 production. No early mobile/BLE.
- Before work: verify branch/issue scope, dependency acceptance, test baseline and failure/rollback plan. After: record PR/commit, commands, actual vs expected, evidence type, hardware versions, test outcomes and blockers; update requirement traceability. Never close blocked or unverified tickets; never silently loosen performance budgets.
- Do not run destructive tests, alter network/boot/global DNS, purge, install or stop unrelated services on the owner's shared host without explicit authorization. Use isolated/disposable fixtures; safe read-only evidence is distinct from hardware acceptance. No secrets in public issues or logs.
