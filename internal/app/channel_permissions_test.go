package app

import (
	"testing"

	"discord_manager/internal/model"
)

func TestEvaluateStaticChannelAccessDeniesEveryoneOverwriteWithoutMatchingRole(t *testing.T) {
	known, allowed, reason := evaluateStaticChannelAccess(
		"guild-1",
		"user-1",
		"1024",
		nil,
		[]model.PermissionOverwrite{
			{ID: "guild-1", Type: 0, Deny: "1024"},
		},
	)
	if !known {
		t.Fatal("expected static access decision to be known")
	}
	if allowed {
		t.Fatalf("expected everyone overwrite to deny view_channel, reason=%s", reason)
	}
	if reason != "view_channel_denied" {
		t.Fatalf("unexpected deny reason: %s", reason)
	}
}

func TestEvaluateStaticChannelAccessAllowsRoleOverwriteAfterEveryoneDeny(t *testing.T) {
	known, allowed, reason := evaluateStaticChannelAccess(
		"guild-1",
		"user-1",
		"1024",
		[]string{"role-1"},
		[]model.PermissionOverwrite{
			{ID: "guild-1", Type: 0, Deny: "1024"},
			{ID: "role-1", Type: 0, Allow: "1024"},
		},
	)
	if !known {
		t.Fatal("expected static access decision to be known")
	}
	if !allowed {
		t.Fatalf("expected matching role overwrite to restore view_channel, reason=%s", reason)
	}
	if reason != "view_channel_allowed" {
		t.Fatalf("unexpected allow reason: %s", reason)
	}
}

func TestEvaluateStaticChannelAccessAllowsAdministrator(t *testing.T) {
	known, allowed, reason := evaluateStaticChannelAccess(
		"guild-1",
		"user-1",
		"8",
		nil,
		[]model.PermissionOverwrite{
			{ID: "guild-1", Type: 0, Deny: "1024"},
		},
	)
	if !known {
		t.Fatal("expected static access decision to be known")
	}
	if !allowed {
		t.Fatalf("expected administrator to bypass channel overwrites, reason=%s", reason)
	}
	if reason != "administrator" {
		t.Fatalf("unexpected administrator reason: %s", reason)
	}
}
