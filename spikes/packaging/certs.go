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
	"slices"
	"strings"
	"time"
)

// Two leaf certificates, both signed by one CA: one for the apps and one
// for the attacker. Keeping them apart stops Chromium reusing an app's
// HTTP/2 connection for an attacker host (connection coalescing needs the
// connection's certificate to cover the new name), so every attacker host
// gets its own TLS handshake in the log.
var (
	appNames      = []string{"spike.test", "*.spike.test"}
	attackerNames = []string{"attacker.test", "*.attacker.test"}
	// The CA may only sign for these, so trusting it on a phone cannot
	// vouch for any real site.
	caDomains = []string{"spike.test", "attacker.test"}
)

type certs struct {
	app, attacker tls.Certificate
	// caDER is the CA certificate, served to a phone by the setup page.
	caDER []byte
	// spki is the base64 SHA-256 of each leaf's public key, comma-separated:
	// the form Chromium's --ignore-certificate-errors-spki-list takes.
	spki string
}

// loadOrCreateCerts reuses the CA and leaves in dir, or creates them. They
// are made again if the names above have changed. Keeping them lets a
// phone trust the CA once (ca.pem) across restarts.
func loadOrCreateCerts(dir string) (*certs, error) {
	namesPath := filepath.Join(dir, "names.txt")
	want := strings.Join(append(append([]string{}, appNames...), attackerNames...), ",") + "\n"
	if got, err := os.ReadFile(namesPath); err != nil || string(got) != want {
		if err := createCerts(dir); err != nil {
			return nil, err
		}
		if err := os.WriteFile(namesPath, []byte(want), 0o644); err != nil {
			return nil, err
		}
	}
	c := &certs{}
	caPEM, err := os.ReadFile(filepath.Join(dir, "ca.pem"))
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(caPEM)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, fmt.Errorf("%s: no certificate", filepath.Join(dir, "ca.pem"))
	}
	c.caDER = block.Bytes
	var spkis []string
	for _, l := range []struct {
		name string
		dst  *tls.Certificate
	}{{"leaf", &c.app}, {"attacker", &c.attacker}} {
		kp, err := tls.LoadX509KeyPair(filepath.Join(dir, l.name+".pem"), filepath.Join(dir, l.name+"-key.pem"))
		if err != nil {
			return nil, err
		}
		x, err := x509.ParseCertificate(kp.Certificate[0])
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(x.RawSubjectPublicKeyInfo)
		spkis = append(spkis, base64.StdEncoding.EncodeToString(sum[:]))
		*l.dst = kp
	}
	c.spki = strings.Join(spkis, ",")
	if err := os.WriteFile(filepath.Join(dir, "spki.txt"), []byte(c.spki+"\n"), 0o644); err != nil {
		return nil, err
	}
	return c, nil
}

// isAttackerHost reports whether host is served with the attacker's
// certificate and by the attacker handler.
func isAttackerHost(host string) bool {
	return host == "attacker.test" || strings.HasSuffix(host, ".attacker.test")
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
		SerialNumber:                big.NewInt(1),
		Subject:                     pkix.Name{CommonName: "Snugcubby spike CA (throwaway)"},
		NotBefore:                   now.Add(-time.Hour),
		NotAfter:                    now.AddDate(2, 0, 0),
		KeyUsage:                    x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid:       true,
		IsCA:                        true,
		PermittedDNSDomainsCritical: true,
		PermittedDNSDomains:         caDomains,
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
	if err := writePEM(dir, "ca.pem", "CERTIFICATE", caDER); err != nil {
		return err
	}
	leaves := []struct {
		file  string
		names []string
		ips   []net.IP
	}{
		{"leaf", appNames, []net.IP{net.IPv4(127, 0, 0, 1)}},
		{"attacker", attackerNames, nil},
	}
	for i, l := range leaves {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return err
		}
		tmpl := &x509.Certificate{
			SerialNumber: big.NewInt(int64(i + 2)),
			Subject:      pkix.Name{CommonName: l.names[0]},
			NotBefore:    now.Add(-time.Hour),
			// Under 398 days, the most browsers accept for a leaf, and well
			// inside the CA's two years. iOS also needs the names in the
			// SAN (not just the CN), serverAuth in the extended key usage
			// and at most 825 days for a leaf from a CA the user installed.
			NotAfter:    now.AddDate(0, 0, 390),
			KeyUsage:    x509.KeyUsageDigitalSignature,
			ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
			DNSNames:    slices.Clone(l.names),
			IPAddresses: l.ips,
		}
		der, err := x509.CreateCertificate(rand.Reader, tmpl, ca, &key.PublicKey, caKey)
		if err != nil {
			return err
		}
		keyDER, err := x509.MarshalECPrivateKey(key)
		if err != nil {
			return err
		}
		if err := writePEM(dir, l.file+".pem", "CERTIFICATE", der); err != nil {
			return err
		}
		if err := writePEM(dir, l.file+"-key.pem", "EC PRIVATE KEY", keyDER); err != nil {
			return err
		}
	}
	return nil
}

func writePEM(dir, name, typ string, der []byte) error {
	if err := os.WriteFile(filepath.Join(dir, name), pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: der}), 0o600); err != nil {
		return fmt.Errorf("writing %s: %w", name, err)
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
