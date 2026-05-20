package mockbackend

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"discord_manager/internal/logging"
)

func TestServerLoginAndMemberBatchFlow(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	logger, err := logging.New(filepath.Join(rootDir, "logs"), true)
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}
	defer logger.Close()

	cfg := &Config{
		Listen:             "127.0.0.1:0",
		ShutdownTimeoutSec: 5,
		Auth: AuthConfig{
			Username: "tester",
			Password: "secret",
		},
		TokenTTLSec: 3600,
		Storage: StorageConfig{
			Root: filepath.Join(rootDir, "data"),
		},
		Logging: LoggingConfig{
			Directory: filepath.Join(rootDir, "logs"),
			Debug:     true,
		},
	}

	server := NewServer(cfg, logger)
	if err := server.prepareStorage(); err != nil {
		t.Fatalf("prepare storage: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/auth/login", server.handleLogin)
	mux.HandleFunc("/api/v1/members/batches", server.handleMemberBatches)
	testServer := httptest.NewServer(mux)
	defer testServer.Close()

	loginBody := bytes.NewBufferString(`{"username":"tester","password":"secret","deviceCode":"abc"}`)
	loginResp, err := http.Post(testServer.URL+"/api/v1/auth/login", "application/json", loginBody)
	if err != nil {
		t.Fatalf("login request failed: %v", err)
	}
	defer loginResp.Body.Close()

	var loginEnvelope struct {
		Code int `json:"code"`
		Data struct {
			AccessToken string `json:"accessToken"`
			MemberID    string `json:"memberId"`
		} `json:"data"`
	}
	if err := json.NewDecoder(loginResp.Body).Decode(&loginEnvelope); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	if loginEnvelope.Code != 200 {
		t.Fatalf("unexpected login code: %d", loginEnvelope.Code)
	}
	if loginEnvelope.Data.AccessToken == "" || loginEnvelope.Data.MemberID == "" {
		t.Fatalf("missing session data: %+v", loginEnvelope.Data)
	}

	payload := bytes.NewBufferString(`{"memberId":"` + loginEnvelope.Data.MemberID + `","items":[{"discordUserId":"1"}]}`)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, testServer.URL+"/api/v1/members/batches", payload)
	if err != nil {
		t.Fatalf("create batch request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+loginEnvelope.Data.AccessToken)

	uploadResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("member batch request failed: %v", err)
	}
	defer uploadResp.Body.Close()
	if uploadResp.StatusCode != http.StatusOK {
		t.Fatalf("unexpected upload status: %d", uploadResp.StatusCode)
	}

	sessionsPath := filepath.Join(cfg.Storage.Root, "sessions.json")
	if _, err := os.Stat(sessionsPath); err != nil {
		t.Fatalf("sessions.json not written: %v", err)
	}

	matches, err := filepath.Glob(filepath.Join(cfg.Storage.Root, "member_batches", "*.json"))
	if err != nil {
		t.Fatalf("glob member batches: %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected one member batch file, got %d", len(matches))
	}
}
