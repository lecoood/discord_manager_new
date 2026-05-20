package app

import (
	"encoding/json"
	"strings"
	"time"

	"discord_manager/internal/model"
)

const debugMemberListDetailSampleLimit = 5

type debugMemberListRecord struct {
	ObservedAt       time.Time                 `json:"observed_at"`
	GuildID          string                    `json:"guild_id,omitempty"`
	ListID           string                    `json:"list_id,omitempty"`
	OnlineCount      int                       `json:"online_count,omitempty"`
	MemberCount      int                       `json:"member_count,omitempty"`
	GroupCount       int                       `json:"group_count,omitempty"`
	GroupsTotalCount int                       `json:"groups_total_count,omitempty"`
	EventStage       string                    `json:"event_stage,omitempty"`
	EventDirection   string                    `json:"event_direction,omitempty"`
	PayloadSequence  int                       `json:"payload_sequence,omitempty"`
	Groups           []debugMemberListGroup    `json:"groups,omitempty"`
	Ops              []debugMemberListOpDetail `json:"ops,omitempty"`
}

type debugMemberListGroup struct {
	ID    string `json:"id,omitempty"`
	Count int    `json:"count,omitempty"`
}

type debugMemberListOpDetail struct {
	Op               string   `json:"op,omitempty"`
	Range            []int    `json:"range,omitempty"`
	Index            *int     `json:"index,omitempty"`
	ItemCount        int      `json:"item_count,omitempty"`
	MemberItemCount  int      `json:"member_item_count,omitempty"`
	GroupItemCount   int      `json:"group_item_count,omitempty"`
	UnknownItemCount int      `json:"unknown_item_count,omitempty"`
	MemberIDsSample  []string `json:"member_ids_sample,omitempty"`
	GroupIDsSample   []string `json:"group_ids_sample,omitempty"`
}

type debugMemberListPayload struct {
	GuildID     string                     `json:"guild_id"`
	ID          string                     `json:"id"`
	OnlineCount int                        `json:"online_count"`
	MemberCount int                        `json:"member_count"`
	Groups      []debugMemberListGroup     `json:"groups"`
	Ops         []debugMemberListPayloadOp `json:"ops"`
}

type debugMemberListPayloadOp struct {
	Op    string            `json:"op"`
	Range []int             `json:"range,omitempty"`
	Index *int              `json:"index,omitempty"`
	Item  json.RawMessage   `json:"item,omitempty"`
	Items []json.RawMessage `json:"items,omitempty"`
}

type debugMemberListItem struct {
	Member *debugMemberListItemMember `json:"member,omitempty"`
	Group  *debugMemberListGroup      `json:"group,omitempty"`
}

type debugMemberListItemMember struct {
	User debugMemberListItemUser `json:"user"`
}

type debugMemberListItemUser struct {
	ID string `json:"id"`
}

func buildDebugMemberListRecord(event model.GatewayEvent) (debugMemberListRecord, bool) {
	if event.Payload.Type != "GUILD_MEMBER_LIST_UPDATE" || len(event.Payload.Data) == 0 {
		return debugMemberListRecord{}, false
	}

	var payload debugMemberListPayload
	if err := json.Unmarshal(event.Payload.Data, &payload); err != nil {
		return debugMemberListRecord{}, false
	}

	record := debugMemberListRecord{
		ObservedAt:      event.Time,
		GuildID:         payload.GuildID,
		ListID:          payload.ID,
		OnlineCount:     payload.OnlineCount,
		MemberCount:     payload.MemberCount,
		GroupCount:      len(payload.Groups),
		EventStage:      event.Stage,
		EventDirection:  event.Direction,
		PayloadSequence: event.Payload.Sequence,
		Groups:          make([]debugMemberListGroup, 0, len(payload.Groups)),
		Ops:             make([]debugMemberListOpDetail, 0, len(payload.Ops)),
	}

	for _, group := range payload.Groups {
		record.Groups = append(record.Groups, group)
		record.GroupsTotalCount += group.Count
	}

	for _, op := range payload.Ops {
		detail := debugMemberListOpDetail{
			Op:    op.Op,
			Range: append([]int(nil), op.Range...),
			Index: cloneIntPtr(op.Index),
		}

		items := op.Items
		if len(items) == 0 && len(op.Item) > 0 {
			items = []json.RawMessage{op.Item}
		}

		detail.ItemCount = len(items)
		for _, rawItem := range items {
			itemType := classifyDebugMemberListItem(rawItem, &detail)
			if itemType == "" {
				detail.UnknownItemCount++
			}
		}

		record.Ops = append(record.Ops, detail)
	}

	return record, true
}

func classifyDebugMemberListItem(raw json.RawMessage, detail *debugMemberListOpDetail) string {
	var item debugMemberListItem
	if err := json.Unmarshal(raw, &item); err != nil {
		return ""
	}

	switch {
	case item.Member != nil:
		detail.MemberItemCount++
		if id := strings.TrimSpace(item.Member.User.ID); id != "" && len(detail.MemberIDsSample) < debugMemberListDetailSampleLimit {
			detail.MemberIDsSample = append(detail.MemberIDsSample, id)
		}
		return "member"
	case item.Group != nil:
		detail.GroupItemCount++
		if id := strings.TrimSpace(item.Group.ID); id != "" && len(detail.GroupIDsSample) < debugMemberListDetailSampleLimit {
			detail.GroupIDsSample = append(detail.GroupIDsSample, id)
		}
		return "group"
	default:
		return ""
	}
}

func cloneIntPtr(value *int) *int {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func (a *App) SnapshotMemberListDetails(limit int, guildID string) []debugMemberListRecord {
	records := a.ensureDebugState().memberListDetails.Snapshot(0)
	if len(records) == 0 {
		return nil
	}

	guildID = strings.TrimSpace(guildID)
	if guildID == "" {
		if limit > 0 && len(records) > limit {
			return records[len(records)-limit:]
		}
		return records
	}

	filtered := make([]debugMemberListRecord, 0, len(records))
	for _, record := range records {
		if record.GuildID == guildID {
			filtered = append(filtered, record)
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	if limit > 0 && len(filtered) > limit {
		filtered = filtered[len(filtered)-limit:]
	}
	return filtered
}
