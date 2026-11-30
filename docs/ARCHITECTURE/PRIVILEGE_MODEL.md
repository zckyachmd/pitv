# Privilege and trust boundaries

Target specification for #15, #16, #39. LAN and provider content are untrusted. No public-facing listener by default; HTTPS/WSS with validated trust. Distinguish controller, admin and local OS operator. Controller can navigate/input and permitted media operations; cannot change certificates, network, repair, update, permissions or device ownership. Admin may request allowlisted management operations, not arbitrary shell. Local operator can use explicit sudo CLI for install/uninstall/purge and recovery. Admin approval does not imply root daemon.

- Trusted launcher/API origin separated from untrusted browser pages. Host/Origin/CSRF/session validation and DNS rebinding protections; loopback alone is not trust. Test provider-origin attacks and redirect to sensitive local service; explicitly allowed media hosts remain possible.
- CDP loopback only, restricted access/origin. Never expose raw CDP to remote. Keep Chromium sandbox. Review credential store and isolate browser profile from helper.
- Native input is restricted to dedicated virtual devices and kiosk session/seat; prove actual isolation, otherwise keep safer CDP fallback. Do not grant broad input-reading rights.
- Privileged helper invoked on demand through authenticated local IPC or reviewed system policy. Fixed operation IDs, typed parameters, path allowlists, caller authorization and least privilege. No shell interpolation, arbitrary file writes or unbounded command execution. Failure denies operation.
- Secret minimization: never echo field values, QR secret, session/key material or Wi-Fi password; redact logs/support bundles. Backup sensitive state only explicit opt-in with protection.

Negative tests: controller calls admin, provider calls loopback, forged helper IPC, malformed paths, revoked credentials, kiosk escape, unavailable permission. Threat model and ADR must be approved before privilege expansion. 