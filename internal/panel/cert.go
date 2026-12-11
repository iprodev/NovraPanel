// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"os"
	"strings"
	"time"

	"github.com/iprodev/novracore/certs"
)

// MakeCertificate makes a certificate of the panel's own, for names (and
// addresses) it may be reached by, good for ten years.
func MakeCertificate(names []string, now time.Time) (certPEM, keyPEM []byte, err error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return nil, nil, err
	}
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "NovraPanel"},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.AddDate(10, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	for _, n := range names {
		if ip := net.ParseIP(n); ip != nil {
			tmpl.IPAddresses = append(tmpl.IPAddresses, ip)
		} else if n != "" {
			tmpl.DNSNames = append(tmpl.DNSNames, n)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	kder, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: kder}), nil
}

// EnsureCertificate reads the certificate and key in certFile and keyFile,
// or makes them for names when neither is there.
func EnsureCertificate(certFile, keyFile string, names []string) (tls.Certificate, error) {
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err == nil || !errors.Is(err, os.ErrNotExist) {
		return cert, err
	}
	if _, cerr := os.Stat(certFile); cerr == nil {
		return cert, err // one of the two is there: not overwritten
	}
	if _, kerr := os.Stat(keyFile); kerr == nil {
		return cert, err
	}
	certPEM, keyPEM, err := MakeCertificate(names, time.Now())
	if err != nil {
		return tls.Certificate{}, err
	}
	if err := writeNew(keyFile, keyPEM); err != nil {
		return tls.Certificate{}, err
	}
	if err := writeNew(certFile, certPEM); err != nil {
		return tls.Certificate{}, err
	}
	return tls.X509KeyPair(certPEM, keyPEM)
}

// Fingerprint is the SHA-256 of a certificate, as browsers show it: pairs
// of hex digits, by colons.
func Fingerprint(cert tls.Certificate) string {
	if len(cert.Certificate) == 0 {
		return ""
	}
	sum := sha256.Sum256(cert.Certificate[0])
	h := strings.ToUpper(hex.EncodeToString(sum[:]))
	var b strings.Builder
	for i := 0; i < len(h); i += 2 {
		if i > 0 {
			b.WriteByte(':')
		}
		b.WriteString(h[i : i+2])
	}
	return b.String()
}

// CertsDir is where, beside the configuration, the certificates the panel
// gets from Let's Encrypt are kept; the running panel renews them.
const CertsDir = "certs"

// hasCertificates reports whether dir holds certificates to renew.
func hasCertificates(dir string) bool {
	list, err := certs.List(dir)
	return err == nil && len(list) > 0
}

// pin is the SHA-256 of the page's certificate, in hex, where it is one of
// its own (signed by itself): what the app is to trust for the customers'
// pages, as no one vouches for it. Empty for one browsers take, or none.
func (p *Panel) pin() string {
	get := p.cert.Load()
	if get == nil {
		return ""
	}
	c := (*get)()
	if c == nil || len(c.Certificate) == 0 {
		return ""
	}
	leaf, err := x509.ParseCertificate(c.Certificate[0])
	if err != nil || !bytes.Equal(leaf.RawIssuer, leaf.RawSubject) || leaf.CheckSignature(leaf.SignatureAlgorithm, leaf.RawTBSCertificate, leaf.Signature) != nil {
		return ""
	}
	sum := sha256.Sum256(c.Certificate[0])
	return hex.EncodeToString(sum[:])
}
