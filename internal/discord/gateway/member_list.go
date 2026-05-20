package gateway

import (
	"encoding/json"
	"sort"
	"strings"
	"time"

	"discord_manager/internal/model"
)

type memberListPayload struct {
	GuildID     string            `json:"guild_id"`
	OnlineCount int               `json:"online_count"`
	Groups      []memberListGroup `json:"groups"`
	Ops         []memberListOp    `json:"ops"`
}

type memberListGroup struct {
	ID    string `json:"id"`
	Count int    `json:"count"`
}

type memberListOp struct {
	Op    string            `json:"op"`
	Range []int             `json:"range"`
	Items []json.RawMessage `json:"items"`
}

func ParseMemberListObservation(raw json.RawMessage, observedAt time.Time) (model.MemberListObservation, bool) {
	payload, err := decodeMemberListPayload(raw)
	if err != nil {
		return model.MemberListObservation{}, false
	}

	summary := model.MemberListObservation{
		GuildID:          payload.GuildID,
		OnlineCount:      payload.OnlineCount,
		RangeStart:       -1,
		RangeEnd:         -1,
		OpsCount:         len(payload.Ops),
		ObservedAt:       observedAt,
		Ranges:           make([]model.MemberListRange, 0, len(payload.Ops)),
		ValidRangeCount:  0,
		MaintenanceOps:   0,
		ItemsCount:       0,
		ExtractedMembers: 0,
	}
	summary.GroupCount = len(payload.Groups)
	for _, group := range payload.Groups {
		summary.GroupsTotalCount += group.Count
	}

	for _, op := range payload.Ops {
		start, end, ok := validMemberListRange(op.Range)
		if !ok || memberListOpIsMaintenance(op) {
			summary.MaintenanceOps++
			continue
		}
		summary.ValidRangeCount++
		summary.ItemsCount += len(op.Items)
		summary.Ranges = append(summary.Ranges, model.MemberListRange{
			Start:      start,
			End:        end,
			ItemsCount: len(op.Items),
		})
	}

	sortMemberListRanges(summary.Ranges)
	if len(summary.Ranges) > 0 {
		last := summary.Ranges[len(summary.Ranges)-1]
		summary.RangeStart = last.Start
		summary.RangeEnd = last.End
	}
	return summary, true
}

func ParseMemberListUpdate(raw json.RawMessage, observedAt time.Time) (model.MemberListUpdate, bool) {
	summary, ok := ParseMemberListObservation(raw, observedAt)
	if !ok || summary.ValidRangeCount == 0 {
		return model.MemberListUpdate{}, false
	}

	return model.MemberListUpdate{
		GuildID:          summary.GuildID,
		OnlineCount:      summary.OnlineCount,
		RangeStart:       summary.RangeStart,
		RangeEnd:         summary.RangeEnd,
		ItemsCount:       summary.ItemsCount,
		ExtractedMembers: summary.ExtractedMembers,
		GroupCount:       summary.GroupCount,
		GroupsTotalCount: summary.GroupsTotalCount,
		OpsCount:         summary.OpsCount,
		ValidRangeCount:  summary.ValidRangeCount,
		MaintenanceOps:   summary.MaintenanceOps,
		Ranges:           append([]model.MemberListRange(nil), summary.Ranges...),
		ObservedAt:       summary.ObservedAt,
	}, true
}

func ExtractMembersFromMemberList(raw json.RawMessage, observedAt time.Time, session model.SessionContext, target model.CollectionTarget) (model.MemberListObservation, []model.CollectedMember, bool) {
	payload, err := decodeMemberListPayload(raw)
	if err != nil {
		return model.MemberListObservation{}, nil, false
	}

	summary := model.MemberListObservation{
		GuildID:         payload.GuildID,
		OnlineCount:     payload.OnlineCount,
		RangeStart:      -1,
		RangeEnd:        -1,
		OpsCount:        len(payload.Ops),
		ObservedAt:      observedAt,
		Ranges:          make([]model.MemberListRange, 0, len(payload.Ops)),
		ValidRangeCount: 0,
		MaintenanceOps:  0,
	}
	summary.GroupCount = len(payload.Groups)
	for _, group := range payload.Groups {
		summary.GroupsTotalCount += group.Count
	}

	globalSeen := make(map[string]model.CollectedMember)
	for _, op := range payload.Ops {
		start, end, ok := validMemberListRange(op.Range)
		if !ok || memberListOpIsMaintenance(op) {
			summary.MaintenanceOps++
			continue
		}

		rangeSeen := make(map[string]model.CollectedMember)
		for _, rawItem := range op.Items {
			var item any
			if err := json.Unmarshal(rawItem, &item); err != nil {
				continue
			}
			walk(item, session, target, rangeSeen)
		}
		for id, member := range rangeSeen {
			globalSeen[id] = mergeMember(globalSeen[id], member)
		}

		summary.ValidRangeCount++
		summary.ItemsCount += len(op.Items)
		summary.Ranges = append(summary.Ranges, model.MemberListRange{
			Start:            start,
			End:              end,
			ItemsCount:       len(op.Items),
			ExtractedMembers: len(rangeSeen),
		})
	}

	sortMemberListRanges(summary.Ranges)
	if len(summary.Ranges) > 0 {
		last := summary.Ranges[len(summary.Ranges)-1]
		summary.RangeStart = last.Start
		summary.RangeEnd = last.End
	}

	members := make([]model.CollectedMember, 0, len(globalSeen))
	for _, member := range globalSeen {
		members = append(members, member)
	}
	sort.Slice(members, func(i, j int) bool {
		return members[i].DiscordUserID < members[j].DiscordUserID
	})
	summary.ExtractedMembers = len(members)
	return summary, members, true
}

func decodeMemberListPayload(raw json.RawMessage) (memberListPayload, error) {
	var payload memberListPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return memberListPayload{}, err
	}
	return payload, nil
}

func validMemberListRange(r []int) (int, int, bool) {
	if len(r) < 2 {
		return -1, -1, false
	}
	if r[0] < 0 || r[1] < 0 {
		return -1, -1, false
	}
	return r[0], r[1], true
}

func memberListOpIsMaintenance(op memberListOp) bool {
	if len(op.Items) > 0 {
		return false
	}
	return !strings.EqualFold(strings.TrimSpace(op.Op), "SYNC")
}

func sortMemberListRanges(ranges []model.MemberListRange) {
	sort.Slice(ranges, func(i, j int) bool {
		if ranges[i].End == ranges[j].End {
			return ranges[i].Start < ranges[j].Start
		}
		return ranges[i].End < ranges[j].End
	})
}
