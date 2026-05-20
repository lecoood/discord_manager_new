package app

import (
	"fmt"
	"time"

	"discord_manager/internal/model"
)

type pagingPhase string

const (
	pagingPhaseShallowInitial   pagingPhase = "shallow_initial"
	pagingPhaseShallowExpand100 pagingPhase = "shallow_expand_100"
	pagingPhaseShallowExpand200 pagingPhase = "shallow_expand_200"
	pagingPhaseShallowAdaptive  pagingPhase = "shallow_expand_adaptive"
	pagingPhaseDeepCompact      pagingPhase = "deep_window_compact"
	pagingPhaseDeepExpand       pagingPhase = "deep_window_expand"
	pagingPhaseCompleted        pagingPhase = "completed"
)

type pagingAction string

const (
	pagingActionWait     pagingAction = "wait"
	pagingActionSend     pagingAction = "send"
	pagingActionComplete pagingAction = "complete"
	pagingActionFail     pagingAction = "fail"
)

const (
	pagingTriggerInitial            = "initial"
	pagingTriggerExpand             = "expand"
	pagingTriggerCompact            = "compact"
	pagingTriggerReplayAfterRecover = "replay_after_reconnect"
	pagingTriggerStallRetry         = "stall_retry"

	maxPagingStallRetriesDefault       = 4
	maxPagingStallRetriesShallowExpand = 2
	maxPagingStallRetriesAdaptive      = 3
)

type pagingPlan struct {
	Action            pagingAction
	Phase             pagingPhase
	Trigger           string
	IncludeFlags      bool
	Ranges            []model.MemberListRange
	RequestedStart    int
	RequestedEnd      int
	NextExpectedStart int
	NextExpectedEnd   int
	Err               error
}

type memberListSignal struct {
	Observation model.MemberListObservation
	Update      model.MemberListUpdate
	HasUpdate   bool
}

type guildCollectionState struct {
	Target                    model.CollectionTarget
	Source                    string
	Phase                     pagingPhase
	LastRequestedStart        int
	LastRequestedEnd          int
	LastOnlineCount           int
	ReceivedAny               bool
	StallCount                int
	MaintenanceCount          int
	PagingRequestsSent        int
	LastSubscription          string
	LastSubscriptionRanges    []model.MemberListRange
	LastSubscriptionSentAt    time.Time
	LastEffectiveUpdate       model.MemberListObservation
	LastEffectiveUpdateRanges []model.MemberListRange
	RecoveryAttempts          int
	RecoveryStartedAt         time.Time
	FirstValidSignalAt        time.Time
	CurrentBaseRangeStart     int
	CurrentBaseRangeEnd       int
	HighestConfirmedStart     int
	HighestConfirmedRangeEnd  int
	NextExpectedRangeStart    int
	NextExpectedRangeEnd      int
	TailCandidate             bool
	MemberPagesConfirmed      int
	TailPagesConfirmed        int
	ExtractedMembersObserved  int
	PendingDelayReason        string
	LastVisibleItemsHint      int
	LastVisibleMembersHint    int
	AdaptiveRangeIndex        int
}

func newGuildCollectionState(target model.CollectionTarget) *guildCollectionState {
	return newGuildCollectionStateWithSource(target, debugSourceAutomatic)
}

func newGuildCollectionStateWithSource(target model.CollectionTarget, source string) *guildCollectionState {
	return &guildCollectionState{
		Target:                   target,
		Source:                   source,
		Phase:                    pagingPhaseShallowInitial,
		LastRequestedStart:       -1,
		LastRequestedEnd:         -1,
		CurrentBaseRangeStart:    -1,
		CurrentBaseRangeEnd:      -1,
		HighestConfirmedStart:    -1,
		HighestConfirmedRangeEnd: -1,
		NextExpectedRangeStart:   0,
		NextExpectedRangeEnd:     99,
		AdaptiveRangeIndex:       0,
	}
}

func (s *guildCollectionState) planInitialSubscription() pagingPlan {
	return newPagingPlan(
		pagingPhaseShallowInitial,
		pagingTriggerInitial,
		true,
		buildInitialSubscriptionRanges(),
		0,
		99,
	)
}

func (s *guildCollectionState) acceptsObservation(observation model.MemberListObservation) bool {
	if observation.ValidRangeCount == 0 {
		return s.Phase == pagingPhaseDeepCompact && observation.MaintenanceOps > 0
	}
	switch s.Phase {
	case pagingPhaseShallowInitial:
		return observationHasRangeStart(observation.Ranges, 0)
	default:
		return true
	}
}

func (s *guildCollectionState) planFromObservation(observation model.MemberListObservation) pagingPlan {
	if observation.OnlineCount > s.LastOnlineCount {
		s.LastOnlineCount = observation.OnlineCount
	}
	if observation.MaintenanceOps > 0 {
		s.MaintenanceCount += observation.MaintenanceOps
	}
	s.updateAdaptivePagingHints(observation)
	if !s.acceptsObservation(observation) {
		return pagingPlan{Action: pagingActionWait}
	}

	if observationHasPageContent(observation) {
		s.StallCount = 0
	}
	s.LastEffectiveUpdate = observation
	s.LastEffectiveUpdateRanges = cloneMemberListRanges(observation.Ranges)

	confirmedRange, hasConfirmedRange := newestRangeWithMembers(observation.Ranges)
	_, hasNewestRange := newestObservedRange(observation.Ranges)

	switch s.Phase {
	case pagingPhaseShallowInitial:
		if !hasConfirmedRange || confirmedRange.End <= s.HighestConfirmedRangeEnd {
			return pagingPlan{Action: pagingActionWait}
		}
		s.confirmPageFromObservation(confirmedRange, observation)
		if s.TailCandidate {
			return s.buildDeepExpandPlan(0, pagingTriggerExpand)
		}
		if s.shouldUseAdaptiveShallowPaging(observation, confirmedRange) {
			s.AdaptiveRangeIndex = 0
			return s.buildAdaptiveShallowPlan(pagingTriggerExpand)
		}
		return s.buildShallowExpandPlan(100, pagingTriggerExpand)
	case pagingPhaseShallowExpand100:
		if !hasConfirmedRange || confirmedRange.Start < 100 || confirmedRange.End <= s.HighestConfirmedRangeEnd {
			return pagingPlan{Action: pagingActionWait}
		}
		s.confirmPageFromObservation(confirmedRange, observation)
		if s.TailCandidate {
			return s.buildDeepCompactPlan(confirmedRange.Start, pagingTriggerCompact)
		}
		if confirmedRange.Start == 100 {
			return s.buildShallowExpandPlan(200, pagingTriggerExpand)
		}
		return s.buildDeepCompactPlan(confirmedRange.Start, pagingTriggerCompact)
	case pagingPhaseShallowExpand200:
		if !hasConfirmedRange || confirmedRange.Start < 200 || confirmedRange.End <= s.HighestConfirmedRangeEnd {
			return pagingPlan{Action: pagingActionWait}
		}
		s.confirmPageFromObservation(confirmedRange, observation)
		return s.buildDeepCompactPlan(confirmedRange.Start, pagingTriggerCompact)
	case pagingPhaseShallowAdaptive:
		if !hasConfirmedRange || confirmedRange.Start < s.LastRequestedStart || confirmedRange.End <= s.HighestConfirmedRangeEnd {
			return pagingPlan{Action: pagingActionWait}
		}
		s.confirmPageFromObservation(confirmedRange, observation)
		return s.buildDeepCompactPlan(confirmedRange.Start, pagingTriggerCompact)
	case pagingPhaseDeepCompact:
		if hasConfirmedRange && confirmedRange.End > s.HighestConfirmedRangeEnd {
			s.confirmPageFromObservation(confirmedRange, observation)
			return s.buildDeepCompactPlan(confirmedRange.Start, pagingTriggerCompact)
		}
		if hasNewestRange {
			return s.buildDeepExpandPlan(s.CurrentBaseRangeStart, pagingTriggerExpand)
		}
		if observation.MaintenanceOps > 0 || (observation.OpsCount > 0 && observation.ValidRangeCount == 0) {
			return s.buildDeepExpandPlan(s.CurrentBaseRangeStart, pagingTriggerExpand)
		}
		return pagingPlan{Action: pagingActionWait}
	case pagingPhaseDeepExpand:
		if !hasConfirmedRange || confirmedRange.End <= s.HighestConfirmedRangeEnd {
			return pagingPlan{Action: pagingActionWait}
		}
		s.confirmPageFromObservation(confirmedRange, observation)
		return s.buildDeepCompactPlan(confirmedRange.Start, pagingTriggerCompact)
	case pagingPhaseCompleted:
		return pagingPlan{Action: pagingActionComplete}
	default:
		return pagingPlan{Action: pagingActionFail, Err: fmt.Errorf("unsupported paging phase %q", s.Phase)}
	}
}

func (s *guildCollectionState) planForTimeout() pagingPlan {
	s.StallCount++

	if s.TailCandidate && s.Phase == pagingPhaseDeepExpand {
		return pagingPlan{Action: pagingActionComplete}
	}
	if s.StallCount > maxPagingStallRetriesForPhase(s.Phase) {
		return pagingPlan{
			Action: pagingActionFail,
			Err:    fmt.Errorf("member list paging stalled in phase %s after %d retries", s.Phase, s.StallCount),
		}
	}

	switch s.Phase {
	case pagingPhaseShallowInitial:
		if s.canAttemptAdaptiveInitialRetry() {
			s.AdaptiveRangeIndex = 0
			return s.buildAdaptiveShallowPlan(pagingTriggerStallRetry)
		}
		return newPagingPlan(
			pagingPhaseShallowInitial,
			pagingTriggerStallRetry,
			true,
			buildInitialSubscriptionRanges(),
			0,
			99,
		)
	case pagingPhaseShallowExpand100:
		return s.buildShallowExpandPlan(100, pagingTriggerStallRetry)
	case pagingPhaseShallowExpand200:
		return s.buildShallowExpandPlan(200, pagingTriggerStallRetry)
	case pagingPhaseShallowAdaptive:
		s.advanceAdaptiveShallowRangeCandidate()
		return s.buildAdaptiveShallowPlan(pagingTriggerStallRetry)
	case pagingPhaseDeepCompact:
		return s.buildDeepExpandPlan(s.CurrentBaseRangeStart, pagingTriggerStallRetry)
	case pagingPhaseDeepExpand:
		return s.buildDeepCompactPlan(s.CurrentBaseRangeStart, pagingTriggerStallRetry)
	case pagingPhaseCompleted:
		return pagingPlan{Action: pagingActionComplete}
	default:
		return pagingPlan{
			Action: pagingActionFail,
			Err:    fmt.Errorf("unsupported paging phase %q", s.Phase),
		}
	}
}

func (s *guildCollectionState) confirmPage(r model.MemberListRange, onlineCount int) {
	s.confirmPageWithTotals(r, onlineCount, 0)
}

func (s *guildCollectionState) confirmPageFromObservation(r model.MemberListRange, observation model.MemberListObservation) {
	s.confirmPageWithTotals(r, observation.OnlineCount, observation.GroupsTotalCount)
}

func (s *guildCollectionState) confirmPageWithTotals(r model.MemberListRange, onlineCount int, visibleTotal int) {
	s.CurrentBaseRangeStart = r.Start
	s.CurrentBaseRangeEnd = r.End
	s.HighestConfirmedStart = r.Start
	s.HighestConfirmedRangeEnd = r.End
	s.NextExpectedRangeStart = r.End + 1
	s.NextExpectedRangeEnd = r.End + 100
	s.MemberPagesConfirmed++
	s.TailCandidate = isTailCandidate(r, onlineCount, visibleTotal)
	if s.TailCandidate {
		s.TailPagesConfirmed++
	}
}

func (s *guildCollectionState) updateAdaptivePagingHints(observation model.MemberListObservation) {
	if observation.ValidRangeCount == 0 && !s.FirstValidSignalAt.IsZero() {
		return
	}
	if visibleItems := observedVisibleItems(observation); visibleItems > 0 {
		s.LastVisibleItemsHint = visibleItems
	}
	if visibleMembers := observedVisibleMembers(observation); visibleMembers > 0 {
		s.LastVisibleMembersHint = visibleMembers
	}
}

func (s *guildCollectionState) shouldUseAdaptiveShallowPaging(observation model.MemberListObservation, confirmedRange model.MemberListRange) bool {
	if confirmedRange.Start != 0 {
		return false
	}
	visibleItems := observedVisibleItems(observation)
	if visibleItems <= 0 || visibleItems >= 100 {
		return false
	}
	visibleMembers := observedVisibleMembers(observation)
	return visibleMembers > 0 && visibleItems > visibleMembers
}

func (s *guildCollectionState) canAttemptAdaptiveInitialRetry() bool {
	if !s.FirstValidSignalAt.IsZero() {
		return false
	}
	if s.LastVisibleItemsHint <= 0 || s.LastVisibleItemsHint >= 100 {
		return false
	}
	return s.LastVisibleMembersHint > 0 && s.LastVisibleItemsHint > s.LastVisibleMembersHint
}

func isTailCandidate(r model.MemberListRange, onlineCount int, visibleTotal int) bool {
	pageSize := r.End - r.Start + 1
	if pageSize <= 0 {
		return false
	}
	if r.ItemsCount <= 0 || r.ItemsCount >= pageSize {
		return false
	}
	if visibleTotal > 0 {
		return visibleTotal <= r.End+1
	}
	if onlineCount <= 0 {
		return true
	}
	return onlineCount <= r.End+1
}

func (s *guildCollectionState) commitPlan(plan pagingPlan, payload string) {
	s.Phase = plan.Phase
	s.LastRequestedStart = plan.RequestedStart
	s.LastRequestedEnd = plan.RequestedEnd
	s.NextExpectedRangeStart = plan.NextExpectedStart
	s.NextExpectedRangeEnd = plan.NextExpectedEnd
	s.LastSubscription = payload
	s.LastSubscriptionRanges = cloneMemberListRanges(plan.Ranges)
}

func (s *guildCollectionState) buildShallowExpandPlan(lastStart int, trigger string) pagingPlan {
	if lastStart <= 0 {
		return newPagingPlan(
			pagingPhaseShallowInitial,
			trigger,
			true,
			buildInitialSubscriptionRanges(),
			0,
			99,
		)
	}

	switch lastStart {
	case 100:
		return newPagingPlan(
			pagingPhaseShallowExpand100,
			trigger,
			false,
			buildShallowExpandRanges(100),
			100,
			199,
		)
	case 200:
		return newPagingPlan(
			pagingPhaseShallowExpand200,
			trigger,
			false,
			buildShallowExpandRanges(200),
			200,
			299,
		)
	default:
		return newPagingPlan(
			pagingPhaseDeepCompact,
			trigger,
			false,
			buildDeepCompactRanges(lastStart),
			lastStart,
			lastStart+99,
		)
	}
}

func (s *guildCollectionState) buildAdaptiveShallowPlan(trigger string) pagingPlan {
	candidates := s.adaptiveShallowRangeStarts()
	if len(candidates) == 0 {
		return s.buildShallowExpandPlan(100, trigger)
	}
	if s.AdaptiveRangeIndex < 0 {
		s.AdaptiveRangeIndex = 0
	}
	if s.AdaptiveRangeIndex >= len(candidates) {
		s.AdaptiveRangeIndex = len(candidates) - 1
	}

	start := candidates[s.AdaptiveRangeIndex]
	includeFlags := s.FirstValidSignalAt.IsZero()
	return newPagingPlan(
		pagingPhaseShallowAdaptive,
		trigger,
		includeFlags,
		buildAdaptiveShallowRanges(start),
		start,
		start+99,
	)
}

func (s *guildCollectionState) buildDeepCompactPlan(baseStart int, trigger string) pagingPlan {
	nextStart := alignRangeStart(baseStart + 100)
	return newPagingPlan(
		pagingPhaseDeepCompact,
		trigger,
		false,
		buildDeepCompactRanges(baseStart),
		baseStart,
		baseStart+99,
		nextStart,
		nextStart+99,
	)
}

func (s *guildCollectionState) buildDeepExpandPlan(baseStart int, trigger string) pagingPlan {
	nextStart := alignRangeStart(baseStart + 100)
	return newPagingPlan(
		pagingPhaseDeepExpand,
		trigger,
		false,
		buildDeepExpandRanges(baseStart),
		nextStart,
		nextStart+99,
		nextStart,
		nextStart+99,
	)
}

func newPagingPlan(phase pagingPhase, trigger string, includeFlags bool, ranges []model.MemberListRange, requestedStart int, requestedEnd int, nextExpected ...int) pagingPlan {
	plan := pagingPlan{
		Action:         pagingActionSend,
		Phase:          phase,
		Trigger:        trigger,
		IncludeFlags:   includeFlags,
		Ranges:         cloneMemberListRanges(ranges),
		RequestedStart: requestedStart,
		RequestedEnd:   requestedEnd,
	}
	if len(nextExpected) >= 2 {
		plan.NextExpectedStart = nextExpected[0]
		plan.NextExpectedEnd = nextExpected[1]
		return plan
	}
	plan.NextExpectedStart = requestedStart
	plan.NextExpectedEnd = requestedEnd
	return plan
}

func buildInitialSubscriptionRanges() []model.MemberListRange {
	return []model.MemberListRange{
		{Start: 0, End: 99},
	}
}

func buildShallowExpandRanges(lastStart int) []model.MemberListRange {
	ranges := []model.MemberListRange{
		{Start: 0, End: 99},
	}
	for start := 100; start <= lastStart; start += 100 {
		ranges = append(ranges, model.MemberListRange{
			Start: start,
			End:   start + 99,
		})
	}
	return ranges
}

func buildDeepCompactRanges(baseStart int) []model.MemberListRange {
	if baseStart <= 0 {
		return buildInitialSubscriptionRanges()
	}
	return []model.MemberListRange{
		{Start: 0, End: 99},
		{Start: baseStart, End: baseStart + 99},
	}
}

func buildAdaptiveShallowRanges(start int) []model.MemberListRange {
	if start <= 0 {
		return buildInitialSubscriptionRanges()
	}
	return []model.MemberListRange{
		{Start: 0, End: 99},
		{Start: start, End: start + 99},
	}
}

func buildDeepExpandRanges(baseStart int) []model.MemberListRange {
	nextStart := alignRangeStart(baseStart + 100)
	ranges := buildDeepCompactRanges(baseStart)
	ranges = append(ranges, model.MemberListRange{
		Start: nextStart,
		End:   nextStart + 99,
	})
	return ranges
}

func newestObservedRange(ranges []model.MemberListRange) (model.MemberListRange, bool) {
	if len(ranges) == 0 {
		return model.MemberListRange{}, false
	}
	return ranges[len(ranges)-1], true
}

func newestRangeWithMembers(ranges []model.MemberListRange) (model.MemberListRange, bool) {
	for i := len(ranges) - 1; i >= 0; i-- {
		if ranges[i].ItemsCount > 0 || ranges[i].ExtractedMembers > 0 {
			return ranges[i], true
		}
	}
	return model.MemberListRange{}, false
}

func observationHasPageContent(observation model.MemberListObservation) bool {
	_, ok := newestRangeWithMembers(observation.Ranges)
	return ok
}

func observationHasRangeStart(ranges []model.MemberListRange, expectedStart int) bool {
	for _, memberRange := range ranges {
		if memberRange.Start == expectedStart {
			return true
		}
	}
	return false
}

func cloneMemberListRanges(ranges []model.MemberListRange) []model.MemberListRange {
	if len(ranges) == 0 {
		return nil
	}
	cloned := make([]model.MemberListRange, len(ranges))
	copy(cloned, ranges)
	return cloned
}

func maxPagingStallRetriesForPhase(phase pagingPhase) int {
	switch phase {
	case pagingPhaseShallowExpand100, pagingPhaseShallowExpand200:
		return maxPagingStallRetriesShallowExpand
	case pagingPhaseShallowAdaptive:
		return maxPagingStallRetriesAdaptive
	default:
		return maxPagingStallRetriesDefault
	}
}

func (s *guildCollectionState) adaptiveShallowRangeStarts() []int {
	candidates := make([]int, 0, 6)
	appendUnique := func(value int) {
		if value <= 0 {
			return
		}
		for _, existing := range candidates {
			if existing == value {
				return
			}
		}
		candidates = append(candidates, value)
	}

	if s.LastVisibleMembersHint > 0 {
		appendUnique(s.LastVisibleMembersHint)
		appendUnique(s.LastVisibleMembersHint - 1)
		appendUnique(s.LastVisibleMembersHint + 1)
	}
	appendUnique(100)
	if s.LastVisibleItemsHint > 0 {
		appendUnique(s.LastVisibleItemsHint - 1)
		appendUnique(s.LastVisibleItemsHint)
	}
	return candidates
}

func (s *guildCollectionState) advanceAdaptiveShallowRangeCandidate() {
	candidates := s.adaptiveShallowRangeStarts()
	if len(candidates) == 0 {
		s.AdaptiveRangeIndex = 0
		return
	}
	for index, candidate := range candidates {
		if candidate != s.LastRequestedStart {
			continue
		}
		if index < len(candidates)-1 {
			s.AdaptiveRangeIndex = index + 1
		} else {
			s.AdaptiveRangeIndex = index
		}
		return
	}
	if s.AdaptiveRangeIndex < 0 {
		s.AdaptiveRangeIndex = 0
	}
	if s.AdaptiveRangeIndex >= len(candidates) {
		s.AdaptiveRangeIndex = len(candidates) - 1
	}
}

func observedVisibleItems(observation model.MemberListObservation) int {
	if observation.ItemsCount > 0 {
		return observation.ItemsCount
	}
	for _, memberRange := range observation.Ranges {
		if memberRange.ItemsCount > 0 {
			return memberRange.ItemsCount
		}
	}
	if observation.GroupsTotalCount > 0 || observation.GroupCount > 0 {
		return observation.GroupsTotalCount + observation.GroupCount
	}
	return 0
}

func observedVisibleMembers(observation model.MemberListObservation) int {
	if observation.ExtractedMembers > 0 {
		return observation.ExtractedMembers
	}
	for _, memberRange := range observation.Ranges {
		if memberRange.ExtractedMembers > 0 {
			return memberRange.ExtractedMembers
		}
	}
	return observation.GroupsTotalCount
}
