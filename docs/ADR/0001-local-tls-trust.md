# ADR 0001: Local HTTPS/WSS trust bootstrap

- Status: accepted for v0.1 implementation, subject to the device acceptance
  tests below
- Issue: [#58](https://github.com/zckyachmd/pitv/issues/58)
- Related: #13, #59, #65, #69
- Date: 2026-12-01

## Context

The v0.1 phone remote requires HTTPS/WSS for browser WebCrypto and must not
teach users to dismiss a certificate warning. Private-LAN and offline installs
must work without exposing a service to the public Internet. Trust must survive
IP changes and be recoverable when a certificate expires or a clock is wrong.

## Constraints

- Validate the full certificate chain, hostname/SAN, validity period, and
  system clock. TLS 1.3 is preferred; TLS 1.2 is the minimum compatibility
  level.
- Never send pairing or recovery secrets over HTTP, an untrusted origin, or a
  certificate-warning page. No warning click-through, plaintext control, or
  validation bypass.
- The onboarding/recovery path remains available locally when remote trust
  fails. Do not require cloud, BLE, or public DNS.
- Keep the service unprivileged and do not expose keys in logs, command lines,
  QR payloads, backups, or support bundles.

## Alternatives

1. Publicly trusted certificate for an owner-controlled hostname. This gives
   familiar browser trust but depends on owner DNS and certificate issuance;
   it remains optional and does not require public service exposure.
2. A self-signed server leaf accepted through a browser warning. Rejected:
   warnings do not establish a repeatable trusted identity and train users to
   bypass the exact check that protects pairing secrets.
3. A device-local private CA, with its public root transferred through a
   physically verified local path and explicitly trusted on the phone. Chosen
   for offline/private networks, alongside option 1 as an owner-managed mode.

## Decision

Support two deployment modes:

1. **Local/private mode (default for offline installs):** generate a stable
   device identity and a private CA. Issue a server certificate whose SAN
   matches the stable, collision-resistant device hostname. Show the root
   SHA-256 fingerprint on the physically controlled TV/local recovery screen.
   Transfer only the public root certificate to the phone, then require the
   owner to compare the certificate fingerprint with that local display before
   installing trust. A LAN-delivered file or QR is only a transport; it is not
   trusted until this independent comparison succeeds. The Pi's hostname must
   not be a shared literal such as `pitv.local`.
2. **Owner-certificate mode:** accept a certificate and private key supplied
   by the owner for a hostname they control. Require a matching SAN and a valid
   chain; do not generate a warning-bypass path. Public CA issuance may use
   DNS validation without opening inbound Internet access.

The daemon keeps private key material readable only by its service account
(mode `0600`), excludes it from logs/QRs/support bundles, and makes backups
explicitly opt in. A compromised Pi can compromise its local CA; recovery then
requires rotating the CA and reinstalling trust on each controller. Leaf
renewal occurs before expiry without changing the root. CA rotation is an
explicit, locally confirmed operation with a recovery window; the previous
certificate remains available only until the new trust is confirmed.

Before pairing, the phone must open the exact stable hostname and complete
normal browser validation. Only then may the TV show a short-lived,
single-use enrollment QR. The QR secret is never rendered by an HTTP page.
Invalid clock, wrong hostname, untrusted root, or expiry blocks remote access
and displays a local recovery instruction. There is no HTTP fallback.

## Platform walkthrough and failure handling

1. On the TV/local recovery screen, open trust setup and record the full root
   SHA-256 fingerprint. Export the public root certificate without any pairing
   token or private key.
2. On iOS, install the certificate profile, then explicitly enable its root
   trust under **Settings → General → About → Certificate Trust Settings**.
   Reopen the exact device hostname in Safari and confirm that Safari reports a
   valid connection before requesting the pairing QR.
3. On Android, install the root certificate using the OS certificate flow,
   reopen the exact hostname in Chrome, and require a clean chain/hostname
   result before pairing. Android and Chrome versions must be recorded during
   qualification; installed user CAs are not assumed trusted by every app or
   browser configuration.
4. Wrong root, wrong hostname, expired leaf, or invalid clock must fail closed.
   The remote offers no continue/ignore action. Use the local recovery screen
   to inspect the fingerprint, correct time/identity, or rotate the certificate.
5. After rotation, confirm the new fingerprint locally and repeat trust
   installation before the old certificate expires. Revoke old pairing
   sessions if trust identity was compromised.

This is the required flow, not evidence that it has passed on physical iOS or
Android devices. Do not close #58 until both platforms and all failure cases
have been executed.

## Consequences and rollback

- Offline use is supported but requires deliberate root installation and
  fingerprint comparison. Owner-provided certificates avoid local-root setup
  but require the owner to manage renewal and DNS identity.
- iOS manual certificate installation requires an explicit trust step.
  Android/Chrome user-CA behavior is a qualification item, not an assumption.
- Root loss/compromise requires re-trusting each controller; there is no silent
  re-enrollment or insecure fallback.
- Rollback of #13 may restore the previous valid leaf/configuration. If trust
  itself is compromised, keep the remote blocked until a locally confirmed
  rotation completes; never roll back to an expired or untrusted certificate.

## Acceptance evidence

Required before closing #58: real iOS Safari and Android Chrome fresh install;
wrong-root, wrong-SAN, expired-certificate and invalid-clock failures; IP change
with stable hostname; hostname collision; root/leaf rotation and local recovery;
and confirmation that secrets are unavailable before trust. Each run records
OS/browser versions and sanitized expected/actual results. No physical
acceptance is claimed by this ADR.

## Sources

- [Apple: trust manually installed certificate profiles](https://support.apple.com/en-ie/102390)
- [Apple deployment: certificate management](https://support.apple.com/en-au/guide/deployment/depb5eff8914/web)
- [Android: secure network communication](https://developer.android.com/privacy-and-security/security-best-practices)
- [Android: user CA installation behavior](https://developer.android.com/reference/android/app/admin/DevicePolicyManager#installCaCert(android.app.admin.DeviceAdminReceiver,byte[]))
