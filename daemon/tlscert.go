package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"time"
)

// genOrLoadCert returns a persisted self-signed certificate, generating one on
// first run. Persistence matters: the phone accepts this cert once (first-use
// acceptance); a stable cert means no repeat warnings across reboots.
//
// WHY TLS AT ALL: a phone browser only exposes WebCrypto (crypto.subtle) in a
// "secure context" — HTTPS or localhost. Over http://<lan-ip> there is NO
// crypto API, so the controller cannot sign anything. Self-signed HTTPS is the
// smallest thing that both unlocks WebCrypto on the phone AND encrypts the
// transport. Its cost is the one-time "not private" warning the user accepts.
func genOrLoadCert(certPath, keyPath string) (tlsCertPEM, tlsKeyPEM []byte, err error) {
	if c, e1 := os.ReadFile(certPath); e1 == nil {
		if k, e2 := os.ReadFile(keyPath); e2 == nil {
			return c, k, nil
		}
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	tmpl := x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "pitv.local"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		DNSNames:              []string{"pitv.local", "localhost"},
	}
	// SAN every local IPv4/IPv6 so the cert matches whatever address the phone uses.
	tmpl.IPAddresses = append(tmpl.IPAddresses, net.IPv4(127, 0, 0, 1), net.IPv6loopback)
	if addrs, e := net.InterfaceAddrs(); e == nil {
		for _, a := range addrs {
			if ipnet, ok := a.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
				tmpl.IPAddresses = append(tmpl.IPAddresses, ipnet.IP)
			}
		}
	}

	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	os.WriteFile(certPath, certPEM, 0o644)
	os.WriteFile(keyPath, keyPEM, 0o600)
	return certPEM, keyPEM, nil
}
