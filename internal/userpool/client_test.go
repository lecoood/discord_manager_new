package userpool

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

func TestUsernamesFromMembersKeepsUniqueNonEmptyUsernames(t *testing.T) {
	t.Parallel()

	got := UsernamesFromMembers([]model.CollectedMember{
		{DiscordUserID: "1", Username: " alice "},
		{DiscordUserID: "2", Username: ""},
		{DiscordUserID: "3", Username: "alice"},
		{DiscordUserID: "4", Username: "bob"},
	})

	want := []string{"alice", "bob"}
	if len(got) != len(want) {
		t.Fatalf("expected %d usernames, got %d: %#v", len(want), len(got), got)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("unexpected usernames: got %#v want %#v", got, want)
		}
	}
}

func TestImportMembersPostsUsernamesToUserPool(t *testing.T) {
	t.Parallel()

	var path string
	var users []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Fatalf("unexpected content type: %s", got)
		}

		var payload struct {
			Users []string `json:"users"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		users = payload.Users

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"added":   2,
			"count":   10,
		}); err != nil {
			t.Fatalf("encode response: %v", err)
		}
	}))
	defer server.Close()

	logger, err := logging.New(t.TempDir(), true)
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}
	defer logger.Close()

	client := NewClient(model.UserPoolConfig{
		BaseURL:           server.URL,
		RequestTimeoutSec: 5,
	}, logger, 5*time.Second)

	result, err := client.ImportMembers(context.Background(), []model.CollectedMember{
		{DiscordUserID: "1", Username: "alice"},
		{DiscordUserID: "2", Username: "alice"},
		{DiscordUserID: "3", Username: "bob"},
		{DiscordUserID: "4", Username: ""},
	})
	if err != nil {
		t.Fatalf("ImportMembers returned error: %v", err)
	}
	if path != "/users/import" {
		t.Fatalf("unexpected path: %s", path)
	}
	if len(users) != 2 || users[0] != "alice" || users[1] != "bob" {
		t.Fatalf("unexpected imported users: %#v", users)
	}
	if result.Added != 2 || result.Count != 10 {
		t.Fatalf("unexpected result: %+v", result)
	}
}
