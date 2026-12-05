package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)

type certs struct {
	leaf tls.Certificate
	// spki is the base64 SHA-256 of the leaf's public key, the form
	// Chromium's --ignore-certificate-errors-spki-list takes.
	spki string
}

// leafNames are the names on the leaf certificate. A wildcard covers one
// label only, so the attacker's data-carrying subdomains need their own.
var leafNames = []string{"spike.test", "*.spike.test", "*.attacker.spike.test"}

// loadOrCreateCerts reuses the CA and leaf in dir, or creates them. Keeping
// them lets a phone trust the CA once (ca.pem) across restarts.
func loadOrCreateCerts(dir string) (*certs, error) {
	certPath := filepath.Join(dir, "leaf.pem")
	keyPath := filepath.Join(dir, "leaf-key.pem")
	if _, err := os.Stat(certPath); err != nil {
		if err := createCerts(dir); err != nil {
			return nil, err
		}
	}
	leaf, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return nil, err
	}
	x, err := x509.ParseCertificate(leaf.Certificate[0])
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(x.RawSubjectPublicKeyInfo)
	spki := base64.StdEncoding.EncodeToString(sum[:])
	if err := os.WriteFile(filepath.Join(dir, "spki.txt"), []byte(spki+"\n"), 0o644); err != nil {
		return nil, err
	}
	return &certs{leaf: leaf, spki: spki}, nil
}

func createCerts(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	now := time.Now()
	caTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "Snugcubby spike CA (throwaway)"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.AddDate(1, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		// The CA can only sign for spike.test, so trusting it on a phone
		// cannot vouch for any real site.
		PermittedDNSDomainsCritical: true,
		PermittedDNSDomains:         []string{"spike.test"},
		PermittedIPRanges:           privateRanges(),
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		return err
	}
	ca, err := x509.ParseCertificate(caDER)
	if err != nil {
		return err
	}

	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	leafTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: "spike.test"},
		NotBefore:    now.Add(-time.Hour),
		// Under 398 days, the most browsers accept for a leaf.
		NotAfter:    now.AddDate(0, 0, 390),
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:    leafNames,
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTmpl, ca, &leafKey.PublicKey, caKey)
	if err != nil {
		return err
	}
	leafKeyDER, err := x509.MarshalECPrivateKey(leafKey)
	if err != nil {
		return err
	}

	files := map[string]*pem.Block{
		"ca.pem":       {Type: "CERTIFICATE", Bytes: caDER},
		"leaf.pem":     {Type: "CERTIFICATE", Bytes: leafDER},
		"leaf-key.pem": {Type: "EC PRIVATE KEY", Bytes: leafKeyDER},
	}
	for name, block := range files {
		if err := os.WriteFile(filepath.Join(dir, name), pem.EncodeToMemory(block), 0o600); err != nil {
			return fmt.Errorf("writing %s: %w", name, err)
		}
	}
	return nil
}

// privateRanges are loopback and private IPv4 ranges, the only IP addresses
// the CA may sign for.
func privateRanges() []*net.IPNet {
	var out []*net.IPNet
	for _, cidr := range []string{"127.0.0.0/8", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"} {
		_, n, _ := net.ParseCIDR(cidr)
		out = append(out, n)
	}
	return out
}
