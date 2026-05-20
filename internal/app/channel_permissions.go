package app

import (
	"encoding/json"
	"strconv"
	"strings"

	"discord_manager/internal/model"
)

const (
	discordPermissionAdministrator uint64 = 1 << 3
	discordPermissionViewChannel   uint64 = 1 << 10
)

type currentUserGuildMember struct {
	UserID      string
	Roles       []string
	Permissions string
}

func parseCurrentUserGuildMember(raw []byte) (currentUserGuildMember, bool) {
	var payload struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
		Roles       []string `json:"roles"`
		Permissions string   `json:"permissions"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return currentUserGuildMember{}, false
	}
	if strings.TrimSpace(payload.Permissions) == "" {
		return currentUserGuildMember{}, false
	}
	if _, ok := parsePermissionBits(payload.Permissions); !ok {
		return currentUserGuildMember{}, false
	}
	return currentUserGuildMember{
		UserID:      strings.TrimSpace(payload.User.ID),
		Roles:       normalizeSnowflakeIDs(payload.Roles),
		Permissions: strings.TrimSpace(payload.Permissions),
	}, true
}

func evaluateStaticChannelAccess(guildID string, userID string, basePermissions string, roleIDs []string, overwrites []model.PermissionOverwrite) (known bool, allowed bool, reason string) {
	if strings.TrimSpace(basePermissions) == "" {
		return false, false, "missing_base_permissions"
	}
	base, ok := parsePermissionBits(basePermissions)
	if !ok {
		return false, false, "invalid_base_permissions"
	}
	if base&discordPermissionAdministrator != 0 {
		return true, true, "administrator"
	}

	guildID = strings.TrimSpace(guildID)
	userID = strings.TrimSpace(userID)
	roleSet := make(map[string]struct{}, len(roleIDs))
	for _, roleID := range normalizeSnowflakeIDs(roleIDs) {
		roleSet[roleID] = struct{}{}
	}

	resolved := base
	var (
		roleAllow             uint64
		roleDeny              uint64
		memberAllow           uint64
		memberDeny            uint64
		memberOverwriteNeeded bool
	)
	for _, overwrite := range overwrites {
		overwriteID := strings.TrimSpace(overwrite.ID)
		if overwriteID == "" {
			continue
		}
		allowBits, allowOK := parsePermissionBits(overwrite.Allow)
		denyBits, denyOK := parsePermissionBits(overwrite.Deny)
		if !allowOK || !denyOK {
			return false, false, "invalid_permission_overwrite"
		}

		switch overwrite.Type {
		case 0:
			if overwriteID == guildID {
				resolved = applyPermissionBits(resolved, allowBits, denyBits)
				continue
			}
			if _, ok := roleSet[overwriteID]; ok {
				roleAllow |= allowBits
				roleDeny |= denyBits
			}
		case 1:
			memberOverwriteNeeded = true
			if userID != "" && overwriteID == userID {
				memberAllow |= allowBits
				memberDeny |= denyBits
			}
		}
	}

	resolved = applyPermissionBits(resolved, roleAllow, roleDeny)
	if memberOverwriteNeeded {
		if userID == "" {
			return false, false, "missing_user_id_for_member_overwrite"
		}
		resolved = applyPermissionBits(resolved, memberAllow, memberDeny)
	}

	if resolved&discordPermissionViewChannel == 0 {
		return true, false, "view_channel_denied"
	}
	return true, true, "view_channel_allowed"
}

func applyPermissionBits(current uint64, allow uint64, deny uint64) uint64 {
	current &^= deny
	current |= allow
	return current
}

func parsePermissionBits(raw string) (uint64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, true
	}
	value, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return 0, false
	}
	return value, true
}

func normalizeSnowflakeIDs(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	normalized := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		normalized = append(normalized, value)
	}
	return normalized
}
