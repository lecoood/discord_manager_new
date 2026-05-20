package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"discord_manager/internal/logging"
	"discord_manager/internal/model"
)

const legacyUserAgent = "Mozilla/5.0 (Windows NT 6.1; WOW64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/50.0.2661.87 Safari/537.36"

const (
	loginPath         = "/api/v1/auth/login"
	anchorsPath       = "/api/v1/anchors"
	memberBatchesPath = "/api/v1/members/batches"
)

type loginResponseEnvelope struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		AccessToken string `json:"accessToken"`
		MemberID    string `json:"memberId"`
		ExpiresAt   string `json:"expiresAt"`
	} `json:"data"`
}

type responseEnvelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

type Client struct {
	cfg    model.BackendConfig
	logger *logging.Logger
	http   *http.Client

	diagMu      sync.RWMutex
	diagnostics model.BackendDiagnostics

	deviceCodeOnce  sync.Once
	deviceCodeValue string
	deviceCodeMeta  deviceCodeMeta
	deviceCodeErr   error
}

func NewClient(cfg model.BackendConfig, logger *logging.Logger, timeout time.Duration) *Client {
	return &Client{
		cfg:    cfg,
		logger: logger,
		http: &http.Client{
			Timeout: timeout,
		},
	}
}

func (c *Client) Enabled() bool {
	return c.cfg.Enabled
}

func (c *Client) ReadyForLogin() bool {
	return strings.TrimSpace(c.cfg.BaseURL) != "" &&
		strings.TrimSpace(c.cfg.Username) != "" &&
		strings.TrimSpace(c.cfg.Password) != ""
}

func (c *Client) Diagnostics() model.BackendDiagnostics {
	c.diagMu.RLock()
	defer c.diagMu.RUnlock()

	diag := c.diagnostics
	if c.diagnostics.LastLogin != nil {
		copy := *c.diagnostics.LastLogin
		diag.LastLogin = &copy
	}
	if c.diagnostics.LastAnchorUpload != nil {
		copy := *c.diagnostics.LastAnchorUpload
		diag.LastAnchorUpload = &copy
	}
	if c.diagnostics.LastCustomerUpload != nil {
		copy := *c.diagnostics.LastCustomerUpload
		diag.LastCustomerUpload = &copy
	}
	return diag
}

func (c *Client) Login(ctx context.Context) (model.BackendSession, error) {
	if !c.cfg.Enabled {
		err := fmt.Errorf("backend support is disabled")
		c.recordOperation(model.BackendOperationDiagnostics{
			Time:      time.Now(),
			Operation: "login",
			URL:       strings.TrimRight(c.cfg.BaseURL, "/") + loginPath,
			Success:   false,
			Error:     err.Error(),
		})
		return model.BackendSession{}, err
	}
	if !c.ReadyForLogin() {
		err := fmt.Errorf("backend credentials are incomplete")
		c.recordOperation(model.BackendOperationDiagnostics{
			Time:      time.Now(),
			Operation: "login",
			URL:       strings.TrimRight(c.cfg.BaseURL, "/") + loginPath,
			Success:   false,
			Error:     err.Error(),
			Username:  c.cfg.Username,
		})
		return model.BackendSession{}, err
	}

	deviceCode := c.deviceCode()
	body, err := json.Marshal(map[string]string{
		"username":   c.cfg.Username,
		"password":   c.cfg.Password,
		"deviceCode": deviceCode,
	})
	if err != nil {
		err = fmt.Errorf("marshal login payload: %w", err)
		c.recordOperation(model.BackendOperationDiagnostics{
			Time:             time.Now(),
			Operation:        "login",
			URL:              strings.TrimRight(c.cfg.BaseURL, "/") + loginPath,
			RequestBytes:     len(body),
			Success:          false,
			Error:            err.Error(),
			Username:         c.cfg.Username,
			DeviceCodeLength: len(deviceCode),
		})
		return model.BackendSession{}, err
	}

	respBody, statusCode, err := c.postJSON(ctx, loginPath, body, "")
	loginDiag := model.BackendOperationDiagnostics{
		Time:                time.Now(),
		Operation:           "login",
		URL:                 strings.TrimRight(c.cfg.BaseURL, "/") + loginPath,
		RequestBytes:        len(body),
		ResponseStatusCode:  statusCode,
		ResponseBytes:       len(respBody),
		ResponseBodyPreview: responsePreview(respBody),
		Success:             err == nil,
		Username:            c.cfg.Username,
		DeviceCodeLength:    len(deviceCode),
	}
	if err != nil {
		loginDiag.Error = err.Error()
		c.recordOperation(loginDiag)
		return model.BackendSession{}, err
	}

	var envelope loginResponseEnvelope
	if err := json.Unmarshal(respBody, &envelope); err != nil {
		loginDiag.Success = false
		loginDiag.Error = fmt.Sprintf("decode login response: %v", err)
		c.recordOperation(loginDiag)
		return model.BackendSession{}, fmt.Errorf("decode backend login response: %w", err)
	}

	if envelope.Code != 0 && envelope.Code != 200 {
		err := fmt.Errorf("backend login failed: code=%d message=%s", envelope.Code, envelope.Message)
		loginDiag.Success = false
		loginDiag.Error = err.Error()
		c.recordOperation(loginDiag)
		return model.BackendSession{}, err
	}

	session := model.BackendSession{
		AccessToken: envelope.Data.AccessToken,
		MemberID:    envelope.Data.MemberID,
		ExpiresAt:   envelope.Data.ExpiresAt,
		RawBody:     append([]byte(nil), respBody...),
	}
	if session.AccessToken == "" || session.MemberID == "" {
		err := fmt.Errorf("backend login response missing accessToken/memberId")
		loginDiag.Success = false
		loginDiag.Error = err.Error()
		c.recordOperation(loginDiag)
		return model.BackendSession{}, err
	}

	loginDiag.MemberID = session.MemberID
	loginDiag.HasAccessToken = session.AccessToken != ""
	c.recordOperation(loginDiag)
	c.logger.Info("backend", "backend login succeeded", "member_id", session.MemberID, "expires_at", session.ExpiresAt)
	return session, nil
}

func (c *Client) UploadAnchorData(ctx context.Context, req model.AnchorUploadRequest) ([]byte, error) {
	payload := map[string]any{
		"memberId": req.Session.MemberID,
		"record":   req.Record,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		err = fmt.Errorf("marshal anchor payload: %w", err)
		c.recordOperation(model.BackendOperationDiagnostics{
			Time:           time.Now(),
			Operation:      "anchor_upload",
			URL:            strings.TrimRight(c.cfg.BaseURL, "/") + anchorsPath,
			Success:        false,
			Error:          err.Error(),
			MemberID:       req.Session.MemberID,
			HasAccessToken: req.Session.AccessToken != "",
			RequestBytes:   len(body),
		})
		return nil, err
	}

	respBody, statusCode, err := c.postJSON(ctx, anchorsPath, body, req.Session.AccessToken)
	trace := model.BackendOperationDiagnostics{
		Time:                time.Now(),
		Operation:           "anchor_upload",
		URL:                 strings.TrimRight(c.cfg.BaseURL, "/") + anchorsPath,
		RequestBytes:        len(body),
		ResponseStatusCode:  statusCode,
		ResponseBytes:       len(respBody),
		ResponseBodyPreview: responsePreview(respBody),
		Success:             err == nil,
		MemberID:            req.Session.MemberID,
		HasAccessToken:      req.Session.AccessToken != "",
	}
	if err != nil {
		trace.Error = err.Error()
		c.recordOperation(trace)
		return nil, err
	}
	if err := validateEnvelope(respBody); err != nil {
		trace.Success = false
		trace.Error = err.Error()
		c.recordOperation(trace)
		return nil, err
	}

	c.recordOperation(trace)
	c.logger.Info("backend", "anchor data uploaded", "member_id", req.Session.MemberID, "bytes", len(respBody))
	return respBody, nil
}

func (c *Client) UploadCustomerData(ctx context.Context, req model.CustomerUploadRequest) ([]byte, error) {
	payload := map[string]any{
		"memberId": req.Session.MemberID,
		"items":    req.Items,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		err = fmt.Errorf("marshal customer payload: %w", err)
		c.recordOperation(model.BackendOperationDiagnostics{
			Time:           time.Now(),
			Operation:      "customer_upload",
			URL:            strings.TrimRight(c.cfg.BaseURL, "/") + memberBatchesPath,
			Success:        false,
			Error:          err.Error(),
			MemberID:       req.Session.MemberID,
			DataCount:      len(req.Items),
			HasAccessToken: req.Session.AccessToken != "",
			RequestBytes:   len(body),
		})
		return nil, err
	}

	respBody, statusCode, err := c.postJSON(ctx, memberBatchesPath, body, req.Session.AccessToken)
	trace := model.BackendOperationDiagnostics{
		Time:                time.Now(),
		Operation:           "customer_upload",
		URL:                 strings.TrimRight(c.cfg.BaseURL, "/") + memberBatchesPath,
		RequestBytes:        len(body),
		ResponseStatusCode:  statusCode,
		ResponseBytes:       len(respBody),
		ResponseBodyPreview: responsePreview(respBody),
		Success:             err == nil,
		MemberID:            req.Session.MemberID,
		DataCount:           len(req.Items),
		HasAccessToken:      req.Session.AccessToken != "",
	}
	if err != nil {
		trace.Error = err.Error()
		c.recordOperation(trace)
		return nil, err
	}
	if err := validateEnvelope(respBody); err != nil {
		trace.Success = false
		trace.Error = err.Error()
		c.recordOperation(trace)
		return nil, err
	}

	c.recordOperation(trace)
	c.logger.Info("backend", "customer data uploaded", "member_id", req.Session.MemberID, "count", len(req.Items), "bytes", len(respBody))
	return respBody, nil
}

func (c *Client) postJSON(ctx context.Context, path string, body []byte, backendToken string) ([]byte, int, error) {
	url := strings.TrimRight(c.cfg.BaseURL, "/") + path
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, 0, fmt.Errorf("create backend request %s: %w", path, err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Connection", "keep-alive")
	req.Header.Set("User-Agent", legacyUserAgent)
	if backendToken != "" {
		req.Header.Set("Authorization", "Bearer "+backendToken)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("do backend request %s: %w", path, err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("read backend response %s: %w", path, err)
	}
	if resp.StatusCode >= 400 {
		return respBody, resp.StatusCode, fmt.Errorf("backend request %s failed: %s body=%s", path, resp.Status, string(respBody))
	}
	return respBody, resp.StatusCode, nil
}

func validateEnvelope(raw []byte) error {
	var envelope responseEnvelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return fmt.Errorf("decode response envelope: %w", err)
	}
	if envelope.Code != 0 && envelope.Code != 200 {
		return fmt.Errorf("backend request failed: code=%d message=%s", envelope.Code, envelope.Message)
	}
	return nil
}

func (c *Client) deviceCode() string {
	c.deviceCodeOnce.Do(func() {
		if strings.TrimSpace(c.cfg.DeviceCode) != "" {
			c.logger.Warn("backend", "backend.device_code is ignored; runtime-generated device fingerprint is used")
		}

		c.deviceCodeValue, c.deviceCodeMeta, c.deviceCodeErr = generateDeviceCode()

		fields := []any{
			"machine_guid", c.deviceCodeMeta.HasMachineGuid,
			"volume_serial", c.deviceCodeMeta.HasVolumeSerial,
			"hostname", c.deviceCodeMeta.HasHostname,
			"system_drive", c.deviceCodeMeta.SystemDrive,
			"device_code_len", len(c.deviceCodeValue),
		}
		if c.deviceCodeErr != nil {
			fields = append(fields, "error", c.deviceCodeErr.Error())
			c.logger.Warn("backend", "deviceCode generated with degraded fingerprint", fields...)
			return
		}
		c.logger.Debug("backend", "deviceCode generated", fields...)
	})

	return c.deviceCodeValue
}

func (c *Client) recordOperation(trace model.BackendOperationDiagnostics) {
	c.diagMu.Lock()
	defer c.diagMu.Unlock()

	c.diagnostics.UpdatedAt = trace.Time
	switch trace.Operation {
	case "login":
		copy := trace
		c.diagnostics.LastLogin = &copy
	case "anchor_upload":
		copy := trace
		c.diagnostics.LastAnchorUpload = &copy
	case "customer_upload":
		copy := trace
		c.diagnostics.LastCustomerUpload = &copy
	}
}

func responsePreview(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	preview := strings.TrimSpace(string(body))
	preview = strings.ReplaceAll(preview, "\r", " ")
	preview = strings.ReplaceAll(preview, "\n", " ")
	const maxPreview = 512
	if len(preview) > maxPreview {
		preview = preview[:maxPreview] + "...(truncated)"
	}
	return preview
}
