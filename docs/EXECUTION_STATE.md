# PiTV execution checkpoint — roadmap v3

Repository evidence snapshot, not a replacement for GitHub issues. Reconcile with latest main and any local Codex ledger before resuming; preserve unpushed work. Planning admission remains satisfied; do not require a historic PR review or a new planning PR.

Implementation baseline inspected: main `10a9ae9fb23ff4de8a022bcd7b462ee49cf97948`. This checkpoint does not claim new source changes or hardware tests.

| Issue | Integration evidence | State / remaining |
|---|---|---|
| #4 | PR #71, commit 81f7ca3c | Merged; host tests reported PASS; Pi/mobile and OS autofill pending; document focus schema |
| #5 | PR #74, commit 1625bd21 | Merged; host persistence fault tests reported PASS; physical interruption and marker failure recovery pending |
| #6 | PR #73, commit 0c1ff835 | Merged; host Jellyfin state tests reported PASS; physical interruption and broader #27 engine distinct |
| #7 | PR #72, commit a08b2da2 | Merged; host Chromium recovery reported PASS; Pi timing pending; reuse recovery in #76 |

Keep all four issues open until their remaining criteria are genuinely satisfied. Do not reimplement merged changes. Re-run integrated tests and record actual evidence; no release gate accepted. No independently reproduced tests in this planning update. #3 baseline still open; owner reported SSH alias z-server available, actual connectivity/physical evidence must be verified by executor. Shared host safety rules apply.

## Next execution sequence
1. Recover local state; fetch main; independently verify integrated #4–#7 and API/traceability gaps. Start read-only #3 physical baseline and #56 platform inventory; hardware blockers only affect related evidence.
2. Next independent implementation: #8 unified catalog, #9 truthful input validation, #10 CI, #57 state specification. Prepare #53 comparative runtime benchmarks after platform inventory/baseline prerequisites; host feasibility while physical access pending.
3. #11 module boundaries; #12 protocol, #58/#65 TLS/identity, #14/#16/#17 security/input in dependency order. Integrated foundations #4–#7 can admit safe dependent host implementation if verified contract and risk assessment permit; no final physical acceptance waiver.
4. #53 candidate evidence → #75 runtime ADR → #76 manager → #22 browser-independent launcher. #23 web provider optimization, #24 memory policy and #77 native media evaluation/integration; coordinate remaining work per execution plan. Do not build a second supervisor or replace Chromium wholesale.
5. #44 verifies all 60 web MVP tickets including integrated but verification-pending foundations. #47 then #51 then #70. Optional #52 and #54 not blockers.

GitHub issue status authoritative. No active implementation PR was present in the inspected snapshot; no claim of local state visibility. Continue next eligible task, not another planning-only response.
