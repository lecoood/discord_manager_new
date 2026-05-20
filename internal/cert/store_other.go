//go:build !windows

package cert

func certificateInstallationSupported() bool {
	return false
}

func platformCertificateInstalled(scope string, thumbprint string) (bool, error) {
	return false, nil
}

func platformInstallCertificate(scope string, certPEM []byte) error {
	return nil
}
