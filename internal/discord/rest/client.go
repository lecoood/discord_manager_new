package rest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"discord_manager/internal/logging"
	"discord_manager/internal/model"
)

type RequestError struct {
	URL          string
	StatusCode   int
	Status       string
	ResponseBody string
}

func (e *RequestError) Error() string {
	return fmt.Sprintf("discord request failed: %s", e.Status)
}

type SessionProvider interface {
	Snapshot() model.SessionContext
}

type Client struct {
	cfg     model.DiscordConfig
	logger  *logging.Logger
	session SessionProvider
	client  *http.Client
}

type requestSpec struct {
	Name      string
	URL       string
	GuildID   string
	ChannelID string
}

type auditRecord struct {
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

const (
	requestResultSuccess            = "success"
	requestResultHTTPError          = "http_error"
	requestResultTransportError     = "transport_error"
	requestResultContextDeadline    = "context_deadline_exceeded"
	requestResultContextCanceled    = "context_canceled"
	requestResultSessionNotReady    = "session_not_ready"
	requestResultCreateRequestError = "create_request_error"
	requestResultReadBodyError      = "read_body_error"
)

func NewClient(cfg model.DiscordConfig, session SessionProvider, logger *logging.Logger) *Client {
	return &Client{
		cfg:     cfg,
		logger:  logger,
		session: session,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (c *Client) GetCurrentUser(ctx context.Context) ([]byte, error) {
	return c.get(ctx, requestSpec{
		Name: "get_current_user",
		URL:  c.cfg.APIBase + "/users/@me",
	})
}

func (c *Client) GetGuilds(ctx context.Context) ([]byte, error) {
	return c.get(ctx, requestSpec{
		Name: "get_guilds",
		URL:  c.cfg.APIBase + "/users/@me/guilds",
	})
}

func (c *Client) GetGuild(ctx context.Context, guildID string) ([]byte, error) {
	return c.get(ctx, requestSpec{
		Name:    "get_guild",
		URL:     c.cfg.APIBase + "/guilds/" + guildID,
		GuildID: guildID,
	})
}

func (c *Client) GetGuildChannels(ctx context.Context, guildID string) ([]byte, error) {
	return c.get(ctx, requestSpec{
		Name:    "get_guild_channels",
		URL:     c.cfg.APIBase + "/guilds/" + guildID + "/channels",
		GuildID: guildID,
	})
}

func (c *Client) GetCurrentUserGuildMember(ctx context.Context, guildID string) ([]byte, error) {
	return c.get(ctx, requestSpec{
		Name:    "get_current_user_guild_member",
		URL:     c.cfg.APIBase + "/users/@me/guilds/" + guildID + "/member",
		GuildID: guildID,
	})
}

func (c *Client) GetChannel(ctx context.Context, channelID string) ([]byte, error) {
	return c.get(ctx, requestSpec{
		Name:      "get_channel",
		URL:       c.cfg.APIBase + "/channels/" + channelID,
		ChannelID: channelID,
	})
}

func (c *Client) ProbeChannel(ctx context.Context, channelID string) (bool, []byte, error) {
	body, err := c.GetChannel(ctx, channelID)
	if err != nil {
		return false, nil, err
	}

	probe, ok := parseChannelProbe(body)
	if !ok {
		return false, body, nil
	}
	return probe.Type == 0, body, nil
}

func (c *Client) get(ctx context.Context, spec requestSpec) ([]byte, error) {
	startedAt := time.Now()
	session := c.session.Snapshot()
	if session.Authorization == "" || session.XSuperProperties == "" {
		err := fmt.Errorf("session is not ready")
		c.logRequestCompletion("warn", spec, startedAt, 0, "", 0, requestResultSessionNotReady, err)
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, spec.URL, nil)
	if err != nil {
		wrapped := fmt.Errorf("create request: %w", err)
		c.logRequestCompletion("warn", spec, startedAt, 0, "", 0, requestResultCreateRequestError, wrapped)
		return nil, wrapped
	}

	for key, value := range c.buildHeaders(session) {
		req.Header.Set(key, value)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		wrapped := fmt.Errorf("do request: %w", err)
		c.logRequestCompletion("warn", spec, startedAt, 0, "", 0, classifyRequestFailure(err), wrapped)
		return nil, wrapped
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		wrapped := fmt.Errorf("read response body: %w", err)
		c.logRequestCompletion("warn", spec, startedAt, resp.StatusCode, "", 0, requestResultReadBodyError, wrapped)
		return nil, wrapped
	}
	bodyText := string(body)
	if resp.StatusCode >= 400 {
		requestErr := &RequestError{
			URL:          spec.URL,
			StatusCode:   resp.StatusCode,
			Status:       resp.Status,
			ResponseBody: bodyText,
		}
		c.logRequestCompletion("warn", spec, startedAt, resp.StatusCode, bodyText, len(body), requestResultHTTPError, requestErr)
		return nil, requestErr
	}

	c.logRequestCompletion("info", spec, startedAt, resp.StatusCode, bodyText, len(body), requestResultSuccess, nil)
	return body, nil
}

func classifyRequestFailure(err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return requestResultContextDeadline
	case errors.Is(err, context.Canceled):
		return requestResultContextCanceled
	default:
		return requestResultTransportError
	}
}

func (c *Client) logRequestCompletion(level string, spec requestSpec, startedAt time.Time, statusCode int, responseBody string, responseBytes int, result string, err error) {
	durationMS := time.Since(startedAt).Milliseconds()
	fields := []any{
		"request_name", spec.Name,
		"method", http.MethodGet,
		"url", spec.URL,
		"status_code", statusCode,
		"result", result,
		"duration_ms", durationMS,
		"bytes", responseBytes,
		"response_body", responseBody,
	}
	errorText := ""
	if spec.GuildID != "" {
		fields = append(fields, "guild_id", spec.GuildID)
	}
	if spec.ChannelID != "" {
		fields = append(fields, "channel_id", spec.ChannelID)
	}
	if err != nil {
		errorText = err.Error()
		fields = append(fields, "error", errorText)
	}

	switch level {
	case "info":
		c.logger.Info("discord_rest", "Discord REST request completed", fields...)
	case "error":
		c.logger.Error("discord_rest", "Discord REST request completed", fields...)
	default:
		c.logger.Warn("discord_rest", "Discord REST request completed", fields...)
	}

	if appendErr := c.logger.AppendNDJSON("discord-rest", auditRecord{
		Time:         time.Now().Format(time.RFC3339Nano),
		RequestName:  spec.Name,
		Method:       http.MethodGet,
		URL:          spec.URL,
		GuildID:      spec.GuildID,
		ChannelID:    spec.ChannelID,
		StatusCode:   statusCode,
		Result:       result,
		DurationMS:   durationMS,
		Bytes:        responseBytes,
		ResponseBody: responseBody,
		Error:        errorText,
	}); appendErr != nil {
		c.logger.Error("discord_rest", "failed to append independent REST audit log", "request_name", spec.Name, "url", spec.URL, "error", appendErr.Error())
	}
}

func (c *Client) buildHeaders(session model.SessionContext) map[string]string {
	return map[string]string{
		"Accept":             "*/*",
		"Accept-Language":    "zh-CN,zh;q=0.9",
		"Authorization":      session.Authorization,
		"Connection":         "keep-alive",
		"Host":               "discord.com",
		"Referer":            "https://discord.com/channels/@me",
		"Sec-Fetch-Dest":     "empty",
		"Sec-Fetch-Mode":     "cors",
		"Sec-Fetch-Site":     "same-origin",
		"User-Agent":         session.UserAgent,
		"X-Debug-Options":    "bugReporterEnabled",
		"X-Discord-Locale":   session.Locale,
		"X-Discord-Timezone": session.Timezone,
		"X-Super-Properties": session.XSuperProperties,
		"sec-ch-ua":          `"Google Chrome";v="141", "Not?A_Brand";v="8", "Chromium";v="141"`,
		"sec-ch-ua-mobile":   "?0",
		"sec-ch-ua-platform": `"Windows"`,
	}
}

type channelProbe struct {
	ID      string `json:"id"`
	GuildID string `json:"guild_id"`
	Name    string `json:"name"`
	Type    int    `json:"type"`
}

func parseChannelProbe(body []byte) (channelProbe, bool) {
	var probe channelProbe
	if err := json.Unmarshal(body, &probe); err != nil {
		return channelProbe{}, false
	}
	if probe.ID == "" {
		return channelProbe{}, false
	}
	return probe, true
}
