package cert

import (
	"crypto/sha1"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"strings"

	"discord_manager/internal/model"
)

func thumbprintFromPEM(certPEM []byte) (string, error) {
	cert, err := parsePEMCertificate(certPEM)
	if err != nil {
		return "", err
	}

	sum := sha1.Sum(cert.Raw)
	return strings.ToUpper(hex.EncodeToString(sum[:])), nil
}

func parsePEMCertificate(certPEM []byte) (*x509.Certificate, error) {
	block, _ := pem.Decode(certPEM)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, fmt.Errorf("invalid PEM certificate block")
	}

	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse certificate: %w", err)
	}
	return cert, nil
}

func normalizeThumbprint(value string) string {
	value = strings.ReplaceAll(value, " ", "")
	return strings.ToUpper(strings.TrimSpace(value))
}

func normalizeStoreScope(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case "", model.CertificateStoreScopeCurrentUser, model.CertificateStoreScopeLocalMachine:
		return value
	default:
		return ""
	}
}

func certificateStoreLabel(scope string) string {
	switch normalizeStoreScope(scope) {
	case model.CertificateStoreScopeLocalMachine:
		return "LocalMachine\\ROOT"
	default:
		return "CurrentUser\\ROOT"
	}
}
