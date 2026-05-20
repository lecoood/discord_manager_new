//go:build windows

package cert

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"unsafe"

	"discord_manager/internal/model"
	"golang.org/x/sys/windows"
)

func certificateInstallationSupported() bool {
	return true
}

func platformCertificateInstalled(scope string, thumbprint string) (bool, error) {
	store, err := openRootStore(scope)
	if err != nil {
		return false, err
	}
	defer windows.CertCloseStore(store, 0)

	want := normalizeThumbprint(thumbprint)
	var current *windows.CertContext
	for {
		current, err = windows.CertEnumCertificatesInStore(store, current)
		if current == nil {
			return false, nil
		}
		if err != nil {
			return false, err
		}

		certBytes := unsafe.Slice(current.EncodedCert, int(current.Length))
		if normalizeThumbprint(sha1Thumbprint(certBytes)) == want {
			return true, nil
		}
	}
}

func platformInstallCertificate(scope string, certPEM []byte) error {
	cert, err := parsePEMCertificate(certPEM)
	if err != nil {
		return err
	}

	store, err := openRootStore(scope)
	if err != nil {
		return err
	}
	defer windows.CertCloseStore(store, 0)

	certContext, err := windows.CertCreateCertificateContext(
		windows.X509_ASN_ENCODING|windows.PKCS_7_ASN_ENCODING,
		&cert.Raw[0],
		uint32(len(cert.Raw)),
	)
	if err != nil {
		return fmt.Errorf("create certificate context: %w", err)
	}
	defer windows.CertFreeCertificateContext(certContext)

	if err := windows.CertAddCertificateContextToStore(
		store,
		certContext,
		windows.CERT_STORE_ADD_REPLACE_EXISTING,
		nil,
	); err != nil {
		if normalizeStoreScope(scope) == model.CertificateStoreScopeLocalMachine && errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return fmt.Errorf("administrator privileges required for %s: %w", certificateStoreLabel(scope), err)
		}
		return err
	}

	return nil
}

func openRootStore(scope string) (windows.Handle, error) {
	storeName, err := windows.UTF16PtrFromString("ROOT")
	if err != nil {
		return 0, fmt.Errorf("encode ROOT store name: %w", err)
	}

	store, err := windows.CertOpenStore(
		windows.CERT_STORE_PROV_SYSTEM,
		0,
		0,
		rootStoreScopeFlag(scope),
		uintptr(unsafe.Pointer(storeName)),
	)
	if err != nil {
		if normalizeStoreScope(scope) == model.CertificateStoreScopeLocalMachine && errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return 0, fmt.Errorf("open %s failed; administrator privileges required: %w", certificateStoreLabel(scope), err)
		}
		return 0, err
	}

	return store, nil
}

func rootStoreScopeFlag(scope string) uint32 {
	switch normalizeStoreScope(scope) {
	case model.CertificateStoreScopeLocalMachine:
		return windows.CERT_SYSTEM_STORE_LOCAL_MACHINE
	default:
		return windows.CERT_SYSTEM_STORE_CURRENT_USER
	}
}

func sha1Thumbprint(rawCert []byte) string {
	sum := sha1.Sum(rawCert)
	return normalizeThumbprint(hex.EncodeToString(sum[:]))
}
