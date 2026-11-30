# Remote protocol contract

Status: baseline semantics; wire format and exact limits selected by #12 ADR after #3 measurement. Web MVP uses HTTPS/WSS; keep upstream signed messages until reviewed secure session alternative passes. No custom crypto, plaintext fallback or early native/BLE.

| Event class | Required semantics |
|---|---|
| Relative pointer/scroll | bounded coalescing, preserve net displacement within valid limits; stale movement dropped by defined policy, not replayed after disconnect |
| D-pad/keyboard | ordered key down/up/repeat; local release on blur, expiry, disconnect or revoked lease |
| Click | ordering barrier for preceding relevant movement; never blindly retry ambiguous outcome |
| Text | bounded UTF-8 and IME composition, reliable authenticated transport; no read-back/logging |
| Home | prioritized recovery-capable control; explicit outcome |
| Management | async operation ID, progress, timeout/cancel policy; separate queue from input |
| State | sanitized bounded payload and frequency; no field values |

Session binds authenticated device, route, epoch, monotonic sequence, active lease. #60 owns arbitration: one active controller, explicit acquire/release/transfer, bounded heartbeat/expiry, old epoch rejected. Reset held keys on lease loss. Version negotiation, opcode list, frame length, number validation (finite and bounded), parser allocation limits, rate limits and stable error codes are mandatory; finalize concrete values in ADR and fixtures. Distinguish accepted (queued), applied (backend confirmed), rejected, unavailable and unknown (lost ack); applied is not visible display proof. No exactly-once promise across reconnect. Duplicate suppression only within bounded documented session policy. Never automatically retry uncertain click/key action.

Measure client event/encode/queue/send, server receipt/auth/dispatch and display response. Use synchronized clocks or external camera across devices; monotonic within each. Benchmark mixed input and large control traffic to decide logical channel/connection separation. Test malformed frames, limits, reordering/barriers, lost acknowledgement, repeat, Unicode, replay, wrap, reconnect and lease race. BLE later: #48 ADR covers MTU, fragment bounds, flow control, radio coexistence, secure route handoff; cannot be implemented before #47. 