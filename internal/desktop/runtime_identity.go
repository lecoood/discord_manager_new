package desktop

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strings"
)

type runtimeIdentity struct {
	DeviceID          string `json:"device_id,omitempty"`
	DeviceLabel       string `json:"device_label,omitempty"`
	AccountIdentityID string `json:"account_identity_id,omitempty"`
	AccountLabel      string `json:"account_label,omitempty"`
	AccountSessionID  string `json:"account_session_id,omitempty"`
	RunID             string `json:"run_id,omitempty"`
	RuntimeRoot       string `json:"runtime_root,omitempty"`
}

func deriveRuntimeIdentity(runtimeRoot string, data managedProfileRuntimeData, profile *ManagedProfileRecord) runtimeIdentity {
	root := filepath.Clean(strings.TrimSpace(runtimeRoot))

	deviceID := inferDeviceIDFromRuntimeRoot(root)
	deviceLabel := ""
	if profile != nil {
		deviceID = firstNonEmpty(strings.TrimSpace(profile.DeviceID), deviceID)
		deviceLabel = firstNonEmpty(strings.TrimSpace(profile.DisplayName), fmt.Sprintf("Device %d", profile.DebugPort))
	}
	if deviceLabel == "" {
		deviceLabel = firstNonEmpty(strings.TrimSpace(data.CurrentUser.GlobalName), strings.TrimSpace(data.CurrentUser.Username), deviceID)
	}

	accountIdentityID := strings.TrimSpace(data.CurrentUser.ID)
	accountLabel := firstNonEmpty(
		strings.TrimSpace(data.CurrentUser.GlobalName),
		strings.TrimSpace(data.CurrentUser.Username),
	)
	if profile != nil {
		accountIdentityID = firstNonEmpty(accountIdentityID, strings.TrimSpace(profile.LastKnownUser.DiscordUserID))
		accountLabel = firstNonEmpty(
			accountLabel,
			strings.TrimSpace(profile.LastKnownUser.GlobalName),
			strings.TrimSpace(profile.LastKnownUser.Username),
		)
	}
	if accountLabel == "" {
		accountLabel = firstNonEmpty(deviceLabel, deviceID)
	}

	runID := deriveRunID(data.RunSummary, data.Progress, root)
	accountSessionID := deriveAccountSessionID(
		deviceID,
		accountIdentityID,
		zeroTimeString(data.Browser.StartedAt),
		data.RunSummary.StartedAt,
		runID,
	)

	return runtimeIdentity{
		DeviceID:          deviceID,
		DeviceLabel:       deviceLabel,
		AccountIdentityID: accountIdentityID,
		AccountLabel:      accountLabel,
		AccountSessionID:  accountSessionID,
		RunID:             runID,
		RuntimeRoot:       root,
	}
}

func inferDeviceIDFromRuntimeRoot(runtimeRoot string) string {
	root := filepath.Clean(strings.TrimSpace(runtimeRoot))
	base := strings.TrimSpace(filepath.Base(root))
	if base == "" || base == "." || base == string(filepath.Separator) {
		return "runtime"
	}
	return sanitizeIdentifier(base)
}

func deriveAccountSessionID(deviceID string, accountIdentityID string, browserStartedAt string, runStartedAt string, runID string) string {
	deviceID = strings.TrimSpace(deviceID)
	accountIdentityID = strings.TrimSpace(accountIdentityID)
	if deviceID == "" || accountIdentityID == "" {
		return ""
	}

	seed := firstNonEmpty(strings.TrimSpace(browserStartedAt), strings.TrimSpace(runStartedAt), strings.TrimSpace(runID))
	if seed == "" {
		seed = accountIdentityID
	}

	sum := sha1.Sum([]byte(deviceID + "|" + accountIdentityID + "|" + seed))
	return "session_" + hex.EncodeToString(sum[:8])
}
