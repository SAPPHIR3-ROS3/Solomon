package proxyca

import (
	"bytes"
	"crypto/x509"
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

const encoding = windows.X509_ASN_ENCODING | windows.PKCS_7_ASN_ENCODING

// Store is LocalMachine\Root. Changing it needs administrator rights; the
// solomonh service (LocalSystem) does it without a prompt.
type Store struct{}

func openRoot() (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString("ROOT")
	if err != nil {
		return 0, err
	}
	return windows.CertOpenStore(windows.CERT_STORE_PROV_SYSTEM, 0, 0,
		windows.CERT_SYSTEM_STORE_LOCAL_MACHINE|windows.CERT_STORE_OPEN_EXISTING_FLAG, uintptr(unsafe.Pointer(name)))
}

// Install adds cert (DER) unless it is already there.
func (Store) Install(cert []byte) error {
	if len(cert) == 0 {
		return errors.New("empty certificate")
	}
	store, err := openRoot()
	if err != nil {
		return err
	}
	defer windows.CertCloseStore(store, 0)
	context, err := windows.CertCreateCertificateContext(encoding, &cert[0], uint32(len(cert)))
	if err != nil {
		return err
	}
	defer windows.CertFreeCertificateContext(context)
	return windows.CertAddCertificateContextToStore(store, context, windows.CERT_STORE_ADD_USE_EXISTING, nil)
}

// Prune removes the proxy roots of user (every user when user is empty)
// except those in keep.
func (Store) Prune(user string, keep [][]byte) error {
	store, err := openRoot()
	if err != nil {
		return err
	}
	defer windows.CertCloseStore(store, 0)
	var remove []*windows.CertContext
	var current *windows.CertContext
	for {
		current, err = windows.CertEnumCertificatesInStore(store, current)
		if err != nil {
			break
		}
		der := unsafe.Slice(current.EncodedCert, current.Length)
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			continue
		}
		owner := Owner(cert)
		if owner == "" || (user != "" && owner != user) || kept(der, keep) {
			continue
		}
		remove = append(remove, windows.CertDuplicateCertificateContext(current))
	}
	var failed error
	for _, context := range remove {
		// CertDeleteCertificateFromStore always frees the context.
		if err := windows.CertDeleteCertificateFromStore(context); err != nil {
			failed = errors.Join(failed, err)
		}
	}
	return failed
}

func kept(der []byte, keep [][]byte) bool {
	for _, k := range keep {
		if bytes.Equal(der, k) {
			return true
		}
	}
	return false
}
