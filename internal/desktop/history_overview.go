package desktop

import (
	"context"
	"fmt"
	"path/filepath"
	"time"
)

type FrontendHistoryOverview struct {
	Available                bool   `json:"available"`
	DatabasePath             string `json:"databasePath"`
	IndexedRunCount          int    `json:"indexedRunCount"`
	IndexedAccountCount      int    `json:"indexedAccountCount"`
	IndexedDeviceCount       int    `json:"indexedDeviceCount"`
	LatestRunID              string `json:"latestRunId"`
	LatestRunStatus          string `json:"latestRunStatus"`
	LatestIndexedAt          string `json:"latestIndexedAt"`
	LatestGuildCompleted     int    `json:"latestGuildCompleted"`
	LatestGuildTotal         int    `json:"latestGuildTotal"`
	LatestChannelCompleted   int    `json:"latestChannelCompleted"`
	LatestChannelFailed      int    `json:"latestChannelFailed"`
	LatestAccountIdentityID  string `json:"latestAccountIdentityId"`
	LatestAccountLabel       string `json:"latestAccountLabel"`
	LatestDeviceID           string `json:"latestDeviceId"`
	LiveRuntimePresent       bool   `json:"liveRuntimePresent"`
	LiveRunID                string `json:"liveRunId"`
	LiveAccountIdentityID    string `json:"liveAccountIdentityId"`
	LiveAccountLabel         string `json:"liveAccountLabel"`
	LiveDeviceID             string `json:"liveDeviceId"`
	LiveIndexed              bool   `json:"liveIndexed"`
}

func (b *BridgeService) LoadHistoryOverview() (FrontendHistoryOverview, error) {
	if b == nil {
		return FrontendHistoryOverview{}, fmt.Errorf("bridge service is nil")
	}

	liveRuntimePresent, liveIdentity := b.currentLiveRunIdentity()
	overview := FrontendHistoryOverview{
		Available:             false,
		DatabasePath:          DefaultHistoryDBPath(b.baseDir),
		LiveRuntimePresent:    liveRuntimePresent,
		LiveRunID:             liveIdentity.RunID,
		LiveAccountIdentityID: liveIdentity.AccountIdentityID,
		LiveAccountLabel:      liveIdentity.AccountLabel,
		LiveDeviceID:          liveIdentity.DeviceID,
	}

	if _, err := b.syncHistoryIndex(); err != nil && !isRuntimeMissingForIndex(err) {
		return overview, nil
	}

	index, err := b.ensureHistoryIndex()
	if err != nil {
		return overview, nil
	}
	overview.DatabasePath = index.Path()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	runCount, err := index.CountRuns(ctx)
	if err != nil {
		return overview, nil
	}
	accountSummary, err := index.AccountSummary(ctx)
	if err != nil {
		return overview, nil
	}
	runs, err := index.ListRuns(ctx, 1)
	if err != nil {
		return overview, nil
	}

	overview.Available = true
	overview.IndexedRunCount = runCount
	overview.IndexedAccountCount = accountSummary.AccountCount
	overview.IndexedDeviceCount = accountSummary.DeviceCount

	if len(runs) == 0 {
		return overview, nil
	}

	latest := runs[0]
	overview.LatestRunID = latest.RunID
	overview.LatestRunStatus = latest.RunStatus
	overview.LatestIndexedAt = latest.IndexedAt
	overview.LatestGuildCompleted = latest.GuildCompleted
	overview.LatestGuildTotal = latest.GuildTotal
	overview.LatestChannelCompleted = latest.ChannelCompleted
	overview.LatestChannelFailed = latest.ChannelFailed
	overview.LatestAccountIdentityID = latest.AccountIdentityID
	overview.LatestAccountLabel = firstNonEmpty(latest.AccountLabel, latest.AccountIdentityID)
	overview.LatestDeviceID = latest.DeviceID
	overview.LiveIndexed = liveIdentity.RunID != "" && liveIdentity.RunID == latest.RunID
	return overview, nil
}

func (b *BridgeService) currentLiveRunIdentity() (bool, runtimeIdentity) {
	if b == nil {
		return false, runtimeIdentity{}
	}

	liveRoot := b.primaryRuntimeRoot()
	if !hasAllAbsoluteFiles([]string{
		filepath.Join(liveRoot, "run-summary.json"),
		filepath.Join(liveRoot, "collection-progress.json"),
	}) {
		return false, runtimeIdentity{}
	}

	snapshot, err := loadRuntimeSnapshot(liveRoot)
	if err != nil {
		return true, runtimeIdentity{}
	}
	identity := deriveRuntimeIdentity(liveRoot, managedProfileRuntimeData{
		Browser:     snapshot.Browser,
		Progress:    snapshot.Progress,
		RunSummary:  snapshot.RunSummary,
		CurrentUser: snapshot.CurrentUser,
	}, nil)
	return true, identity
}
