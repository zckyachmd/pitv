# TLS trust, identity and enrollment

Status: proposed policy. #58 must decide and prove actual trust bootstrap before #13; #65 provides identity/clock readiness, #59 owns first-run UX.

- Stable random device identity independent of IP; unique hostname and SAN, collision detection and address change handling. Verify wall clock, report unsynchronized state; monotonic intervals for lease/session. No certificate validation bypass for bad clock.
- Two supported modes to qualify: private CA with explicitly verified out-of-band root distribution and user-installed trust on client OS; owner-provided public/custom trusted certificate and hostname. Public CA domain/DNS challenge optional; no requirement to expose remote to Internet. Root trust must not originate from an unauthenticated page carrying secrets. Document local CLI/TV verification and actual iOS/Android trust steps. Exact root/key custody and rotation in ADR.
- TLS 1.3 preferred; minimum 1.2 where compatibility requires. Validate chain/SAN/expiry. Restrict keys; staged rotation with rollback and local recovery. Expired/untrusted/wrong hostname blocks remote, not fallback.
- After trust established, physically displayed short-lived single-use QR enrollment bound to device identity. Pairing secret not logged or sent in insecure URL. Authenticate session and role; expire/revoke/limit; persist revoke across reboot. Lost-controller recovery requires local administrator or previously provisioned recovery credential; never reopen enrollment automatically.
- Controller lease #60; separate admin scope. CSRF/Origin/Host, replay/rate/size checks. Provider-to-local isolation #15.

Acceptance: real iOS Safari and Android Chrome fresh install, wrong root/SAN, expired cert, invalid clock, IP change/hostname collision, rotation/recovery, expired/used token and revoked device. No warning click-through. Web onboarding does not depend on BLE, captive insecure control or cloud. 