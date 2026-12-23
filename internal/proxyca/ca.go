// Package proxyca builds the persistent proxy CA that the managed web proxy
// uses on Windows: a per-user root kept in the vault and trusted through
// LocalMachine\Root, and short-lived intermediates that sign the per-host
// leaf certificates. See docs/architecture/vault.md (Proxy CA).
package proxyca

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"
)

const (
	// Marker starts the subject OU of every root, followed by the owner's
	// SID, so roots can be found and removed in the certificate store.
	Marker = "solomon-proxy-ca/"
	// CommonName is the subject common name of roots and intermediates.
	CommonName = "Solomon Local Web Proxy CA"

	RootLifetime         = 45 * 24 * time.Hour
	RotateAfter          = 30 * 24 * time.Hour
	Overlap              = 7 * 24 * time.Hour
	IntermediateLifetime = 7 * 24 * time.Hour
)

// Bundle is an intermediate CA with its private key and the root that signed it.
type Bundle struct {
	Root         *x509.Certificate
	Intermediate *x509.Certificate
	Key          *ecdsa.PrivateKey
}

// NewRoot creates a root for user valid RootLifetime from now. It returns the
// certificate and the PKCS #8 private key, both DER.
func NewRoot(user string, now time.Time) (cert, key []byte, err error) {
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	template, err := caTemplate(now, now.Add(RootLifetime), 1)
	if err != nil {
		return nil, nil, err
	}
	template.Subject.OrganizationalUnit = []string{Marker + user}
	cert, err = x509.CreateCertificate(rand.Reader, template, template, &private.PublicKey, private)
	if err != nil {
		return nil, nil, err
	}
	key, err = x509.MarshalPKCS8PrivateKey(private)
	return cert, key, err
}

// ParseRoot checks that cert and key form a usable root.
func ParseRoot(cert, key []byte) (*x509.Certificate, *ecdsa.PrivateKey, error) {
	root, err := x509.ParseCertificate(cert)
	if err != nil {
		return nil, nil, err
	}
	parsed, err := x509.ParsePKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	private, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || !private.PublicKey.Equal(root.PublicKey) {
		return nil, nil, errors.New("proxy CA key does not match its certificate")
	}
	if !root.IsCA || Owner(root) == "" {
		return nil, nil, errors.New("not a Solomon proxy root")
	}
	return root, private, nil
}

// Owner returns the user a root belongs to, or "" for other certificates.
func Owner(cert *x509.Certificate) string {
	if cert.Subject.CommonName != CommonName {
		return ""
	}
	for _, unit := range cert.Subject.OrganizationalUnit {
		if user, ok := strings.CutPrefix(unit, Marker); ok && user != "" {
			return user
		}
	}
	return ""
}

// Issue signs a new intermediate with root, valid IntermediateLifetime but
// never past the root.
func Issue(root *x509.Certificate, rootKey *ecdsa.PrivateKey, now time.Time) (*Bundle, error) {
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	notAfter := now.Add(IntermediateLifetime)
	if notAfter.After(root.NotAfter) {
		notAfter = root.NotAfter
	}
	template, err := caTemplate(now, notAfter, 0)
	if err != nil {
		return nil, err
	}
	der, err := x509.CreateCertificate(rand.Reader, template, root, &private.PublicKey, rootKey)
	if err != nil {
		return nil, err
	}
	intermediate, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	return &Bundle{Root: root, Intermediate: intermediate, Key: private}, nil
}

func caTemplate(notBefore, notAfter time.Time, pathLen int) (*x509.Certificate, error) {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, err
	}
	return &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: CommonName},
		NotBefore:             notBefore.Add(-time.Hour),
		NotAfter:              notAfter,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            pathLen,
		MaxPathLenZero:        pathLen == 0,
	}, nil
}

// Encode writes the bundle as PEM: intermediate, root, intermediate key.
func (b *Bundle) Encode() ([]byte, error) {
	key, err := x509.MarshalPKCS8PrivateKey(b.Key)
	if err != nil {
		return nil, err
	}
	var out []byte
	out = append(out, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: b.Intermediate.Raw})...)
	out = append(out, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: b.Root.Raw})...)
	out = append(out, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key})...)
	return out, nil
}

// Decode reads a bundle written by Encode and checks that it chains.
func Decode(data []byte) (*Bundle, error) {
	var certs []*x509.Certificate
	var key *ecdsa.PrivateKey
	for {
		var block *pem.Block
		block, data = pem.Decode(data)
		if block == nil {
			break
		}
		switch block.Type {
		case "CERTIFICATE":
			cert, err := x509.ParseCertificate(block.Bytes)
			if err != nil {
				return nil, err
			}
			certs = append(certs, cert)
		case "PRIVATE KEY":
			parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
			if err != nil {
				return nil, err
			}
			private, ok := parsed.(*ecdsa.PrivateKey)
			if !ok {
				return nil, errors.New("proxy CA key is not ECDSA")
			}
			key = private
		}
	}
	if len(certs) != 2 || key == nil {
		return nil, fmt.Errorf("proxy CA bundle needs two certificates and a key")
	}
	b := &Bundle{Intermediate: certs[0], Root: certs[1], Key: key}
	if !key.PublicKey.Equal(b.Intermediate.PublicKey) {
		return nil, errors.New("proxy CA key does not match the intermediate")
	}
	if err := b.Intermediate.CheckSignatureFrom(b.Root); err != nil {
		return nil, fmt.Errorf("proxy CA intermediate is not signed by the root: %w", err)
	}
	return b, nil
}
