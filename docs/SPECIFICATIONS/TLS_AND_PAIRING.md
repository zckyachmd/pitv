# TLS trust, identity and enrollment

Status: trust modes and failure policy decided in [ADR 0001](../ADR/0001-local-tls-trust.md). #58 remains open until actual iOS/Android bootstrap and failure-path evidence passes; #13 implements the accepted certificate lifecycle, #65 provides identity/clock readiness, and #59 owns first-run UX.

- Stable random device identity independent of IP; unique hostname and SAN, collision detection and address change handling. Verify wall clock, report unsynchronized state; monotonic intervals for lease/session. No certificate validation bypass for bad clock.
- Supported modes: device-local private CA with root fingerprint verified on the physical/local recovery display before installing the public root, or owner-provided certificate with a matching trusted hostname. Public CA domain/DNS challenge is optional; no requirement to expose the remote to the Internet. A delivered root file/QR is untrusted until its fingerprint is matched locally. Exact key custody and rotation are in ADR 0001.
- TLS 1.3 preferred; minimum 1.2 where compatibility requires. Validate chain/SAN/expiry. Restrict keys; staged rotation with rollback and local recovery. Expired/untrusted/wrong hostname blocks remote, not fallback.
- After trust established, physically displayed short-lived single-use QR enrollment bound to device identity. Pairing secret not logged or sent in insecure URL. Authenticate session and role; expire/revoke/limit; persist revoke across reboot. Lost-controller recovery requires local administrator or previously provisioned recovery credential; never reopen enrollment automatically.
- Controller lease #60; separate admin scope. CSRF/Origin/Host, replay/rate/size checks. Provider-to-local isolation #15.

Acceptance: real iOS Safari and Android Chrome fresh install, wrong root/SAN, expired cert, invalid clock, IP change/hostname collision, rotation/recovery, expired/used token and revoked device. No warning click-through. Web onboarding does not depend on BLE, captive insecure control or cloud.
