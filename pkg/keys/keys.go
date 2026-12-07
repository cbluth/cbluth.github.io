// Package keys reads and writes Ed25519 private keys (PKCS#8 PEM) and self-signed TLS certificates.
package keys

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// CertHosts are the names a generated server cert covers; "site" is the
// compose service name, for a tunnel or proxy beside it to connect to.
const CertHosts = "localhost,127.0.0.1,::1,site"

// Load reads an Ed25519 private key file.
func Load(path string) (ed25519.PrivateKey, error) {
	if path == "" {
		return nil, errors.New("no key: pass -key, set PORCH_API_KEY, or put one at ~/.config/porch/admin.key")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(b, path)
}

// Parse decodes a PKCS#8 PEM Ed25519 private key; name is for errors.
func Parse(b []byte, name string) (ed25519.PrivateKey, error) {
	blk, _ := pem.Decode(b)
	if blk == nil || blk.Type != "PRIVATE KEY" {
		return nil, fmt.Errorf("%s: want a PKCS#8 PEM private key (BEGIN PRIVATE KEY)", name)
	}
	k, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	priv, ok := k.(ed25519.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("%s: not an ed25519 key", name)
	}
	return priv, nil
}

// Write makes an Ed25519 key and writes it to path (PKCS#8 PEM, 0600, must not exist).
func Write(path string) (ed25519.PrivateKey, error) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil { // ~/.config/porch on a new machine
		return nil, err
	}
	return priv, writePEM(path, "PRIVATE KEY", der, 0o600)
}

// SelfSigned makes a self-signed ECDSA P-256 server certificate for hosts (comma-separated).
func SelfSigned(hosts string, valid time.Duration) (der []byte, key *ecdsa.PrivateKey, err error) {
	key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, nil, err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "site (self-signed)"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(valid),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	for _, h := range strings.Split(hosts, ",") {
		if h = strings.TrimSpace(h); h == "" {
			continue
		}
		if ip := net.ParseIP(h); ip != nil {
			tmpl.IPAddresses = append(tmpl.IPAddresses, ip)
		} else {
			tmpl.DNSNames = append(tmpl.DNSNames, h)
		}
	}
	if len(tmpl.DNSNames)+len(tmpl.IPAddresses) == 0 {
		return nil, nil, errors.New("no hosts")
	}
	der, err = x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	return der, key, err
}

// WriteCert makes a self-signed pair and writes it (the key 0600; neither may exist).
func WriteCert(crt, kp, hosts string, valid time.Duration) error {
	der, key, err := SelfSigned(hosts, valid)
	if err != nil {
		return err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(crt), 0o755); err != nil {
		return err
	}
	if err := writePEM(kp, "PRIVATE KEY", keyDER, 0o600); err != nil {
		return err
	}
	if err := writePEM(crt, "CERTIFICATE", der, 0o644); err != nil {
		os.Remove(kp)
		return err
	}
	return nil
}

func writePEM(path, typ string, der []byte, mode os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if err := pem.Encode(f, &pem.Block{Type: typ, Bytes: der}); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	return f.Close()
}
