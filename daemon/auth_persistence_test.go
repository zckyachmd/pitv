package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"
)

func prepareAuthEnrollment(t *testing.T, a *Auth) (func() (string, string), *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id, secret := a.NewPairing(time.Minute)
	nonce, ok := a.EnrollChallenge(id)
	if !ok {
		t.Fatal("could not prepare enrollment fixture")
	}
	secretBytes, err := b64().DecodeString(secret)
	if err != nil {
		t.Fatal("could not decode fixture secret")
	}
	pub := b64().EncodeToString(elliptic.Marshal(key.Curve, key.X, key.Y))
	const name = "test controller"
	mac := hmac.New(sha256.New, secretBytes)
	mac.Write([]byte("enroll|" + nonce + "|" + pub + "|" + name))
	proof := b64().EncodeToString(mac.Sum(nil))
	return func() (string, string) { return a.Enroll(id, nonce, name, pub, proof) }, key
}

func TestAuthEnrollmentDoesNotSucceedWhenStoreCannotWrite(t *testing.T) {
	dir := t.TempDir()
	a := NewAuth(filepath.Join(dir, "devices.json"))
	enroll, _ := prepareAuthEnrollment(t, a)
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if id, code := enroll(); id != "" || code == "" {
		t.Fatal("enrollment reported success without persistent state")
	}
	if len(a.List()) != 0 {
		t.Fatal("uncommitted device remained registered in memory")
	}
}

func enrollAuthFixture(t *testing.T, a *Auth) (string, *ecdsa.PrivateKey) {
	t.Helper()
	enroll, key := prepareAuthEnrollment(t, a)
	id, code := enroll()
	if id == "" || code != "" {
		t.Fatalf("enrollment failed: %q", code)
	}
	if _, code := enroll(); code != "enrollment_invalid_or_expired" {
		t.Fatal("enrollment credential remained usable after success")
	}
	return id, key
}

func signAuthFixture(t *testing.T, key *ecdsa.PrivateKey, msg string) string {
	t.Helper()
	digest := sha256.Sum256([]byte(msg))
	r, s, err := ecdsa.Sign(rand.Reader, key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	var sig [64]byte
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return b64().EncodeToString(sig[:])
}

func TestAuthEnrollmentAndRevocationPersistAcrossRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "devices.json")
	id, key := enrollAuthFixture(t, NewAuth(path))
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("device-store permissions: %o", info.Mode().Perm())
	}
	a := NewAuth(path)
	const msg = "fixture control command"
	sig := signAuthFixture(t, key, msg)
	if !a.VerifySig(id, msg, sig) {
		t.Fatal("device did not survive restart")
	}
	closed := false
	if !a.registerConn(id, &connHandle{close: func() { closed = true }}) {
		t.Fatal("could not register active connection")
	}
	a.OpenPairWindow(time.Minute)
	_, previousToken, _, _, _ := a.PairState(time.Minute)
	if ok, err := a.Revoke(id); !ok || err != nil || !closed {
		t.Fatalf("revocation did not commit and disconnect: ok=%v, err=%v, disconnected=%v", ok, err, closed)
	}
	if a.registerConn(id, &connHandle{}) {
		t.Fatal("revoked device was allowed to register a live connection")
	}
	if _, ok := a.EnrollChallenge(previousToken); ok {
		t.Fatal("removing the last controller left its enrollment window open")
	}
	a = NewAuth(path)
	if devices := a.List(); !a.available() || a.VerifySig(id, msg, sig) || len(devices) != 1 || !devices[0].Revoked {
		t.Fatal("revocation did not survive restart")
	}
	if open, _, _, _, count := a.PairState(time.Minute); open || count != 0 {
		t.Fatal("revoking the last controller reopened automatic enrollment")
	}
}

func TestAuthRevocationFailsClosedOnStoreErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		want error
		fail func(*Auth)
	}{
		{"full disk", syscall.ENOSPC, func(a *Auth) {
			a.writeState = func(*os.File, []byte) (int, error) { return 0, syscall.ENOSPC }
		}},
		{"permission", syscall.EACCES, func(a *Auth) {
			a.writeState = func(*os.File, []byte) (int, error) { return 0, syscall.EACCES }
		}},
		{"write I/O", syscall.EIO, func(a *Auth) {
			a.writeState = func(*os.File, []byte) (int, error) { return 0, syscall.EIO }
		}},
		{"file sync", syscall.EIO, func(a *Auth) {
			a.syncState = func(f *os.File) error {
				if f.Name() != filepath.Dir(a.statePath) {
					return syscall.EIO
				}
				return f.Sync()
			}
		}},
		{"final directory sync", syscall.EIO, func(a *Auth) {
			calls := 0
			a.syncState = func(f *os.File) error {
				calls++
				if calls == 3 {
					return syscall.EIO
				}
				return f.Sync()
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "devices.json")
			a := NewAuth(path)
			id, key := enrollAuthFixture(t, a)
			const msg = "fixture control command"
			sig := signAuthFixture(t, key, msg)
			closed := false
			if !a.registerConn(id, &connHandle{close: func() { closed = true }}) {
				t.Fatal("could not register active connection")
			}
			tc.fail(a)
			if ok, err := a.Revoke(id); ok || !errors.Is(err, tc.want) {
				t.Fatalf("revocation result: ok=%v, err=%v", ok, err)
			}
			if !closed || a.available() || a.VerifySig(id, msg, sig) {
				t.Fatal("revocation failure left current process accepting authentication")
			}
			if token, _ := a.NewPairing(time.Minute); token != "" {
				t.Fatal("revocation failure allowed token minting")
			}
			if restarted := NewAuth(path); restarted.VerifySig(id, msg, sig) {
				t.Fatal("restarted process accepted revoked controller after interrupted write")
			}
		})
	}
}

func TestAuthEnrollmentFailsClosedOnRenameError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "devices.json")
	a := NewAuth(path)
	enroll, _ := prepareAuthEnrollment(t, a)
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if id, code := enroll(); id != "" || code != authStoreUnavailable || len(a.List()) != 0 {
		t.Fatal("enrollment reported success or changed memory after rename failed")
	}
	if _, err := os.Stat(path + ".pending"); err != nil {
		t.Fatal("pending marker is missing after rename failure")
	}
	if NewAuth(path).available() {
		t.Fatal("interrupted enrollment was accepted on restart")
	}
}

func TestAuthEnrollmentRestartBlocksAfterStateSyncFailure(t *testing.T) {
	for _, failSync := range []int{3, 4} {
		t.Run(fmt.Sprint(failSync), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "devices.json")
			a := NewAuth(path)
			enroll, key := prepareAuthEnrollment(t, a)
			calls := 0
			a.syncState = func(f *os.File) error {
				calls++
				if calls == failSync {
					return syscall.EIO
				}
				return f.Sync()
			}
			if id, code := enroll(); id != "" || code != authStoreUnavailable || a.available() {
				t.Fatal("enrollment reported success or stayed available after directory sync failed")
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var devices []Device
			if err := json.Unmarshal(data, &devices); err != nil || len(devices) != 1 {
				t.Fatalf("expected one visible candidate on disk: %v", err)
			}
			restarted := NewAuth(path)
			const msg = "fixture control command"
			if restarted.available() || restarted.VerifySig(devices[0].ID, msg, signAuthFixture(t, key, msg)) {
				t.Fatal("restart accepted a candidate after failed enrollment")
			}
		})
	}
}

func TestAuthCorruptStoreDoesNotEnablePairing(t *testing.T) {
	for _, data := range []string{"", "null", "[null]", "[] trailing", `[{"id":"fixture","pubKey":"invalid"}]`} {
		t.Run(fmt.Sprintf("fixture-%q", data), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "devices.json")
			if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
			a := NewAuth(path)
			if a.available() {
				t.Fatal("corrupt store was loaded as a valid state")
			}
			if open, _, _, _, _ := a.PairState(time.Minute); open {
				t.Fatal("corrupt store reopened automatic pairing")
			}
			if token, _ := a.NewPairing(time.Minute); token != "" {
				t.Fatal("corrupt store permitted manual pairing")
			}
		})
	}
}

func TestAuthConcurrentEnrollmentAndRevocation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "devices.json")
	a := NewAuth(path)
	id, _ := enrollAuthFixture(t, a)
	enrollAuthFixture(t, a)
	enroll, _ := prepareAuthEnrollment(t, a)
	var newID string
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		var code string
		newID, code = enroll()
		if newID == "" || code != "" {
			t.Errorf("concurrent enrollment result: %q", code)
		}
	}()
	go func() {
		defer wg.Done()
		<-start
		if ok, err := a.Revoke(id); !ok || err != nil {
			t.Errorf("concurrent revocation result: ok=%v, err=%v", ok, err)
		}
	}()
	close(start)
	wg.Wait()
	byID := make(map[string]*Device)
	for _, d := range NewAuth(path).List() {
		byID[d.ID] = d
	}
	if len(byID) != 3 || byID[id] == nil || !byID[id].Revoked || byID[newID] == nil || byID[newID].Revoked {
		t.Fatal("concurrent commits did not survive restart")
	}
}

func TestAuthPairingAndLimiterBounds(t *testing.T) {
	a := NewAuth(filepath.Join(t.TempDir(), "devices.json"))
	var last string
	for i := 0; i < maxPendingEnroll; i++ {
		last, _ = a.NewPairing(time.Minute)
		if _, ok := a.EnrollChallenge(last); !ok {
			t.Fatalf("challenge rejected below cap (%d)", i)
		}
	}
	if id, _ := a.NewPairing(time.Minute); id != "" {
		t.Fatal("pending limit not enforced")
	}
	a.pending[last].expiry = time.Now().Add(-time.Second)
	if id, _ := a.NewPairing(time.Minute); id == "" || len(a.pending) != maxPendingEnroll || a.nonces[last] != nil {
		t.Fatal("expired enrollment state was not reaped")
	}
	for i := 0; i < maxLimiterBuckets; i++ {
		if !a.limiter.Allow(fmt.Sprint(i), 1, time.Minute) {
			t.Fatalf("limiter reject below cap (%d)", i)
		}
	}
	if a.limiter.Allow("new", 1, time.Minute) {
		t.Fatal("limiter bucket cap not enforced")
	}
	a.limiter.buckets["0"].reset = time.Now().Add(-time.Second)
	a.limiter.nextSweep = time.Time{}
	if !a.limiter.Allow("new", 1, time.Minute) || len(a.limiter.buckets) != maxLimiterBuckets {
		t.Fatal("expired limiter bucket was not reaped")
	}
}
