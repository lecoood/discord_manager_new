package app

import (
	"context"
	"errors"
	"time"

	discordrest "discord_manager/internal/discord/rest"
)

type trackedDiscordRESTClient struct {
	base   discordRESTClient
	record func(debugRESTRequestRecord)
}

func newTrackedDiscordRESTClient(base discordRESTClient, record func(debugRESTRequestRecord)) *trackedDiscordRESTClient {
	return &trackedDiscordRESTClient{
		base:   base,
		record: record,
	}
}

func (c *trackedDiscordRESTClient) GetCurrentUser(ctx context.Context) ([]byte, error) {
	return c.call(ctx, debugSourceAutomatic, "get_current_user", "", "", func(callCtx context.Context) ([]byte, error) {
		return c.base.GetCurrentUser(callCtx)
	})
}

func (c *trackedDiscordRESTClient) GetGuilds(ctx context.Context) ([]byte, error) {
	return c.call(ctx, debugSourceAutomatic, "get_guilds", "", "", func(callCtx context.Context) ([]byte, error) {
		return c.base.GetGuilds(callCtx)
	})
}

func (c *trackedDiscordRESTClient) GetGuild(ctx context.Context, guildID string) ([]byte, error) {
	return c.call(ctx, debugSourceAutomatic, "get_guild", guildID, "", func(callCtx context.Context) ([]byte, error) {
		return c.base.GetGuild(callCtx, guildID)
	})
}

func (c *trackedDiscordRESTClient) GetGuildChannels(ctx context.Context, guildID string) ([]byte, error) {
	return c.call(ctx, debugSourceAutomatic, "get_guild_channels", guildID, "", func(callCtx context.Context) ([]byte, error) {
		return c.base.GetGuildChannels(callCtx, guildID)
	})
}

func (c *trackedDiscordRESTClient) GetCurrentUserGuildMember(ctx context.Context, guildID string) ([]byte, error) {
	return c.call(ctx, debugSourceAutomatic, "get_current_user_guild_member", guildID, "", func(callCtx context.Context) ([]byte, error) {
		return c.base.GetCurrentUserGuildMember(callCtx, guildID)
	})
}

func (c *trackedDiscordRESTClient) GetChannel(ctx context.Context, channelID string) ([]byte, error) {
	return c.call(ctx, debugSourceAutomatic, "get_channel", "", channelID, func(callCtx context.Context) ([]byte, error) {
		return c.base.GetChannel(callCtx, channelID)
	})
}

func (c *trackedDiscordRESTClient) ProbeChannel(ctx context.Context, channelID string) (bool, []byte, error) {
	startedAt := time.Now()
	ok, body, err := c.base.ProbeChannel(ctx, channelID)
	record := buildDebugRESTRecord(startedAt, debugSourceAutomatic, "probe_channel", "", channelID, body, err)
	record.Success = err == nil && ok
	record.Replayable = true
	if c.record != nil {
		c.record(record)
	}
	return ok, body, err
}

func (c *trackedDiscordRESTClient) DebugGetCurrentUser(ctx context.Context, source string) ([]byte, error) {
	return c.call(ctx, source, "get_current_user", "", "", func(callCtx context.Context) ([]byte, error) {
		return c.base.GetCurrentUser(callCtx)
	})
}

func (c *trackedDiscordRESTClient) DebugGetGuilds(ctx context.Context, source string) ([]byte, error) {
	return c.call(ctx, source, "get_guilds", "", "", func(callCtx context.Context) ([]byte, error) {
		return c.base.GetGuilds(callCtx)
	})
}

func (c *trackedDiscordRESTClient) DebugGetGuild(ctx context.Context, guildID string, source string) ([]byte, error) {
	return c.call(ctx, source, "get_guild", guildID, "", func(callCtx context.Context) ([]byte, error) {
		return c.base.GetGuild(callCtx, guildID)
	})
}

func (c *trackedDiscordRESTClient) DebugGetGuildChannels(ctx context.Context, guildID string, source string) ([]byte, error) {
	return c.call(ctx, source, "get_guild_channels", guildID, "", func(callCtx context.Context) ([]byte, error) {
		return c.base.GetGuildChannels(callCtx, guildID)
	})
}

func (c *trackedDiscordRESTClient) DebugGetCurrentUserGuildMember(ctx context.Context, guildID string, source string) ([]byte, error) {
	return c.call(ctx, source, "get_current_user_guild_member", guildID, "", func(callCtx context.Context) ([]byte, error) {
		return c.base.GetCurrentUserGuildMember(callCtx, guildID)
	})
}

func (c *trackedDiscordRESTClient) DebugGetChannel(ctx context.Context, channelID string, source string) ([]byte, error) {
	return c.call(ctx, source, "get_channel", "", channelID, func(callCtx context.Context) ([]byte, error) {
		return c.base.GetChannel(callCtx, channelID)
	})
}

func (c *trackedDiscordRESTClient) DebugProbeChannel(ctx context.Context, channelID string, source string) (bool, []byte, error) {
	startedAt := time.Now()
	ok, body, err := c.base.ProbeChannel(ctx, channelID)
	record := buildDebugRESTRecord(startedAt, source, "probe_channel", "", channelID, body, err)
	record.Success = err == nil && ok
	record.Replayable = true
	if c.record != nil {
		c.record(record)
	}
	return ok, body, err
}

func (c *trackedDiscordRESTClient) call(ctx context.Context, source string, requestName string, guildID string, channelID string, fn func(context.Context) ([]byte, error)) ([]byte, error) {
	startedAt := time.Now()
	body, err := fn(ctx)
	record := buildDebugRESTRecord(startedAt, source, requestName, guildID, channelID, body, err)
	record.Replayable = true
	if c.record != nil {
		c.record(record)
	}
	return body, err
}

func buildDebugRESTRecord(startedAt time.Time, source string, requestName string, guildID string, channelID string, body []byte, err error) debugRESTRequestRecord {
	record := debugRESTRequestRecord{
		ObservedAt:      time.Now(),
		Source:          source,
		RequestName:     requestName,
		GuildID:         guildID,
		ChannelID:       channelID,
		Success:         err == nil,
		DurationMS:      time.Since(startedAt).Milliseconds(),
		ResponseBytes:   len(body),
		ResponsePreview: previewJSON(body, debugPreviewLimit),
		Replayable:      true,
	}

	if err == nil {
		return record
	}

	record.Error = err.Error()

	var requestErr *discordrest.RequestError
	if errors.As(err, &requestErr) {
		record.StatusCode = requestErr.StatusCode
		record.ResponseBytes = len(requestErr.ResponseBody)
		record.ResponsePreview = truncatePreview(requestErr.ResponseBody, debugPreviewLimit)
	}
	return record
}
