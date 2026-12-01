# Architecture decision records

The PRD fixes release scope, but implementation choices requiring evidence stay undecided until the owning ticket records an ADR. Do not assume these decisions are approved.

| Decision | Owner | Prerequisite |
|---|---|---|
| Supported platform/dependency matrix | #56 | inventory |
| Module/state boundaries | #11/#57 | baseline and regression fixes |
| Versioned protocol/session and delivery semantics | #12/#14/#60 | threat model, input measurements |
| TLS bootstrap, key custody, rotation | #58 | platform/state contracts |
| Native input and privilege boundary | #16/#18 | threat model, hardware proof |
| Config transactions and network rollback | #27/#29 | persistence and privilege contracts |
| Hybrid runtime/toolkit and route selection | #75 | #53 comparative evidence and module/catalog contracts |
| Chromium provider profile and zram | #23/#24 | measured baseline and #75 |
| Native media route or fallback | #77 | native/media compatibility and physical evidence |
| Release signing, rotation and downgrade | #35/#36 | CI, lifecycle contract |
| Native Wi-Fi framework/transport | #45 | #44 accepted |
| BLE security/GATT/route selection | #48 | #47 accepted |

ADR template: context; constraints; alternatives; evidence and measurement; decision; security/resource/maintenance consequences; rollback; acceptance criteria; status (proposed/accepted/superseded); related issues. No silently relaxed budget or change of release scope; require owner-reviewed evidence for consequential deviations.

## Recorded decisions

- [ADR 0001: Local HTTPS/WSS trust bootstrap](0001-local-tls-trust.md) —
  accepted for v0.1 implementation under #58; physical mobile and failure-path
  qualification remains open.
