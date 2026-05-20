package rest

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"discord_manager/internal/logging"
	"discord_manager/internal/model"
)

type stubSessionProvider struct {
	session model.SessionContext
}

func (s stubSessionProvider) Snapshot() model.SessionContext {
	return s.session
}

type logRecord struct {
	Level  string         `json:"level"`
	Module string         `json:"module"`
	Msg    string         `json:"message"`
	Fields map[string]any `json:"fields"`
}

type restAuditRecord struct {
	Time         string `json:"time"`
	RequestName  string `json:"request_name"`
	Method       string `json:"method"`
	URL          string `json:"url"`
	GuildID      string `json:"guild_id"`
	ChannelID    string `json:"channel_id"`
	StatusCode   int    `json:"status_code"`
	Result       string `json:"result"`
	DurationMS   int64  `json:"duration_ms"`
	Bytes        int    `json:"bytes"`
	ResponseBody string `json:"response_body"`
	Error        string `json:"error"`
}

func TestGetGuildChannelsLogsSuccessfulResponseBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/guilds/guild-1/channels" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":"chan-1","name":"general","type":0}]`))
	}))
	defer server.Close()

	client, logDir, closeLogger := newTestClient(t, server.URL)
	defer closeLogger()

	body, err := client.GetGuildChannels(context.Background(), "guild-1")
	if err != nil {
		t.Fatalf("GetGuildChannels returned error: %v", err)
	}
	if got := string(body); got != `[{"id":"chan-1","name":"general","type":0}]` {
		t.Fatalf("unexpected body: %s", got)
	}

	record := readLastLogRecord(t, logDir, closeLogger)
	if record.Module != "discord_rest" || record.Msg != "Discord REST request completed" {
		t.Fatalf("unexpected log record: %+v", record)
	}
	assertStringField(t, record.Fields, "request_name", "get_guild_channels")
	assertStringField(t, record.Fields, "guild_id", "guild-1")
	assertStringField(t, record.Fields, "result", requestResultSuccess)
	assertStringField(t, record.Fields, "response_body", `[{"id":"chan-1","name":"general","type":0}]`)
	assertNumberField(t, record.Fields, "status_code", 200)

	audit := readLastAuditRecord(t, logDir)
	if audit.RequestName != "get_guild_channels" || audit.GuildID != "guild-1" {
		t.Fatalf("unexpected audit record: %+v", audit)
	}
	if audit.Result != requestResultSuccess || audit.ResponseBody != `[{"id":"chan-1","name":"general","type":0}]` {
		t.Fatalf("unexpected audit payload: %+v", audit)
	}
	if audit.StatusCode != 200 {
		t.Fatalf("unexpected audit status code: %+v", audit)
	}
}

func TestGetCurrentUserGuildMemberLogsSuccessfulResponseBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/users/@me/guilds/guild-1/member" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"user":{"id":"user-1"},"roles":["role-1"],"permissions":"1024"}`))
	}))
	defer server.Close()

	client, logDir, closeLogger := newTestClient(t, server.URL)
	defer closeLogger()

	body, err := client.GetCurrentUserGuildMember(context.Background(), "guild-1")
	if err != nil {
		t.Fatalf("GetCurrentUserGuildMember returned error: %v", err)
	}
	if got := string(body); got != `{"user":{"id":"user-1"},"roles":["role-1"],"permissions":"1024"}` {
		t.Fatalf("unexpected body: %s", got)
	}

	record := readLastLogRecord(t, logDir, closeLogger)
	assertStringField(t, record.Fields, "request_name", "get_current_user_guild_member")
	assertStringField(t, record.Fields, "guild_id", "guild-1")
	assertStringField(t, record.Fields, "result", requestResultSuccess)
	assertStringField(t, record.Fields, "response_body", `{"user":{"id":"user-1"},"roles":["role-1"],"permissions":"1024"}`)
	assertNumberField(t, record.Fields, "status_code", 200)

	audit := readLastAuditRecord(t, logDir)
	if audit.RequestName != "get_current_user_guild_member" || audit.GuildID != "guild-1" {
		t.Fatalf("unexpected audit record: %+v", audit)
	}
	if audit.Result != requestResultSuccess || audit.ResponseBody != `{"user":{"id":"user-1"},"roles":["role-1"],"permissions":"1024"}` {
		t.Fatalf("unexpected audit payload: %+v", audit)
	}
	if audit.StatusCode != 200 {
		t.Fatalf("unexpected audit status code: %+v", audit)
	}
}

func TestGetChannelLogsHTTPErrorResponseBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/channels/chan-404" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"Missing Access","code":50001}`))
	}))
	defer server.Close()

	client, logDir, closeLogger := newTestClient(t, server.URL)
	defer closeLogger()

	_, err := client.GetChannel(context.Background(), "chan-404")
	if err == nil {
		t.Fatal("expected GetChannel to fail")
	}

	var requestErr *RequestError
	if !errors.As(err, &requestErr) {
		t.Fatalf("expected RequestError, got %T", err)
	}
	if requestErr.ResponseBody != `{"message":"Missing Access","code":50001}` {
		t.Fatalf("unexpected response body on error: %q", requestErr.ResponseBody)
	}

	record := readLastLogRecord(t, logDir, closeLogger)
	assertStringField(t, record.Fields, "request_name", "get_channel")
	assertStringField(t, record.Fields, "channel_id", "chan-404")
	assertStringField(t, record.Fields, "result", requestResultHTTPError)
	assertStringField(t, record.Fields, "response_body", `{"message":"Missing Access","code":50001}`)
	assertNumberField(t, record.Fields, "status_code", http.StatusForbidden)

	audit := readLastAuditRecord(t, logDir)
	if audit.RequestName != "get_channel" || audit.ChannelID != "chan-404" {
		t.Fatalf("unexpected audit record: %+v", audit)
	}
	if audit.Result != requestResultHTTPError || audit.ResponseBody != `{"message":"Missing Access","code":50001}` {
		t.Fatalf("unexpected audit payload: %+v", audit)
	}
	if audit.StatusCode != http.StatusForbidden {
		t.Fatalf("unexpected audit status code: %+v", audit)
	}
}

func TestGetGuildLogsContextDeadlineExceeded(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"guild-timeout"}`))
	}))
	defer server.Close()

	client, logDir, closeLogger := newTestClient(t, server.URL)
	defer closeLogger()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	_, err := client.GetGuild(ctx, "guild-timeout")
	if err == nil {
		t.Fatal("expected GetGuild to fail on context deadline")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context deadline exceeded, got %v", err)
	}

	record := readLastLogRecord(t, logDir, closeLogger)
	assertStringField(t, record.Fields, "request_name", "get_guild")
	assertStringField(t, record.Fields, "guild_id", "guild-timeout")
	assertStringField(t, record.Fields, "result", requestResultContextDeadline)
	assertStringField(t, record.Fields, "response_body", "")
	assertNumberField(t, record.Fields, "status_code", 0)

	audit := readLastAuditRecord(t, logDir)
	if audit.RequestName != "get_guild" || audit.GuildID != "guild-timeout" {
		t.Fatalf("unexpected audit record: %+v", audit)
	}
	if audit.Result != requestResultContextDeadline || audit.ResponseBody != "" {
		t.Fatalf("unexpected audit payload: %+v", audit)
	}
	if audit.StatusCode != 0 {
		t.Fatalf("unexpected audit status code: %+v", audit)
	}
}

func TestProbeChannelTreatsGuildTextChannelWithoutContentTypeAsSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/channels/rules-1" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"rules-1","guild_id":"guild-1","name":"rules","type":0}`))
	}))
	defer server.Close()

	client, _, closeLogger := newTestClient(t, server.URL)
	defer closeLogger()

	ok, body, err := client.ProbeChannel(context.Background(), "rules-1")
	if err != nil {
		t.Fatalf("ProbeChannel returned error: %v", err)
	}
	if !ok {
		t.Fatalf("expected ProbeChannel to accept a normal guild text channel, body=%s", string(body))
	}
}

func TestProbeChannelRejectsNonTextChannelResponses(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/channels/forum-1" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"forum-1","guild_id":"guild-1","name":"forum","type":15}`))
	}))
	defer server.Close()

	client, _, closeLogger := newTestClient(t, server.URL)
	defer closeLogger()

	ok, body, err := client.ProbeChannel(context.Background(), "forum-1")
	if err != nil {
		t.Fatalf("ProbeChannel returned error: %v", err)
	}
	if ok {
		t.Fatalf("expected ProbeChannel to reject non-text channel, body=%s", string(body))
	}
}

func newTestClient(t *testing.T, apiBase string) (*Client, string, func()) {
	t.Helper()

	logDir := filepath.Join(t.TempDir(), "logs")
	logger, err := logging.New(logDir, true)
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}

	client := NewClient(model.DiscordConfig{APIBase: apiBase}, stubSessionProvider{
		session: model.SessionContext{
			Authorization:    "token",
			XSuperProperties: "xsp",
			UserAgent:        "ua",
			Locale:           "zh-CN",
			Timezone:         "Asia/Shanghai",
		},
	}, logger)
	client.client = &http.Client{}

	return client, logDir, func() {
		_ = logger.Close()
	}
}

func readLastLogRecord(t *testing.T, logDir string, closeLogger func()) logRecord {
	t.Helper()

	closeLogger()

	entries, err := os.ReadDir(logDir)
	if err != nil {
		t.Fatalf("read log dir: %v", err)
	}

	var logPath string
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "collector-") && strings.HasSuffix(entry.Name(), ".log") {
			logPath = filepath.Join(logDir, entry.Name())
			break
		}
	}
	if logPath == "" {
		t.Fatalf("expected collector log file in %s", logDir)
	}

	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read log file: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) == 0 {
		t.Fatal("expected at least one log line")
	}

	var record logRecord
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &record); err != nil {
		t.Fatalf("decode log record: %v", err)
	}
	return record
}

func readLastAuditRecord(t *testing.T, logDir string) restAuditRecord {
	t.Helper()

	entries, err := os.ReadDir(logDir)
	if err != nil {
		t.Fatalf("read log dir: %v", err)
	}

	var auditPath string
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "discord-rest-") && strings.HasSuffix(entry.Name(), ".ndjson") {
			auditPath = filepath.Join(logDir, entry.Name())
			break
		}
	}
	if auditPath == "" {
		t.Fatal("expected independent discord REST audit file")
	}

	data, err := os.ReadFile(auditPath)
	if err != nil {
		t.Fatalf("read audit file: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) == 0 {
		t.Fatal("expected at least one audit line")
	}

	var record restAuditRecord
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &record); err != nil {
		t.Fatalf("decode audit record: %v", err)
	}
	return record
}

func assertStringField(t *testing.T, fields map[string]any, key, want string) {
	t.Helper()

	got, ok := fields[key].(string)
	if !ok {
		t.Fatalf("expected string field %q, got %#v", key, fields[key])
	}
	if got != want {
		t.Fatalf("unexpected field %q: got=%q want=%q", key, got, want)
	}
}

func assertNumberField(t *testing.T, fields map[string]any, key string, want int) {
	t.Helper()

	got, ok := fields[key].(float64)
	if !ok {
		t.Fatalf("expected numeric field %q, got %#v", key, fields[key])
	}
	if int(got) != want {
		t.Fatalf("unexpected field %q: got=%d want=%d", key, int(got), want)
	}
}
