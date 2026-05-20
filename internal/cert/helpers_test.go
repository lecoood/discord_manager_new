package cert

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"math/big"
	"testing"
	"time"
)

func TestThumbprintFromPEMMatchesCertificateRaw(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate private key: %v", err)
	}

	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject: pkix.Name{
			CommonName: "Discord Manager Root CA",
		},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, &privateKey.PublicKey, privateKey)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}

	pemBytes := pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE",
		Bytes: der,
	})

	got, err := thumbprintFromPEM(pemBytes)
	if err != nil {
		t.Fatalf("thumbprintFromPEM returned error: %v", err)
	}

	wantSum := sha1.Sum(der)
	want := normalizeThumbprint(hex.EncodeToString(wantSum[:]))
	if got != want {
		t.Fatalf("thumbprint mismatch: got %q want %q", got, want)
	}
}

func TestNormalizeStoreScope(t *testing.T) {
	if got := normalizeStoreScope(" Current_User "); got != "current_user" {
		t.Fatalf("expected current_user, got %q", got)
	}
	if got := normalizeStoreScope("LOCAL_MACHINE"); got != "local_machine" {
		t.Fatalf("expected local_machine, got %q", got)
	}
	if got := normalizeStoreScope("invalid"); got != "" {
		t.Fatalf("expected empty string for invalid scope, got %q", got)
	}
}

func TestResolveMetadataPathConvertsRelativeToExportDir(t *testing.T) {
	svc := &Service{}
	svc.cfg.ExportDir = `D:\project\discord_manager\data\cert`

	got := svc.resolveMetadataPath(`data\cert\root-ca.p12`, svc.p12Path())
	want := `D:\project\discord_manager\data\cert\root-ca.p12`
	if got != want {
		t.Fatalf("expected resolved metadata path %q, got %q", want, got)
	}
}
