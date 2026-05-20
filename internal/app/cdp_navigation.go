package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"discord_manager/internal/cdp"
	"discord_manager/internal/model"
)

const cdpNavigationWaitTimeout = 20 * time.Second
const cdpPageActivationWaitTimeout = 10 * time.Second

func (a *App) ensureConcreteCollectionRoute(ctx context.Context, target model.CollectionTarget) error {
	targetPath := buildDiscordChannelPath(target.GuildID, target.ChildChannelID)
	pageContext, err := a.currentCDPPageContext(ctx)
	if err != nil {
		return err
	}
	if pageContext.Pathname != targetPath {
		navigatedContext, err := a.navigateCDPToChannel(ctx, target.GuildID, target.ChildChannelID)
		if err != nil {
			return err
		}

		a.logger.Info(
			"collection",
			"front-end concrete route activated",
			"guild_id", target.GuildID,
			"child_channel_id", target.ChildChannelID,
			"pathname", navigatedContext.Pathname,
		)
	}

	pageContext, activated, err := a.ensureForegroundCDPPage(ctx)
	if err != nil {
		return err
	}
	if activated {
		a.logger.Info(
			"collection",
			"front-end collection tab activated",
			"guild_id", target.GuildID,
			"child_channel_id", target.ChildChannelID,
			"pathname", pageContext.Pathname,
			"visibility_state", pageContext.VisibilityState,
			"has_focus", pageContext.HasFocus,
		)
	}
	return nil
}

func (a *App) debugNavigateCDPChannel(ctx context.Context, guildID string, channelID string) (map[string]any, error) {
	pageContext, err := a.navigateCDPToChannel(ctx, guildID, channelID)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"guild_id":        strings.TrimSpace(guildID),
		"channel_id":      strings.TrimSpace(channelID),
		"target_url":      buildDiscordChannelURL(guildID, channelID),
		"page_context":    pageContext,
		"session_context": a.snapshotSessionContext(),
	}, nil
}

func (a *App) navigateCDPToChannel(ctx context.Context, guildID string, channelID string) (cdp.PageContext, error) {
	guildID = strings.TrimSpace(guildID)
	channelID = strings.TrimSpace(channelID)
	if guildID == "" || channelID == "" {
		return cdp.PageContext{}, fmt.Errorf("guild_id and channel_id are required")
	}
	if !cdpTabConnected(a.currentCDPTab()) {
		return cdp.PageContext{}, fmt.Errorf("cdp client is not connected")
	}

	targetPath := buildDiscordChannelPath(guildID, channelID)
	targetURL := buildDiscordChannelURL(guildID, channelID)

	pageContext, err := a.currentCDPPageContext(ctx)
	if err != nil {
		return cdp.PageContext{}, err
	}
	if pageContext.Pathname == targetPath {
		if a.sessionMgr != nil {
			if err := a.refreshSessionFromCDP(ctx); err != nil {
				a.logger.Warn("cdp", "failed to refresh session after route check", "error", err.Error())
			}
		}
		return pageContext, nil
	}

	navigateCtx, cancel := context.WithTimeout(ctx, cdpNavigationWaitTimeout)
	defer cancel()

	if err := a.cdpClient.Navigate(navigateCtx, targetURL); err != nil {
		return cdp.PageContext{}, err
	}

	pageContext, err = a.waitForCDPPath(navigateCtx, targetPath)
	if err != nil {
		return cdp.PageContext{}, err
	}

	if a.sessionMgr != nil {
		if err := a.refreshSessionFromCDP(navigateCtx); err != nil {
			a.logger.Warn("cdp", "failed to refresh session after navigation", "error", err.Error())
		}
	}

	return pageContext, nil
}

func (a *App) currentCDPPageContext(ctx context.Context) (cdp.PageContext, error) {
	if !cdpTabConnected(a.currentCDPTab()) {
		return cdp.PageContext{}, fmt.Errorf("cdp client is not connected")
	}
	pageContext, err := a.cdpClient.GetPageContext(ctx)
	if err != nil {
		return cdp.PageContext{}, fmt.Errorf("get page context: %w", err)
	}
	return pageContext, nil
}

func (a *App) ensureForegroundCDPPage(ctx context.Context) (cdp.PageContext, bool, error) {
	pageContext, err := a.currentCDPPageContext(ctx)
	if err != nil {
		return cdp.PageContext{}, false, err
	}
	if isActiveDiscordPage(pageContext) {
		return pageContext, false, nil
	}

	activateCtx, cancel := context.WithTimeout(ctx, cdpPageActivationWaitTimeout)
	defer cancel()

	if err := a.cdpClient.BringToFront(activateCtx); err != nil {
		return cdp.PageContext{}, false, err
	}

	pageContext, err = a.waitForCDPActivation(activateCtx)
	if err != nil {
		return cdp.PageContext{}, false, err
	}
	if a.sessionMgr != nil {
		if err := a.refreshSessionFromCDP(activateCtx); err != nil {
			a.logger.Warn("cdp", "failed to refresh session after tab activation", "error", err.Error())
		}
	}
	return pageContext, true, nil
}

func (a *App) waitForCDPPath(ctx context.Context, targetPath string) (cdp.PageContext, error) {
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()

	for {
		pageContext, err := a.currentCDPPageContext(ctx)
		if err == nil && pageContext.Pathname == targetPath {
			return pageContext, nil
		}

		select {
		case <-ctx.Done():
			return cdp.PageContext{}, fmt.Errorf("timed out waiting for Discord route %s", targetPath)
		case <-ticker.C:
		}
	}
}

func (a *App) waitForCDPActivation(ctx context.Context) (cdp.PageContext, error) {
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()

	for {
		pageContext, err := a.currentCDPPageContext(ctx)
		if err == nil && isActiveDiscordPage(pageContext) {
			return pageContext, nil
		}

		select {
		case <-ctx.Done():
			return cdp.PageContext{}, fmt.Errorf("timed out waiting for Discord tab activation")
		case <-ticker.C:
		}
	}
}

func isConcreteDiscordChannelPath(path string) bool {
	path = strings.TrimSpace(path)
	if !strings.HasPrefix(path, "/channels/") {
		return false
	}

	parts := strings.Split(path, "/")
	if len(parts) != 4 || parts[1] != "channels" {
		return false
	}

	guildID := strings.TrimSpace(parts[2])
	channelID := strings.TrimSpace(parts[3])
	return guildID != "" && guildID != "@me" && channelID != ""
}

func isActiveDiscordPage(pageContext cdp.PageContext) bool {
	visibility := strings.TrimSpace(pageContext.VisibilityState)
	return strings.EqualFold(visibility, "visible") || pageContext.HasFocus
}

func buildDiscordChannelPath(guildID string, channelID string) string {
	return fmt.Sprintf("/channels/%s/%s", strings.TrimSpace(guildID), strings.TrimSpace(channelID))
}

func buildDiscordChannelURL(guildID string, channelID string) string {
	return "https://discord.com" + buildDiscordChannelPath(guildID, channelID)
}
