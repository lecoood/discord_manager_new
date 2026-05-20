package cert

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"discord_manager/internal/logging"
	"discord_manager/internal/model"
	SunnyNet "github.com/qtgolang/SunnyNet/SunnyNet"
	"github.com/qtgolang/SunnyNet/src/Certificate"
)

type Metadata struct {
	CommonName     string    `json:"common_name"`
	CreatedAt      time.Time `json:"created_at"`
	ExpiresAt      time.Time `json:"expires_at"`
	P12Path        string    `json:"p12_path"`
	CAPath         string    `json:"ca_path"`
	KEYPath        string    `json:"key_path"`
	ThumbprintSHA1 string    `json:"thumbprint_sha1"`
	StoreScope     string    `json:"store_scope"`
}

type Service struct {
	cfg     model.CertificateConfig
	logger  *logging.Logger
	manager *Certificate.CertManager
	meta    Metadata
}

func NewService(cfg model.CertificateConfig, logger *logging.Logger) *Service {
	return &Service{
		cfg:    cfg,
		logger: logger,
	}
}

func (s *Service) Prepare() error {
	if !s.cfg.Enabled {
		s.logger.Info("cert", "certificate support disabled")
		return nil
	}

	if err := os.MkdirAll(s.cfg.ExportDir, 0o755); err != nil {
		return fmt.Errorf("create cert dir: %w", err)
	}

	if s.loadExisting() == nil {
		s.logger.Info(
			"cert",
			"loaded existing certificate bundle",
			"common_name",
			s.meta.CommonName,
			"p12_path",
			s.meta.P12Path,
			"thumbprint_sha1",
			s.meta.ThumbprintSHA1,
			"store_scope",
			s.meta.StoreScope,
		)
		return nil
	}

	s.logger.Info("cert", "creating new certificate bundle", "common_name", s.cfg.CommonName)
	return s.createNew()
}

func (s *Service) ApplyToSunny(sunny *SunnyNet.Sunny) error {
	if !s.cfg.Enabled {
		return nil
	}
	if sunny == nil {
		return fmt.Errorf("sunny instance is nil")
	}
	if s.manager == nil {
		return fmt.Errorf("certificate manager not prepared")
	}

	sunny.SetCert(s.manager.Context())
	if sunny.Error != nil {
		return fmt.Errorf("set sunny cert: %w", sunny.Error)
	}

	if err := s.ensureMetadataFromManager(); err != nil {
		return fmt.Errorf("sync certificate metadata: %w", err)
	}

	if err := s.ensureInstalled(); err != nil {
		if s.cfg.InstallMode == model.CertificateInstallModeBestEffort {
			s.logger.Warn(
				"cert",
				"certificate installation failed; continuing due to best-effort mode",
				"common_name",
				s.meta.CommonName,
				"thumbprint_sha1",
				s.meta.ThumbprintSHA1,
				"store_scope",
				s.meta.StoreScope,
				"error",
				err.Error(),
			)
			return nil
		}
		return err
	}

	return nil
}

func (s *Service) Metadata() Metadata {
	return s.meta
}

func (s *Service) loadExisting() error {
	metaBytes, err := os.ReadFile(s.metaPath())
	if err != nil {
		return err
	}

	var meta Metadata
	if err := json.Unmarshal(metaBytes, &meta); err != nil {
		return err
	}
	meta.P12Path = s.resolveMetadataPath(meta.P12Path, s.p12Path())
	meta.CAPath = s.resolveMetadataPath(meta.CAPath, s.caPath())
	meta.KEYPath = s.resolveMetadataPath(meta.KEYPath, s.keyPath())
	if meta.P12Path == "" || meta.ExpiresAt.Before(time.Now()) {
		return fmt.Errorf("certificate metadata expired or incomplete")
	}
	if _, err := os.Stat(meta.P12Path); err != nil {
		return err
	}

	manager := SunnyNet.NewCertManager()
	if !manager.LoadP12Certificate(meta.P12Path, s.cfg.P12Password) {
		return fmt.Errorf("load p12 failed")
	}

	meta.StoreScope = normalizeStoreScope(meta.StoreScope)
	if meta.StoreScope == "" {
		meta.StoreScope = s.cfg.StoreScope
	}

	s.manager = manager
	s.meta = meta
	return s.ensureMetadataFromManager()
}

func (s *Service) createNew() error {
	manager := SunnyNet.NewCertManager()
	if !manager.CreateCA(
		s.cfg.Country,
		s.cfg.Organization,
		s.cfg.OrganizationalUnit,
		s.cfg.Province,
		s.cfg.CommonName,
		s.cfg.Locality,
		s.cfg.KeyBits,
		s.cfg.ValidDays,
	) {
		return fmt.Errorf("create CA failed")
	}

	caPEM := manager.ExportCA()
	keyPEM := manager.ExportKEY()
	p12Path := s.p12Path()
	if !manager.ExportP12(p12Path, s.cfg.P12Password) {
		return fmt.Errorf("export p12 failed")
	}

	if err := os.WriteFile(s.caPath(), []byte(caPEM), 0o644); err != nil {
		return fmt.Errorf("write ca pem: %w", err)
	}
	if err := os.WriteFile(s.keyPath(), []byte(keyPEM), 0o600); err != nil {
		return fmt.Errorf("write key pem: %w", err)
	}

	s.manager = manager
	s.meta = Metadata{
		CommonName: s.cfg.CommonName,
		CreatedAt:  time.Now(),
		ExpiresAt:  time.Now().Add(time.Duration(s.cfg.ValidDays) * 24 * time.Hour),
		P12Path:    p12Path,
		CAPath:     s.caPath(),
		KEYPath:    s.keyPath(),
		StoreScope: s.cfg.StoreScope,
	}
	return s.ensureMetadataFromManager()
}

func (s *Service) ensureMetadataFromManager() error {
	if s.manager == nil {
		return fmt.Errorf("certificate manager not prepared")
	}

	thumbprint, err := thumbprintFromPEM([]byte(s.manager.ExportCA()))
	if err != nil {
		return fmt.Errorf("compute certificate thumbprint: %w", err)
	}

	updated := false
	if s.meta.CommonName == "" {
		s.meta.CommonName = s.manager.GetCommonName()
		updated = true
	}
	if s.meta.CreatedAt.IsZero() {
		s.meta.CreatedAt = time.Now()
		updated = true
	}
	if s.meta.ExpiresAt.IsZero() {
		s.meta.ExpiresAt = s.meta.CreatedAt.Add(time.Duration(s.cfg.ValidDays) * 24 * time.Hour)
		updated = true
	}
	if s.meta.P12Path == "" {
		s.meta.P12Path = s.p12Path()
		updated = true
	}
	if !filepath.IsAbs(s.meta.P12Path) {
		s.meta.P12Path = s.resolveMetadataPath(s.meta.P12Path, s.p12Path())
		updated = true
	}
	if s.meta.CAPath == "" {
		s.meta.CAPath = s.caPath()
		updated = true
	}
	if !filepath.IsAbs(s.meta.CAPath) {
		s.meta.CAPath = s.resolveMetadataPath(s.meta.CAPath, s.caPath())
		updated = true
	}
	if s.meta.KEYPath == "" {
		s.meta.KEYPath = s.keyPath()
		updated = true
	}
	if !filepath.IsAbs(s.meta.KEYPath) {
		s.meta.KEYPath = s.resolveMetadataPath(s.meta.KEYPath, s.keyPath())
		updated = true
	}

	scope := normalizeStoreScope(s.meta.StoreScope)
	if scope == "" {
		scope = s.cfg.StoreScope
	}
	if scope == "" {
		scope = model.CertificateStoreScopeCurrentUser
	}
	if scope != s.meta.StoreScope {
		s.meta.StoreScope = scope
		updated = true
	}

	if s.meta.ThumbprintSHA1 != thumbprint {
		s.meta.ThumbprintSHA1 = thumbprint
		updated = true
	}

	if !updated {
		return nil
	}
	return s.saveMetadata()
}

func (s *Service) ensureInstalled() error {
	if !certificateInstallationSupported() {
		s.logger.Info("cert", "system certificate installation skipped on unsupported platform")
		return nil
	}

	storeLabel := certificateStoreLabel(s.meta.StoreScope)
	installed, err := platformCertificateInstalled(s.meta.StoreScope, s.meta.ThumbprintSHA1)
	if err != nil {
		return fmt.Errorf("query %s for certificate thumbprint %s: %w", storeLabel, s.meta.ThumbprintSHA1, err)
	}
	if installed {
		s.logger.Info(
			"cert",
			"certificate already installed in ROOT store",
			"common_name",
			s.meta.CommonName,
			"thumbprint_sha1",
			s.meta.ThumbprintSHA1,
			"store_scope",
			s.meta.StoreScope,
			"store",
			storeLabel,
		)
		return nil
	}

	if err := platformInstallCertificate(s.meta.StoreScope, []byte(s.manager.ExportCA())); err != nil {
		return fmt.Errorf("install certificate into %s: %w", storeLabel, err)
	}

	installed, err = platformCertificateInstalled(s.meta.StoreScope, s.meta.ThumbprintSHA1)
	if err != nil {
		return fmt.Errorf("verify certificate in %s after install: %w", storeLabel, err)
	}
	if !installed {
		return fmt.Errorf("certificate thumbprint %s not found in %s after install", s.meta.ThumbprintSHA1, storeLabel)
	}

	s.logger.Info(
		"cert",
		"certificate installed into ROOT store",
		"common_name",
		s.meta.CommonName,
		"thumbprint_sha1",
		s.meta.ThumbprintSHA1,
		"store_scope",
		s.meta.StoreScope,
		"store",
		storeLabel,
	)
	return nil
}

func (s *Service) saveMetadata() error {
	metaBytes, err := json.MarshalIndent(s.meta, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal cert metadata: %w", err)
	}
	if err := os.WriteFile(s.metaPath(), metaBytes, 0o644); err != nil {
		return fmt.Errorf("write cert metadata: %w", err)
	}
	return nil
}

func (s *Service) metaPath() string {
	return filepath.Join(s.cfg.ExportDir, "metadata.json")
}

func (s *Service) caPath() string {
	return filepath.Join(s.cfg.ExportDir, "root-ca.pem")
}

func (s *Service) keyPath() string {
	return filepath.Join(s.cfg.ExportDir, "root-key.pem")
}

func (s *Service) p12Path() string {
	return filepath.Join(s.cfg.ExportDir, "root-ca.p12")
}

func (s *Service) resolveMetadataPath(value string, fallback string) string {
	if value == "" {
		return fallback
	}
	if filepath.IsAbs(value) {
		return filepath.Clean(value)
	}
	return filepath.Clean(filepath.Join(s.cfg.ExportDir, filepath.Base(value)))
}
