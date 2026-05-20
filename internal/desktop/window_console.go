package desktop

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"discord_manager/internal/model"
)

const defaultUserPoolBaseURL = "http://119.45.194.30:8080"

type FrontendUserPoolStatus struct {
	BaseURL   string `json:"baseUrl"`
	Remaining int    `json:"remaining"`
	Healthy   bool   `json:"healthy"`
	CheckedAt string `json:"checkedAt,omitempty"`
	Error     string `json:"error,omitempty"`
}

type FrontendManagedWindowLogEntry struct {
	ID      string `json:"id"`
	Time    string `json:"time,omitempty"`
	Level   string `json:"level"`
	Module  string `json:"module"`
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"`
}

type windowConsoleResolution struct {
	ObservedAt          string `json:"observed_at"`
	GuildID             string `json:"guild_id"`
	GuildName           string `json:"guild_name"`
	SelectedChannelID   string `json:"selected_channel_id"`
	SelectedChannelName string `json:"selected_channel_name"`
	Status              string `json:"status"`
	LastError           string `json:"last_error"`
}

type windowConsoleAttempt struct {
	ObservedAt        string `json:"observed_at"`
	GuildID           string `json:"guild_id"`
	GuildName         string `json:"guild_name"`
	ChannelID         string `json:"channel_id"`
	ChannelName       string `json:"channel_name"`
	Attempt           int    `json:"attempt"`
	Result            string `json:"result"`
	FailureReason     string `json:"failure_reason"`
	MembersObserved   int    `json:"members_observed"`
	MemberPages       int    `json:"member_pages"`
	MaintenanceCount  int    `json:"maintenance_count"`
	StallCount        int    `json:"stall_count"`
	DurationMS        int    `json:"duration_ms"`
	FirstValidSignalAt string `json:"first_valid_signal_at"`
}

func (b *BridgeService) RefreshManagedChrome(deviceID string) FrontendCommandResult {
	trimmedDeviceID := strings.TrimSpace(deviceID)
	if trimmedDeviceID == "" {
		return warningMessage("Managed device id is required.")
	}

	snapshot := b.snapshotManagedRuntime(trimmedDeviceID)
	if snapshot.app == nil {
		return warningMessage("Managed Chrome runtime is not running for this device.")
	}
	if err := snapshot.app.ReloadBrowserTab(nil); err != nil {
		return criticalResult(err)
	}
	return positiveMessage("Managed Chrome tab refreshed.")
}

func (b *BridgeService) LoadUserPoolStatus() FrontendUserPoolStatus {
	status := FrontendUserPoolStatus{
		BaseURL:   defaultUserPoolBaseURL,
		Remaining: 0,
		Healthy:   false,
		CheckedAt: time.Now().Format(time.RFC3339Nano),
	}

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(defaultUserPoolBaseURL + "/users/count")
	if err != nil {
		status.Error = err.Error()
		return status
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		status.Error = fmt.Sprintf("user pool server returned HTTP %d", resp.StatusCode)
		return status
	}

	var payload struct {
		Count int `json:"count"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		status.Error = err.Error()
		return status
	}

	status.Remaining = payload.Count
	status.Healthy = true
	return status
}

func (b *BridgeService) LoadManagedWindowLogs(deviceID string, limit int) ([]FrontendManagedWindowLogEntry, error) {
	trimmedDeviceID := strings.TrimSpace(deviceID)
	if trimmedDeviceID == "" {
		return nil, fmt.Errorf("managed device id is required")
	}
	if limit <= 0 {
		limit = 4
	}

	profiles, err := b.loadManagedProfiles()
	if err != nil {
		return nil, err
	}
	index := findManagedProfileIndex(profiles, trimmedDeviceID)
	if index < 0 {
		return nil, fmt.Errorf("managed device %s was not found", trimmedDeviceID)
	}
	profile := profiles[index]
	runtimeData, _ := b.readManagedProfileRuntimeData(profile.RuntimeRoot)
	entries := buildManagedWindowLogEntries(profile.RuntimeRoot, runtimeData)
	if len(entries) > limit {
		entries = entries[:limit]
	}
	return entries, nil
}

func buildManagedWindowLogEntries(runtimeRoot string, runtimeData managedProfileRuntimeData) []FrontendManagedWindowLogEntry {
	root := strings.TrimSpace(runtimeRoot)
	if root == "" {
		return nil
	}

	entries := make([]FrontendManagedWindowLogEntry, 0, 8)
	progress := runtimeData.Progress
	session := runtimeData.Session

	if !progress.UpdatedAt.IsZero() || strings.TrimSpace(progress.RunStatus) != "" || strings.TrimSpace(progress.LastError) != "" {
		level := "info"
		if strings.TrimSpace(progress.LastError) != "" || strings.EqualFold(strings.TrimSpace(progress.RunStatus), "failed") {
			level = "warning"
		}

		statusLabel := firstNonEmpty(progress.RunStatus, "idle")
		message := fmt.Sprintf("Runtime %s", statusLabel)
		if strings.TrimSpace(progress.CurrentGuildName) != "" || strings.TrimSpace(progress.CurrentChildName) != "" {
			message = fmt.Sprintf(
				"Runtime %s on %s / %s",
				statusLabel,
				firstNonEmpty(progress.CurrentGuildName, progress.CurrentGuildID, "--"),
				firstNonEmpty(progress.CurrentChildName, progress.CurrentChildID, "--"),
			)
		}
		entries = append(entries, FrontendManagedWindowLogEntry{
			ID:      "runtime-status",
			Time:    zeroTimeString(progress.UpdatedAt),
			Level:   level,
			Module:  "runtime",
			Message: message,
			Detail:  marshalPrettyJSONString(progress),
		})
	}

	if !session.UpdatedAt.IsZero() || strings.TrimSpace(session.CurrentPageURL) != "" {
		level := "info"
		message := "Waiting for Discord session"
		if session.Ready {
			message = fmt.Sprintf(
				"Discord session ready on %s",
				firstNonEmpty(session.CurrentPathname, session.CurrentPageURL, "--"),
			)
		}
		entries = append(entries, FrontendManagedWindowLogEntry{
			ID:      "session-status",
			Time:    zeroTimeString(session.UpdatedAt),
			Level:   level,
			Module:  "session",
			Message: message,
			Detail:  marshalPrettyJSONString(session),
		})
	}

	resolutions, _ := readNDJSONFile[windowConsoleResolution](filepath.Join(root, "collection-target-resolution.ndjson"))
	for index := len(resolutions) - 1; index >= 0; index-- {
		resolution := resolutions[index]
		level := "info"
		message := fmt.Sprintf(
			"Selected %s for %s",
			firstNonEmpty(resolution.SelectedChannelName, resolution.SelectedChannelID, "--"),
			firstNonEmpty(resolution.GuildName, resolution.GuildID, "--"),
		)
		if strings.Contains(strings.ToLower(strings.TrimSpace(resolution.Status)), "fail") || strings.TrimSpace(resolution.LastError) != "" {
			level = "warning"
			message = fmt.Sprintf(
				"Channel selection needs attention for %s",
				firstNonEmpty(resolution.GuildName, resolution.GuildID, "--"),
			)
		}
		entries = append(entries, FrontendManagedWindowLogEntry{
			ID:      fmt.Sprintf("resolution-%d", index),
			Time:    resolution.ObservedAt,
			Level:   level,
			Module:  "resolver",
			Message: message,
			Detail:  marshalPrettyJSONString(resolution),
		})
	}

	attempts, _ := readNDJSONFile[windowConsoleAttempt](filepath.Join(root, "collection-channel-attempts.ndjson"))
	for index := len(attempts) - 1; index >= 0; index-- {
		attempt := attempts[index]
		level := "info"
		message := fmt.Sprintf(
			"Collected %s on attempt %d",
			firstNonEmpty(attempt.ChannelName, attempt.ChannelID, "--"),
			maxInt(attempt.Attempt, 1),
		)
		if strings.TrimSpace(attempt.Result) != "success" {
			level = "warning"
			message = fmt.Sprintf(
				"Attempt %d failed on %s",
				maxInt(attempt.Attempt, 1),
				firstNonEmpty(attempt.ChannelName, attempt.ChannelID, "--"),
			)
		}
		entries = append(entries, FrontendManagedWindowLogEntry{
			ID:      fmt.Sprintf("attempt-%d", index),
			Time:    attempt.ObservedAt,
			Level:   level,
			Module:  "collector",
			Message: message,
			Detail:  marshalPrettyJSONString(attempt),
		})
	}

	gateway, _ := readJSONFile[model.GatewayDiagnostics](filepath.Join(root, "gateway", "diagnostics.json"))
	if !gateway.UpdatedAt.IsZero() || strings.TrimSpace(string(gateway.SessionStatus)) != "" {
		level := "info"
		if gateway.ReconnectCount > 0 || strings.EqualFold(strings.TrimSpace(string(gateway.SessionStatus)), "disconnected") {
			level = "warning"
		}
		entries = append(entries, FrontendManagedWindowLogEntry{
			ID:      "gateway-status",
			Time:    zeroTimeString(gateway.UpdatedAt),
			Level:   level,
			Module:  "gateway",
			Message: fmt.Sprintf("Gateway %s, reconnects %d", firstNonEmpty(string(gateway.SessionStatus), "idle"), gateway.ReconnectCount),
			Detail:  marshalPrettyJSONString(gateway),
		})
	}

	backend, _ := readJSONFile[model.BackendDiagnostics](filepath.Join(root, "backend-diagnostics.json"))
	if operation := latestBackendOperationForConsole(backend); operation != nil {
		level := "info"
		message := fmt.Sprintf("Backend %s succeeded", firstNonEmpty(operation.Operation, "request"))
		if !operation.Success {
			level = "warning"
			message = fmt.Sprintf("Backend %s failed", firstNonEmpty(operation.Operation, "request"))
		}
		entries = append(entries, FrontendManagedWindowLogEntry{
			ID:      "backend-status",
			Time:    zeroTimeString(operation.Time),
			Level:   level,
			Module:  "backend",
			Message: message,
			Detail:  marshalPrettyJSONString(operation),
		})
	}

	sort.SliceStable(entries, func(i, j int) bool {
		return managedWindowLogSortTime(entries[i].Time).After(managedWindowLogSortTime(entries[j].Time))
	})

	return entries
}

func latestBackendOperationForConsole(backend model.BackendDiagnostics) *model.BackendOperationDiagnostics {
	for _, operation := range []*model.BackendOperationDiagnostics{
		backend.LastCustomerUpload,
		backend.LastAnchorUpload,
		backend.LastLogin,
	} {
		if operation != nil {
			return operation
		}
	}
	return nil
}

func managedWindowLogSortTime(value string) time.Time {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return time.Time{}
	}

	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05",
	}
	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, trimmed); err == nil {
			return parsed
		}
	}
	return time.Time{}
}
