package backend

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"discord_manager/internal/logging"
	"discord_manager/internal/model"
)

func TestClientLoginAndUploadFlow(t *testing.T) {
	t.Parallel()

	var authHeader string
	var anchorAuthHeader string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/auth/login":
			var req map[string]any
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatalf("decode login request: %v", err)
			}
			writeTestJSON(t, w, map[string]any{
				"code":    200,
				"message": "ok",
				"data": map[string]any{
					"accessToken": "bk_test_token",
					"memberId":    "member_test",
					"expiresAt":   "2026-12-31T23:59:59+08:00",
				},
			})
		case "/api/v1/anchors":
			anchorAuthHeader = r.Header.Get("Authorization")
			writeTestJSON(t, w, map[string]any{
				"code":    200,
				"message": "ok",
				"data": map[string]any{
					"accepted": true,
					"recordId": "anchor_1",
				},
			})
		case "/api/v1/members/batches":
			authHeader = r.Header.Get("Authorization")
			writeTestJSON(t, w, map[string]any{
				"code":    200,
				"message": "ok",
				"data": map[string]any{
					"accepted": true,
					"batchId":  "members_1",
					"count":    1,
				},
			})
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	logger, err := logging.New(t.TempDir(), true)
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}
	defer logger.Close()

	client := NewClient(model.BackendConfig{
		Enabled:           true,
		BaseURL:           server.URL,
		Username:          "user",
		Password:          "pass",
		RequestTimeoutSec: 5,
	}, logger, 5*time.Second)

	session, err := client.Login(context.Background())
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}
	if session.AccessToken != "bk_test_token" {
		t.Fatalf("unexpected access token: %s", session.AccessToken)
	}
	if session.MemberID != "member_test" {
		t.Fatalf("unexpected member id: %s", session.MemberID)
	}

	_, err = client.UploadAnchorData(context.Background(), model.AnchorUploadRequest{
		Session: session,
		Record: model.AnchorRecord{
			AnchorID: "anchor_a",
		},
	})
	if err != nil {
		t.Fatalf("anchor upload failed: %v", err)
	}
	if anchorAuthHeader != "Bearer bk_test_token" {
		t.Fatalf("unexpected anchor auth header: %s", anchorAuthHeader)
	}

	_, err = client.UploadCustomerData(context.Background(), model.CustomerUploadRequest{
		Session: session,
		Items: []model.CollectedMember{
			{DiscordUserID: "123"},
		},
	})
	if err != nil {
		t.Fatalf("upload failed: %v", err)
	}
	if authHeader != "Bearer bk_test_token" {
		t.Fatalf("unexpected auth header: %s", authHeader)
	}
}

func writeTestJSON(t *testing.T, w http.ResponseWriter, value any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Fatalf("encode response: %v", err)
	}
}
