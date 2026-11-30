# PiTV engineering instructions

Read docs/PRD.md, docs/SYSTEM_DESIGN.md, docs/AUDIT_AND_VALIDATION.md and docs/EXECUTION_PLAN.md first. Existing upstream docs describe baseline, not promised target. Roadmap #2 controls release order: web MVP -> native Wi-Fi mobile MVP -> BLE. Do not implement later scope early.

- Work one focused issue at a time; inspect current code and dependencies, establish regression test before broad refactor. Keep Go; retain Chromium for compatible web providers until measured evidence and an ADR justify alternatives. Default Home is browser-independent under roadmap v3. Preserve MIT notices and upstream history.
- Pi 4B 1GB is mandatory. No extra permanent service, Node runtime, root daemon, arbitrary shell/UI flags, disabled sandbox, exposed CDP or insecure TLS/DNS fallback. Keep input hot path separate from slow management. Bound queues, timeouts, memory, logging and recovery.
- Treat remote/provider pages and LAN as untrusted. Never read/log focused values, credentials, enrollment secrets or keys. Least privilege for native input and repair. State writes must fail closed, verify and rollback; no unrelated host changes.
- Tests must distinguish static, simulated and physical. Record benchmark methodology, evidence and remaining gaps; no claim of hardware validation without actual hardware. Do not silently loosen targets. Report blockers honestly.
- Maintain PRD, ADRs, protocol/config specs and issue status when changing behavior. Include test commands/results, risk/rollback notes and dependencies in each PR. Do not close an issue without acceptance evidence.

## Refinement v2 execution rules
- Read docs/TRACEABILITY.md, docs/PERFORMANCE/BENCHMARK_PROTOCOL.md, relevant docs/ARCHITECTURE/, docs/SPECIFICATIONS/, docs/DESIGN/ and docs/ADR/ before related implementation. These are target contracts; concrete unapproved choices need owning-ticket ADR, not invention. Existing issue Refinement v2 supersedes overlapping old scope.
- Prioritize Critical, High, Normal, Low independently of release membership. Use actual linked dependency graph. Start #3–#10, #56/#57; do not postpone critical security fixes if baseline hardware is unavailable. #44 gates all web work, #47 native Wi-Fi, #51 BLE, #70 production. No early mobile/BLE.
- Before work: verify branch/issue scope, dependency acceptance, test baseline and failure/rollback plan. After: record PR/commit, commands, actual vs expected, evidence type, hardware versions, test outcomes and blockers; update requirement traceability. Never close blocked or unverified tickets; never silently loosen performance budgets.
- Do not run destructive tests, alter network/boot/global DNS, purge, install or stop unrelated services on the owner's shared host without explicit authorization. Use isolated/disposable fixtures; safe read-only evidence is distinct from hardware acceptance. No secrets in public issues or logs.

## Roadmap v3 — execution and runtime rules
- Read docs/EXECUTION_STATE.md and docs/ARCHITECTURE/RUNTIME_ROUTING.md. Planning admission is already satisfied on main; no historic review/new planning PR gate.
- #4–#7 merged: do not redo implementation; verify remaining criteria. Start independent #3/#8/#9/#10/#56/#57. Implementation admission differs from final acceptance: use merged #4–#7 contracts only after integrated host tests and risk assessment; keep physical tests pending. Safe host-only preparation may proceed while #3 physical baseline unavailable, but final performance decisions and qualification cannot. Other mandatory dependencies and release gates stay enforced. Do not close issues without complete evidence.
- Advance #53 comparative research before #75 runtime ADR, #76 common runtime manager and #22 default Home. #23 provider-only Chromium, #24 whole-appliance memory, #77 qualified native-media or explicit fallback. Stop Chromium on default Home/native media; one active foreground route, reuse merged recovery; no engine migration without evidence.
- #44 covers 60 web MVP tickets. #47/#51/#70 remain sequential. #52/#54 optional. No early native mobile/BLE. Keep security and shared-host authorization intact.
