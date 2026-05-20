package app

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"discord_manager/internal/model"
)

type preflightSnapshot struct {
	CurrentUser []byte
	Guilds      []byte
	Guild       []byte
	Channel     []byte
}

func buildAnchorRecord(session model.SessionContext, gatewayDiag model.GatewayDiagnostics, snapshot preflightSnapshot) (model.AnchorRecord, bool) {
	currentUser := decodeJSONObject(snapshot.CurrentUser)
	guild := decodeJSONObject(snapshot.Guild)
	channel := decodeJSONObject(snapshot.Channel)

	currentUserID := jsonString(currentUser, "id")
	guildID := firstNonEmpty(jsonString(guild, "id"), session.GuildID)
	channelID := firstNonEmpty(jsonString(channel, "id"), session.ChannelID)

	uniqueID := firstNonEmpty(channelID, guildID, currentUserID)
	if uniqueID == "" {
		return model.AnchorRecord{}, false
	}

	nickName := firstNonEmpty(
		jsonString(channel, "name"),
		jsonString(guild, "name"),
		jsonString(currentUser, "global_name"),
		jsonString(currentUser, "username"),
	)
	roomID := firstNonEmpty(channelID, guildID)
	if roomID == "" {
		roomID = uniqueID
	}

	avatar := buildGuildIconURL(guildID, jsonString(guild, "icon"))
	if avatar == "" {
		avatar = buildUserAvatarURL(currentUserID, jsonString(currentUser, "avatar"))
	}

	region := firstNonEmpty(jsonString(guild, "preferred_locale"), session.Locale)
	countryCode := countryCodeFromLocale(firstNonEmpty(session.Locale, jsonString(guild, "preferred_locale")))
	userCount := firstNonEmpty(
		jsonNumberString(channel, "member_count"),
		jsonNumberString(guild, "approximate_member_count"),
		jsonNumberString(guild, "member_count"),
	)
	if userCount == "" && gatewayDiag.LastMemberBatchCount > 0 {
		userCount = strconv.Itoa(gatewayDiag.LastMemberBatchCount)
	}

	now := time.Now().Format(time.RFC3339)
	record := model.AnchorRecord{
		UniqueID:      uniqueID,
		RoomID:        roomID,
		NickName:      nickName,
		StartTime:     now,
		FollowerCount: firstNonEmpty(jsonNumberString(guild, "approximate_member_count"), jsonNumberString(guild, "member_count")),
		BroadcastTime: now,
		League:        "discord",
		Avatar:        avatar,
		Region:        region,
		CountryCode:   countryCode,
		LiveLabel: firstNonEmpty(
			jsonString(channel, "topic"),
			jsonString(channel, "name"),
			jsonString(guild, "name"),
		),
		RecTime:      now,
		UserCount:    userCount,
		UniqueSource: "discord",
		AnchorID:     firstNonEmpty(channelID, guildID, currentUserID),
		Status:       "session_ready",
	}

	if record.NickName == "" {
		record.NickName = record.AnchorID
	}
	return record, true
}

func buildUserAvatarURL(userID, avatarHash string) string {
	if strings.TrimSpace(userID) == "" || strings.TrimSpace(avatarHash) == "" {
		return ""
	}
	return fmt.Sprintf("https://cdn.discordapp.com/avatars/%s/%s.png?size=256", userID, avatarHash)
}

func buildGuildIconURL(guildID, iconHash string) string {
	if strings.TrimSpace(guildID) == "" || strings.TrimSpace(iconHash) == "" {
		return ""
	}
	return fmt.Sprintf("https://cdn.discordapp.com/icons/%s/%s.png?size=256", guildID, iconHash)
}

func countryCodeFromLocale(locale string) string {
	locale = strings.TrimSpace(locale)
	if locale == "" {
		return ""
	}
	parts := strings.FieldsFunc(locale, func(r rune) bool {
		return r == '-' || r == '_'
	})
	if len(parts) < 2 {
		return strings.ToUpper(locale)
	}
	return strings.ToUpper(parts[len(parts)-1])
}

func decodeJSONObject(raw []byte) map[string]any {
	if len(raw) == 0 || !json.Valid(raw) {
		return nil
	}
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil
	}
	return value
}

func jsonString(obj map[string]any, key string) string {
	if obj == nil {
		return ""
	}
	switch value := obj[key].(type) {
	case string:
		return value
	case json.Number:
		return value.String()
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	default:
		return ""
	}
}

func jsonNumberString(obj map[string]any, key string) string {
	return jsonString(obj, key)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
