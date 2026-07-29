package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"log"
	"math/big"
	"os"
	"sync"
	"time"
)

// Auth implements local, cloud-free device pairing and control authentication.
//
// Model (see SECURITY.md for the full threat model):
//   - Pairing is authorised out-of-band: a one-use, short-lived enrollment secret
//     is shown on the TV as a QR code and read by the phone's camera — it never
//     travels the network. The phone proves possession via an HMAC over a
//     server nonce, so the secret is never sent in cleartext and can't be replayed.
//   - Each phone generates a non-extractable ECDSA P-256 keypair. Only the PUBLIC
//     key is enrolled. The server therefore stores no secret material at rest —
//     strictly stronger than "hashed at rest".
//   - Control auth is challenge-response: the server verifies an ECDSA signature
//     over a fresh per-connection nonce. Every control message is individually
//     signed (session id + monotonic seq), giving integrity + replay protection
//     over plain WS without transport TLS. Confidentiality is explicitly NOT
//     provided at this layer — that is the documented transport decision.
type Auth struct {
	statePath string
	mu        sync.Mutex
	devices   map[string]*Device
	pending   map[string]*pendingEnroll
	nonces    map[string]*nonceEntry
	limiter   *limiter

	activeMu sync.Mutex
	active   map[string]map[*connHandle]struct{} // deviceId -> live authed conns

	// Pairing window (all guarded by mu). Pairing is OPEN when either no device
	// is enrolled yet (first-run bootstrap) or a paired phone opened an
	// "add a device" window. While open, the TV shows a rotating QR; cur* holds
	// the currently-displayed one-use token so repeated polls return a stable
	// code until it nears expiry, then it rotates (a photographed code dies fast).
	pairWindowExpiry time.Time
	curEnrollID      string
	curEnrollSecret  string // base64url
	curEnrollExpiry  time.Time
}

type Device struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	PubKey    string `json:"pubKey"` // base64url raw P-256 point (65 bytes) — NOT secret
	CreatedAt string `json:"createdAt"`
	LastSeen  string `json:"lastSeen"`
	Revoked   bool   `json:"revoked"`
}

type pendingEnroll struct {
	secret []byte
	expiry time.Time
	used   bool
}

type nonceEntry struct {
	nonce  string
	expiry time.Time
}

// connHandle lets Auth close a specific live connection on revocation.
type connHandle struct{ close func() }

func b64() *base64.Encoding { return base64.RawURLEncoding }

func randToken(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b
}

func NewAuth(statePath string) *Auth {
	a := &Auth{
		statePath: statePath,
		devices:   map[string]*Device{},
		pending:   map[string]*pendingEnroll{},
		nonces:    map[string]*nonceEntry{},
		limiter:   newLimiter(),
		active:    map[string]map[*connHandle]struct{}{},
	}
	a.load()
	return a
}

// ---- persistence (public keys only; nothing secret) -----------------------

func (a *Auth) load() {
	data, err := os.ReadFile(a.statePath)
	if err != nil {
		return
	}
	var list []*Device
	if json.Unmarshal(data, &list) == nil {
		for _, d := range list {
			a.devices[d.ID] = d
		}
	}
}

func (a *Auth) persistLocked() {
	list := make([]*Device, 0, len(a.devices))
	for _, d := range a.devices {
		list = append(list, d)
	}
	data, _ := json.MarshalIndent(list, "", "  ")
	tmp := a.statePath + ".tmp"
	if os.WriteFile(tmp, data, 0o600) == nil {
		os.Rename(tmp, a.statePath)
	}
}

// ---- pairing --------------------------------------------------------------

// NewPairing mints a one-use, short-lived enrollment credential. Caller is the
// local TV/console only (enforced by loopback check at the HTTP layer).
func (a *Auth) NewPairing(ttl time.Duration) (enrollID, enrollSecret string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.mintPairingLocked(ttl)
}

// mintPairingLocked mints a one-use enrollment credential. a.mu must be held.
func (a *Auth) mintPairingLocked(ttl time.Duration) (enrollID, enrollSecret string) {
	id := b64().EncodeToString(randToken(6))
	sec := randToken(32)
	a.pending[id] = &pendingEnroll{secret: sec, expiry: time.Now().Add(ttl)}
	a.gcLocked()
	return id, b64().EncodeToString(sec)
}

// activeDeviceCountLocked counts non-revoked enrolled devices. a.mu must be held.
func (a *Auth) activeDeviceCountLocked() int {
	n := 0
	for _, d := range a.devices {
		if !d.Revoked {
			n++
		}
	}
	return n
}

// OpenPairWindow opens an "add a device" pairing window. Called only for an
// already-authenticated paired phone, so a stranger can't reopen pairing once
// the box is set up.
func (a *Auth) OpenPairWindow(d time.Duration) {
	a.mu.Lock()
	a.pairWindowExpiry = time.Now().Add(d)
	a.mu.Unlock()
}

// PairState reports whether pairing is currently open and, if so, the live
// one-use enrollment credential to render as a QR. Open when no device is
// enrolled yet (first-run) OR an add-a-device window is active. The credential
// is stable across polls until it nears expiry, then rotates. Loopback callers
// only (the secret reaches the phone solely via the on-screen QR).
func (a *Auth) PairState(tokenTTL time.Duration) (active bool, enrollID, enrollSecret string, ttlSeconds, deviceCount int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	deviceCount = a.activeDeviceCountLocked()
	active = deviceCount == 0 || now.Before(a.pairWindowExpiry)
	ttlSeconds = int(tokenTTL.Seconds())
	if !active {
		a.curEnrollID, a.curEnrollSecret, a.curEnrollExpiry = "", "", time.Time{}
		return false, "", "", ttlSeconds, deviceCount
	}
	// (Re)mint when there's no live token or it's within 10s of expiry.
	if a.curEnrollID == "" || now.After(a.curEnrollExpiry.Add(-10*time.Second)) {
		a.curEnrollID, a.curEnrollSecret = a.mintPairingLocked(tokenTTL)
		a.curEnrollExpiry = now.Add(tokenTTL)
	}
	return true, a.curEnrollID, a.curEnrollSecret, ttlSeconds, deviceCount
}

// EnrollChallenge issues a one-use nonce for an active pairing.
func (a *Auth) EnrollChallenge(enrollID string) (string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.pending[enrollID]
	if p == nil || p.used || time.Now().After(p.expiry) {
		return "", false
	}
	nonce := b64().EncodeToString(randToken(24))
	a.nonces[enrollID] = &nonceEntry{nonce: nonce, expiry: time.Now().Add(60 * time.Second)}
	return nonce, true
}

// Enroll verifies the HMAC proof (possession of the QR secret) and, on success,
// registers the phone's PUBLIC key as a new device. Returns the new device id.
func (a *Auth) Enroll(enrollID, nonce, deviceName, pubKeyB64, proofB64 string) (string, string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	p := a.pending[enrollID]
	ne := a.nonces[enrollID]
	if p == nil || p.used || time.Now().After(p.expiry) {
		return "", "enrollment_invalid_or_expired"
	}
	if ne == nil || !constTimeEqStr(ne.nonce, nonce) || time.Now().After(ne.expiry) {
		return "", "bad_or_missing_challenge"
	}
	if raw, err := b64().DecodeString(pubKeyB64); err != nil || parseP256(raw) == nil {
		return "", "bad_pubkey"
	}
	if len(deviceName) == 0 || len(deviceName) > 40 {
		return "", "bad_name"
	}

	// proof = HMAC-SHA256(enrollSecret, "enroll|"+nonce+"|"+pubKey+"|"+name)
	proof, err := b64().DecodeString(proofB64)
	if err != nil {
		return "", "bad_proof"
	}
	mac := hmac.New(sha256.New, p.secret)
	mac.Write([]byte("enroll|" + nonce + "|" + pubKeyB64 + "|" + deviceName))
	if !hmac.Equal(proof, mac.Sum(nil)) {
		return "", "proof_mismatch"
	}

	p.used = true
	delete(a.nonces, enrollID)
	id := b64().EncodeToString(randToken(9))
	now := time.Now().UTC().Format(time.RFC3339)
	a.devices[id] = &Device{ID: id, Name: deviceName, PubKey: pubKeyB64, CreatedAt: now, LastSeen: now}
	a.persistLocked()
	// A device just paired → shut the pairing window immediately. First-run
	// locks after the first device; an add-a-device window is satisfied.
	a.pairWindowExpiry = time.Time{}
	a.curEnrollID, a.curEnrollSecret, a.curEnrollExpiry = "", "", time.Time{}
	return id, ""
}

// ---- control-channel auth -------------------------------------------------

// VerifySig checks an ECDSA-P256/SHA-256 signature (raw r||s, 64 bytes) over msg
// against the stored public key of a live (non-revoked) device.
func (a *Auth) VerifySig(deviceID, msg, sigB64 string) bool {
	a.mu.Lock()
	d := a.devices[deviceID]
	a.mu.Unlock()
	if d == nil || d.Revoked {
		return false
	}
	raw, err := b64().DecodeString(d.PubKey)
	if err != nil {
		return false
	}
	pub := parseP256(raw)
	if pub == nil {
		return false
	}
	sig, err := b64().DecodeString(sigB64)
	if err != nil || len(sig) != 64 {
		return false
	}
	r := new(big.Int).SetBytes(sig[:32])
	s := new(big.Int).SetBytes(sig[32:])
	h := sha256.Sum256([]byte(msg))
	return ecdsa.Verify(pub, h[:], r, s)
}

func (a *Auth) nameOf(deviceID string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if d := a.devices[deviceID]; d != nil {
		return d.Name
	}
	return ""
}

func (a *Auth) touch(deviceID string) {
	a.mu.Lock()
	if d := a.devices[deviceID]; d != nil {
		d.LastSeen = time.Now().UTC().Format(time.RFC3339)
	}
	a.mu.Unlock()
}

// ---- device management ----------------------------------------------------

func (a *Auth) List() []*Device {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]*Device, 0, len(a.devices))
	for _, d := range a.devices {
		cp := *d
		out = append(out, &cp)
	}
	return out
}

func (a *Auth) Revoke(deviceID string) bool {
	a.mu.Lock()
	d := a.devices[deviceID]
	if d == nil {
		a.mu.Unlock()
		return false
	}
	d.Revoked = true
	a.persistLocked()
	a.mu.Unlock()
	a.dropConns(deviceID) // kick any live sessions immediately
	return true
}

func (a *Auth) registerConn(deviceID string, h *connHandle) {
	a.activeMu.Lock()
	if a.active[deviceID] == nil {
		a.active[deviceID] = map[*connHandle]struct{}{}
	}
	a.active[deviceID][h] = struct{}{}
	a.activeMu.Unlock()
}

func (a *Auth) unregisterConn(deviceID string, h *connHandle) {
	a.activeMu.Lock()
	if m := a.active[deviceID]; m != nil {
		delete(m, h)
	}
	a.activeMu.Unlock()
}

func (a *Auth) dropConns(deviceID string) {
	a.activeMu.Lock()
	m := a.active[deviceID]
	handles := make([]*connHandle, 0, len(m))
	for h := range m {
		handles = append(handles, h)
	}
	delete(a.active, deviceID)
	a.activeMu.Unlock()
	for _, h := range handles {
		h.close()
	}
}

func (a *Auth) gcLocked() {
	now := time.Now()
	for id, p := range a.pending {
		if now.After(p.expiry) && !p.used {
			delete(a.pending, id)
		}
	}
	for id, n := range a.nonces {
		if now.After(n.expiry) {
			delete(a.nonces, id)
		}
	}
}

// ---- helpers --------------------------------------------------------------

func parseP256(raw []byte) *ecdsa.PublicKey {
	// Uncompressed point: 0x04 || X(32) || Y(32).
	if len(raw) != 65 || raw[0] != 0x04 {
		return nil
	}
	x, y := elliptic.Unmarshal(elliptic.P256(), raw)
	if x == nil {
		return nil
	}
	return &ecdsa.PublicKey{Curve: elliptic.P256(), X: x, Y: y}
}

func constTimeEqStr(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// ---- rate limiter (fixed window per key) ----------------------------------

type limiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
}
type bucket struct {
	count int
	reset time.Time
}

func newLimiter() *limiter { return &limiter{buckets: map[string]*bucket{}} }

// Allow returns false once `max` events for `key` occur within `window`.
func (l *limiter) Allow(key string, max int, window time.Duration) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	b := l.buckets[key]
	now := time.Now()
	if b == nil || now.After(b.reset) {
		l.buckets[key] = &bucket{count: 1, reset: now.Add(window)}
		return true
	}
	if b.count >= max {
		return false
	}
	b.count++
	return true
}

func auditf(format string, args ...interface{}) {
	// Audit log: identities + event types only. Never secrets, keys, nonces,
	// proofs, or text-entry content.
	log.Printf("AUDIT "+format, args...)
}
