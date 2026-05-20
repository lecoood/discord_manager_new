package app

import (
	"context"
	"fmt"
	"strings"

	"discord_manager/internal/cdp"
)

func (a *App) SnapshotCDPPageContext(ctx context.Context) (map[string]any, error) {
	tab := a.currentCDPTab()
	data := map[string]any{
		"connected":       cdpTabConnected(tab),
		"tab":             sanitizeCDPTab(tab),
		"session_context": a.snapshotSessionContext(),
	}
	if !cdpTabConnected(tab) {
		data["reason"] = "cdp_not_connected"
		return data, nil
	}

	pageContext, err := a.cdpClient.GetPageContext(ctx)
	if err != nil {
		return nil, err
	}
	data["page_context"] = pageContext
	return data, nil
}

func (a *App) SnapshotDiscordRuntime(ctx context.Context) (map[string]any, error) {
	tab := a.currentCDPTab()
	sessionContext := a.snapshotSessionContext()
	collectionTarget := a.snapshotCurrentCollectionTarget()

	data := map[string]any{
		"connected":         cdpTabConnected(tab),
		"tab":               sanitizeCDPTab(tab),
		"session_context":   sessionContext,
		"collection_target": collectionTarget,
	}
	if !cdpTabConnected(tab) {
		data["reason"] = "cdp_not_connected"
		return data, nil
	}

	snapshot, err := a.cdpClient.GetDiscordRuntimeSnapshot(ctx)
	if err != nil {
		return nil, err
	}

	data["page_context"] = cdp.PageContext{
		Href:            snapshot.Href,
		Pathname:        snapshot.Pathname,
		Referrer:        snapshot.Referrer,
		Title:           snapshot.Title,
		VisibilityState: snapshot.VisibilityState,
		HasFocus:        snapshot.HasFocus,
	}
	data["runtime"] = snapshot
	data["matches_collection_target"] = buildCDPTargetMatch(snapshot.SelectedGuildID, snapshot.SelectedChannelID, collectionTarget.GuildID, collectionTarget.ChildChannelID)
	data["matches_session_context"] = buildCDPTargetMatch(snapshot.SelectedGuildID, snapshot.SelectedChannelID, sessionContext.GuildID, sessionContext.ChannelID)
	return data, nil
}

func (a *App) debugEvaluateCDP(ctx context.Context, expression string) (any, error) {
	expression = strings.TrimSpace(expression)
	if expression == "" {
		return nil, fmt.Errorf("expression is required")
	}

	tab := a.currentCDPTab()
	if !cdpTabConnected(tab) {
		return nil, fmt.Errorf("cdp client is not connected")
	}
	return a.cdpClient.EvaluateValue(ctx, expression)
}

func (a *App) currentCDPTab() cdp.Tab {
	if a == nil || a.cdpClient == nil {
		return cdp.Tab{}
	}
	return a.cdpClient.CurrentTab()
}

func cdpTabConnected(tab cdp.Tab) bool {
	return strings.TrimSpace(tab.ID) != "" || strings.TrimSpace(tab.WebSocketDebuggerURL) != ""
}

func sanitizeCDPTab(tab cdp.Tab) map[string]any {
	return map[string]any{
		"id":    tab.ID,
		"type":  tab.Type,
		"title": tab.Title,
		"url":   tab.URL,
	}
}

func buildCDPTargetMatch(selectedGuildID string, selectedChannelID string, targetGuildID string, targetChannelID string) map[string]any {
	selectedGuildID = strings.TrimSpace(selectedGuildID)
	selectedChannelID = strings.TrimSpace(selectedChannelID)
	targetGuildID = strings.TrimSpace(targetGuildID)
	targetChannelID = strings.TrimSpace(targetChannelID)

	guildMatched := targetGuildID != "" && selectedGuildID == targetGuildID
	channelMatched := targetChannelID != "" && selectedChannelID == targetChannelID
	overallMatched := false
	if targetGuildID != "" || targetChannelID != "" {
		overallMatched = (targetGuildID == "" || guildMatched) && (targetChannelID == "" || channelMatched)
	}

	return map[string]any{
		"selected_guild_id":   selectedGuildID,
		"selected_channel_id": selectedChannelID,
		"target_guild_id":     targetGuildID,
		"target_channel_id":   targetChannelID,
		"guild_matched":       guildMatched,
		"channel_matched":     channelMatched,
		"overall_matched":     overallMatched,
	}
}
