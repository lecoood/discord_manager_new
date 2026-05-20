package app

import (
	"encoding/json"
	"testing"
	"time"

	"discord_manager/internal/model"
)

func TestBuildAnchorRecord(t *testing.T) {
	t.Parallel()

	currentUser, _ := json.Marshal(map[string]any{
		"id":          "user_1",
		"username":    "tester",
		"global_name": "Tester",
		"avatar":      "avatar_hash",
	})
	guild, _ := json.Marshal(map[string]any{
		"id":                       "guild_1",
		"name":                     "Guild Name",
		"icon":                     "guild_icon_hash",
		"preferred_locale":         "zh-CN",
		"approximate_member_count": 321,
	})
	channel, _ := json.Marshal(map[string]any{
		"id":    "channel_1",
		"name":  "general",
		"topic": "Announcements",
	})

	record, ok := buildAnchorRecord(
		model.SessionContext{
			GuildID:   "guild_1",
			ChannelID: "channel_1",
			Locale:    "zh-CN",
			UpdatedAt: time.Now(),
		},
		model.GatewayDiagnostics{},
		preflightSnapshot{
			CurrentUser: currentUser,
			Guild:       guild,
			Channel:     channel,
		},
	)
	if !ok {
		t.Fatal("expected anchor record")
	}
	if record.UniqueID != "channel_1" {
		t.Fatalf("unexpected unique id: %s", record.UniqueID)
	}
	if record.RoomID != "channel_1" {
		t.Fatalf("unexpected room id: %s", record.RoomID)
	}
	if record.NickName != "general" {
		t.Fatalf("unexpected nickname: %s", record.NickName)
	}
	if record.LiveLabel != "Announcements" {
		t.Fatalf("unexpected live label: %s", record.LiveLabel)
	}
	if record.CountryCode != "CN" {
		t.Fatalf("unexpected country code: %s", record.CountryCode)
	}
	if record.UserCount != "321" {
		t.Fatalf("unexpected user count: %s", record.UserCount)
	}
	if record.Avatar == "" {
		t.Fatal("expected avatar url")
	}
}
