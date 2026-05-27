package userpool

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"discord_manager/internal/logging"
	"discord_manager/internal/model"
)

const usersImportPath = "/users/import"

type ImportResult struct {
	Added int `json:"added"`
	Count int `json:"count"`
}

type Client struct {
	cfg    model.UserPoolConfig
	logger *logging.Logger
	http   *http.Client
}

func NewClient(cfg model.UserPoolConfig, logger *logging.Logger, timeout time.Duration) *Client {
	return &Client{
		cfg:    cfg,
		logger: logger,
		http: &http.Client{
			Timeout: timeout,
		},
	}
}

func (c *Client) Enabled() bool {
	return c.cfg.EnabledValue() && strings.TrimSpace(c.cfg.BaseURL) != ""
}

func (c *Client) ImportMembers(ctx context.Context, members []model.CollectedMember) (ImportResult, error) {
	return c.ImportUsers(ctx, UsernamesFromMembers(members))
}

func (c *Client) ImportUsers(ctx context.Context, users []string) (ImportResult, error) {
	if !c.Enabled() {
		return ImportResult{}, nil
	}

	normalized := uniqueUsers(users)
	if len(normalized) == 0 {
		return ImportResult{}, nil
	}

	body, err := json.Marshal(map[string]any{"users": normalized})
	if err != nil {
		return ImportResult{}, fmt.Errorf("marshal user pool import payload: %w", err)
	}

	url := strings.TrimRight(c.cfg.BaseURL, "/") + usersImportPath
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return ImportResult{}, fmt.Errorf("create user pool import request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return ImportResult{}, fmt.Errorf("do user pool import request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return ImportResult{}, fmt.Errorf("read user pool import response: %w", err)
	}
	if resp.StatusCode >= 400 {
		return ImportResult{}, fmt.Errorf("user pool import failed: %s body=%s", resp.Status, responsePreview(respBody))
	}

	var payload struct {
		Success bool   `json:"success"`
		Added   int    `json:"added"`
		Count   int    `json:"count"`
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(respBody, &payload); err != nil {
		return ImportResult{}, fmt.Errorf("decode user pool import response: %w", err)
	}
	if !payload.Success {
		message := firstNonEmpty(payload.Error, payload.Message, "user pool import failed")
		return ImportResult{}, errors.New(message)
	}

	result := ImportResult{Added: payload.Added, Count: payload.Count}
	if c.logger != nil {
		c.logger.Info("user_pool", "collected usernames imported", "submitted", len(normalized), "added", result.Added, "count", result.Count, "url", url)
	}
	return result, nil
}

func UsernamesFromMembers(members []model.CollectedMember) []string {
	users := make([]string, 0, len(members))
	for _, member := range members {
		username := strings.TrimSpace(member.Username)
		if username == "" {
			continue
		}
		users = append(users, username)
	}
	return uniqueUsers(users)
}

func uniqueUsers(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		normalized := strings.TrimSpace(value)
		if normalized == "" {
			continue
		}
		if _, ok := seen[normalized]; ok {
			continue
		}
		seen[normalized] = struct{}{}
		out = append(out, normalized)
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func responsePreview(body []byte) string {
	preview := strings.TrimSpace(string(body))
	preview = strings.ReplaceAll(preview, "\r", " ")
	preview = strings.ReplaceAll(preview, "\n", " ")
	const maxPreview = 512
	if len(preview) > maxPreview {
		return preview[:maxPreview] + "...(truncated)"
	}
	return preview
}
