package desktop

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"discord_manager/internal/model"
)

const (
	memberExtraPreviewLimit   = 1024
	memberResultsMaxReadBytes = 64 * 1024 * 1024
)

type FrontendMemberResults struct {
	UpdatedAt            string                       `json:"updatedAt,omitempty"`
	RawCount             int                          `json:"rawCount"`
	DedupedCount         int                          `json:"dedupedCount"`
	GlobalDedupedCount   int                          `json:"globalDedupedCount"`
	DuplicateCount       int                          `json:"duplicateCount"`
	DuplicateRate        float64                      `json:"duplicateRate"`
	GuildCoverageCount   int                          `json:"guildCoverageCount"`
	ChannelCoverageCount int                          `json:"channelCoverageCount"`
	AccountCoverageCount int                          `json:"accountCoverageCount"`
	DeviceCoverageCount  int                          `json:"deviceCoverageCount"`
	RawItems             []FrontendMemberRecord       `json:"rawItems"`
	DedupedItems         []FrontendMemberRecord       `json:"dedupedItems"`
	FallbackRawItems     []FrontendMemberRecord       `json:"fallbackRawItems,omitempty"`
	GuildBuckets         []FrontendMemberSourceBucket `json:"guildBuckets"`
	ChannelBuckets       []FrontendMemberSourceBucket `json:"channelBuckets"`
	AccountBuckets       []FrontendMemberSourceBucket `json:"accountBuckets"`
	DeviceBuckets        []FrontendMemberSourceBucket `json:"deviceBuckets"`
}

type FrontendMemberRecord struct {
	RecordID                string          `json:"recordId"`
	DiscordUserID           string          `json:"discordUserId"`
	Username                string          `json:"username,omitempty"`
	GlobalName              string          `json:"globalName,omitempty"`
	Avatar                  string          `json:"avatar,omitempty"`
	GuildID                 string          `json:"guildId,omitempty"`
	GuildName               string          `json:"guildName,omitempty"`
	ChannelID               string          `json:"channelId,omitempty"`
	ChannelName             string          `json:"channelName,omitempty"`
	SourceDeviceID          string          `json:"sourceDeviceId,omitempty"`
	SourceDeviceLabel       string          `json:"sourceDeviceLabel,omitempty"`
	SourceAccountIdentityID string          `json:"sourceAccountIdentityId,omitempty"`
	SourceAccountLabel      string          `json:"sourceAccountLabel,omitempty"`
	SourceAccountSessionID  string          `json:"sourceAccountSessionId,omitempty"`
	SourceRunID             string          `json:"sourceRunId,omitempty"`
	RecTime                 string          `json:"recTime,omitempty"`
	JoinedAt                string          `json:"joinedAt,omitempty"`
	UserSign                string          `json:"userSign,omitempty"`
	RawTags                 json.RawMessage `json:"rawTags,omitempty"`
	RawClientStatusData     json.RawMessage `json:"rawClientStatusData,omitempty"`
	RawExtraPreview         string          `json:"rawExtraPreview,omitempty"`
	RawExtraTruncated       bool            `json:"rawExtraTruncated,omitempty"`
}

type FrontendMemberSourceBucket struct {
	BucketType        string `json:"bucketType"`
	BucketID          string `json:"bucketId"`
	BucketName        string `json:"bucketName,omitempty"`
	GuildID           string `json:"guildId,omitempty"`
	GuildName         string `json:"guildName,omitempty"`
	ChannelID         string `json:"channelId,omitempty"`
	ChannelName       string `json:"channelName,omitempty"`
	DeviceID          string `json:"deviceId,omitempty"`
	DeviceLabel       string `json:"deviceLabel,omitempty"`
	AccountIdentityID string `json:"accountIdentityId,omitempty"`
	AccountLabel      string `json:"accountLabel,omitempty"`
	AccountSessionID  string `json:"accountSessionId,omitempty"`
	RunID             string `json:"runId,omitempty"`
	RawCount          int    `json:"rawCount"`
	DedupedCount      int    `json:"dedupedCount"`
	LatestAt          string `json:"latestAt,omitempty"`
}

type memberRuntimeRunSummary struct {
	StartedAt string `json:"started_at"`
	UpdatedAt string `json:"updated_at"`
}

type memberRuntimeGuild struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type memberRuntimeResolution struct {
	ObservedAt          string `json:"observed_at"`
	GuildID             string `json:"guild_id"`
	GuildName           string `json:"guild_name"`
	SelectedChannelID   string `json:"selected_channel_id"`
	SelectedChannelName string `json:"selected_channel_name"`
}

type memberRuntimeAttempt struct {
	ObservedAt  string `json:"observed_at"`
	GuildID     string `json:"guild_id"`
	GuildName   string `json:"guild_name"`
	ChannelID   string `json:"channel_id"`
	ChannelName string `json:"channel_name"`
}

type memberChannelSource struct {
	GuildID     string
	GuildName   string
	ChannelID   string
	ChannelName string
}

type memberBucketAccumulator struct {
	FrontendMemberSourceBucket
}

type memberRuntimeInput struct {
	Identity      runtimeIdentity
	FileUpdatedAt time.Time
	RunSummary    memberRuntimeRunSummary
	Members       []model.CollectedMember
	Guilds        []memberRuntimeGuild
	Resolutions   []memberRuntimeResolution
	Attempts      []memberRuntimeAttempt
}

func defaultFrontendMemberResults() FrontendMemberResults {
	return FrontendMemberResults{
		RawItems:       []FrontendMemberRecord{},
		DedupedItems:   []FrontendMemberRecord{},
		GuildBuckets:   []FrontendMemberSourceBucket{},
		ChannelBuckets: []FrontendMemberSourceBucket{},
		AccountBuckets: []FrontendMemberSourceBucket{},
		DeviceBuckets:  []FrontendMemberSourceBucket{},
	}
}

func (b *BridgeService) readMemberResultsFixture(fixtures RuntimeFixtureBundle) string {
	inputs, err := b.collectMemberRuntimeInputs()
	if err == nil && len(inputs) > 0 {
		results, buildErr := buildFrontendMemberResults(inputs)
		if buildErr == nil {
			return marshalPrettyJSONString(results)
		}
	}

	return b.readRuntimeFixture("member-results.json")
}

func (b *BridgeService) collectMemberRuntimeInputs() ([]memberRuntimeInput, error) {
	roots := b.historyRuntimeRoots()
	if len(roots) == 0 {
		return nil, nil
	}

	profiles, err := b.loadManagedProfiles()
	if err != nil {
		profiles = nil
	}
	profileByRoot := make(map[string]ManagedProfileRecord, len(profiles))
	for _, profile := range profiles {
		profileByRoot[filepath.Clean(profile.RuntimeRoot)] = profile
	}

	inputs := make([]memberRuntimeInput, 0, len(roots))
	for _, root := range roots {
		cleanRoot := filepath.Clean(root)
		membersPath := filepath.Join(cleanRoot, "gateway", "members.ndjson")

		stat, err := os.Stat(membersPath)
		if err != nil {
			continue
		}
		if stat.Size() > memberResultsMaxReadBytes {
			continue
		}

		rawMembers, err := os.ReadFile(membersPath)
		if err != nil {
			continue
		}

		members, err := parseCollectedMembers(rawMembers)
		if err != nil || len(members) == 0 {
			continue
		}

		runtimeData, _ := b.readManagedProfileRuntimeData(cleanRoot)
		profile, hasProfile := profileByRoot[cleanRoot]
		var profileRef *ManagedProfileRecord
		if hasProfile {
			profileRef = &profile
		}

		runSummary, _ := readJSONFile[memberRuntimeRunSummary](filepath.Join(cleanRoot, "run-summary.json"))
		resolutions, _ := readNDJSONFile[memberRuntimeResolution](filepath.Join(cleanRoot, "collection-target-resolution.ndjson"))
		attempts, _ := readNDJSONFile[memberRuntimeAttempt](filepath.Join(cleanRoot, "collection-channel-attempts.ndjson"))
		guilds, _ := readJSONFile[[]memberRuntimeGuild](filepath.Join(cleanRoot, "guilds.json"))

		inputs = append(inputs, memberRuntimeInput{
			Identity:      deriveRuntimeIdentity(cleanRoot, runtimeData, profileRef),
			FileUpdatedAt: stat.ModTime(),
			RunSummary:    runSummary,
			Members:       members,
			Guilds:        guilds,
			Resolutions:   resolutions,
			Attempts:      attempts,
		})
	}

	return inputs, nil
}

func buildFrontendMemberResults(inputs []memberRuntimeInput) (FrontendMemberResults, error) {
	results := defaultFrontendMemberResults()
	if len(inputs) == 0 {
		return results, nil
	}

	rawItems := make([]FrontendMemberRecord, 0, 256)
	latestUpdatedAt := time.Time{}
	recordIndex := 0

	for _, input := range inputs {
		runStart := parseMemberTime(input.RunSummary.StartedAt)
		allResolutions := input.Resolutions
		allAttempts := input.Attempts
		resolutions := allResolutions
		attempts := allAttempts
		if !runStart.IsZero() {
			resolutions = filterMemberResolutionsByStart(resolutions, runStart)
			attempts = filterMemberAttemptsByStart(attempts, runStart)
		}

		guildNameByID := buildGuildNameLookup(input.Guilds, resolutions, attempts)
		channelSourceByID := buildChannelSourceLookup(resolutions, attempts, guildNameByID)
		fallbackGuildNameByID := buildGuildNameLookup(input.Guilds, allResolutions, allAttempts)
		fallbackChannelSourceByID := buildChannelSourceLookup(allResolutions, allAttempts, fallbackGuildNameByID)
		if input.FileUpdatedAt.After(latestUpdatedAt) {
			latestUpdatedAt = input.FileUpdatedAt
		}

		for _, member := range input.Members {
			recordTime := parseMemberTime(member.RecTime)
			if !runStart.IsZero() && (recordTime.IsZero() || recordTime.Before(runStart)) {
				record := buildFrontendMemberRecord(
					member,
					recordIndex,
					fallbackGuildNameByID,
					fallbackChannelSourceByID,
					input.Identity,
				)
				recordIndex++
				results.FallbackRawItems = append(results.FallbackRawItems, record)
				continue
			}

			record := buildFrontendMemberRecord(
				member,
				recordIndex,
				guildNameByID,
				channelSourceByID,
				input.Identity,
			)
			recordIndex++
			rawItems = append(rawItems, record)
			if !recordTime.IsZero() && recordTime.After(latestUpdatedAt) {
				latestUpdatedAt = recordTime
			}
		}
	}

	results.RawCount = len(rawItems)
	results.UpdatedAt = formatMemberTime(latestUpdatedAt)

	if len(rawItems) == 0 {
		results.RawItems = rawItems
		return results, nil
	}

	dedupedItems := dedupeFrontendMemberRecords(append([]FrontendMemberRecord(nil), rawItems...))
	sort.SliceStable(rawItems, func(i, j int) bool {
		return compareMemberRecordOrder(rawItems[i], rawItems[j]) < 0
	})

	results.RawItems = rawItems
	results.DedupedItems = dedupedItems
	results.DedupedCount = len(dedupedItems)
	results.GlobalDedupedCount = len(dedupedItems)
	results.DuplicateCount = results.RawCount - results.DedupedCount
	if results.RawCount > 0 {
		results.DuplicateRate = float64(results.DuplicateCount) / float64(results.RawCount)
	}

	guildBuckets, channelBuckets, accountBuckets, deviceBuckets := buildMemberSourceBuckets(rawItems)
	results.GuildBuckets = guildBuckets
	results.ChannelBuckets = channelBuckets
	results.AccountBuckets = accountBuckets
	results.DeviceBuckets = deviceBuckets
	results.GuildCoverageCount = len(guildBuckets)
	results.ChannelCoverageCount = len(channelBuckets)
	results.AccountCoverageCount = len(accountBuckets)
	results.DeviceCoverageCount = len(deviceBuckets)

	return results, nil
}

func parseCollectedMembers(data []byte) ([]model.CollectedMember, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, nil
	}

	if trimmed[0] == '[' && json.Valid(trimmed) {
		var items []model.CollectedMember
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return nil, fmt.Errorf("unmarshal collected member array: %w", err)
		}
		return items, nil
	}

	lines := strings.Split(strings.ReplaceAll(string(trimmed), "\r\n", "\n"), "\n")
	items := make([]model.CollectedMember, 0, len(lines))
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || !json.Valid([]byte(line)) {
			continue
		}

		switch line[0] {
		case '[':
			var batch []model.CollectedMember
			if err := json.Unmarshal([]byte(line), &batch); err != nil {
				continue
			}
			items = append(items, batch...)
		case '{':
			var item model.CollectedMember
			if err := json.Unmarshal([]byte(line), &item); err != nil {
				continue
			}
			items = append(items, item)
		}
	}

	return items, nil
}

func parseMemberNDJSON[T any](input string) ([]T, error) {
	lines := strings.Split(strings.ReplaceAll(strings.TrimSpace(input), "\r\n", "\n"), "\n")
	out := make([]T, 0, len(lines))
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || !json.Valid([]byte(line)) {
			continue
		}

		var item T
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			return out, err
		}
		out = append(out, item)
	}
	return out, nil
}

func filterMemberResolutionsByStart(
	items []memberRuntimeResolution,
	start time.Time,
) []memberRuntimeResolution {
	if start.IsZero() {
		return items
	}

	out := make([]memberRuntimeResolution, 0, len(items))
	for _, item := range items {
		observedAt := parseMemberTime(item.ObservedAt)
		if observedAt.IsZero() || observedAt.Before(start) {
			continue
		}
		out = append(out, item)
	}
	return out
}

func filterMemberAttemptsByStart(
	items []memberRuntimeAttempt,
	start time.Time,
) []memberRuntimeAttempt {
	if start.IsZero() {
		return items
	}

	out := make([]memberRuntimeAttempt, 0, len(items))
	for _, item := range items {
		observedAt := parseMemberTime(item.ObservedAt)
		if observedAt.IsZero() || observedAt.Before(start) {
			continue
		}
		out = append(out, item)
	}
	return out
}

func buildGuildNameLookup(
	guilds []memberRuntimeGuild,
	resolutions []memberRuntimeResolution,
	attempts []memberRuntimeAttempt,
) map[string]string {
	lookup := make(map[string]string, len(guilds))

	for _, guild := range guilds {
		if strings.TrimSpace(guild.ID) == "" || strings.TrimSpace(guild.Name) == "" {
			continue
		}
		lookup[guild.ID] = guild.Name
	}
	for _, resolution := range resolutions {
		if strings.TrimSpace(resolution.GuildID) == "" || strings.TrimSpace(resolution.GuildName) == "" {
			continue
		}
		lookup[resolution.GuildID] = resolution.GuildName
	}
	for _, attempt := range attempts {
		if strings.TrimSpace(attempt.GuildID) == "" || strings.TrimSpace(attempt.GuildName) == "" {
			continue
		}
		lookup[attempt.GuildID] = attempt.GuildName
	}

	return lookup
}

func buildChannelSourceLookup(
	resolutions []memberRuntimeResolution,
	attempts []memberRuntimeAttempt,
	guildNameByID map[string]string,
) map[string]memberChannelSource {
	lookup := make(map[string]memberChannelSource)

	for _, resolution := range resolutions {
		channelID := strings.TrimSpace(resolution.SelectedChannelID)
		if channelID == "" {
			continue
		}
		guildID := strings.TrimSpace(resolution.GuildID)
		guildName := strings.TrimSpace(resolution.GuildName)
		if guildName == "" {
			guildName = guildNameByID[guildID]
		}

		lookup[channelID] = memberChannelSource{
			GuildID:     guildID,
			GuildName:   guildName,
			ChannelID:   channelID,
			ChannelName: strings.TrimSpace(resolution.SelectedChannelName),
		}
	}

	for _, attempt := range attempts {
		channelID := strings.TrimSpace(attempt.ChannelID)
		if channelID == "" {
			continue
		}
		guildID := strings.TrimSpace(attempt.GuildID)
		guildName := strings.TrimSpace(attempt.GuildName)
		if guildName == "" {
			guildName = guildNameByID[guildID]
		}

		current := lookup[channelID]
		if current.GuildID == "" {
			current.GuildID = guildID
		}
		if current.GuildName == "" {
			current.GuildName = guildName
		}
		if current.ChannelID == "" {
			current.ChannelID = channelID
		}
		if current.ChannelName == "" {
			current.ChannelName = strings.TrimSpace(attempt.ChannelName)
		}
		lookup[channelID] = current
	}

	return lookup
}

func buildFrontendMemberRecord(
	member model.CollectedMember,
	index int,
	guildNameByID map[string]string,
	channelSourceByID map[string]memberChannelSource,
	identity runtimeIdentity,
) FrontendMemberRecord {
	guildID := strings.TrimSpace(member.ChannelID)
	channelID := strings.TrimSpace(member.ChannelChildID)
	guildName := strings.TrimSpace(member.ChannelName)
	channelName := ""

	if channelSource, ok := channelSourceByID[channelID]; ok {
		if guildID == "" {
			guildID = channelSource.GuildID
		}
		if guildName == "" {
			guildName = channelSource.GuildName
		}
		channelName = channelSource.ChannelName
	}
	if guildName == "" && guildID != "" {
		guildName = guildNameByID[guildID]
	}

	extraPreview, truncated := previewMemberJSON(member.Extra, memberExtraPreviewLimit)
	return FrontendMemberRecord{
		RecordID:                buildMemberRecordID(member.DiscordUserID, index, identity),
		DiscordUserID:           strings.TrimSpace(member.DiscordUserID),
		Username:                strings.TrimSpace(member.Username),
		GlobalName:              strings.TrimSpace(member.GlobalName),
		Avatar:                  strings.TrimSpace(member.Avatar),
		GuildID:                 guildID,
		GuildName:               guildName,
		ChannelID:               channelID,
		ChannelName:             channelName,
		SourceDeviceID:          identity.DeviceID,
		SourceDeviceLabel:       identity.DeviceLabel,
		SourceAccountIdentityID: identity.AccountIdentityID,
		SourceAccountLabel:      identity.AccountLabel,
		SourceAccountSessionID:  identity.AccountSessionID,
		SourceRunID:             identity.RunID,
		RecTime:                 strings.TrimSpace(member.RecTime),
		JoinedAt:                strings.TrimSpace(member.JoinedAt),
		UserSign:                strings.TrimSpace(member.UserSign),
		RawTags:                 normalizeMemberRawJSON(member.Tags),
		RawClientStatusData:     normalizeMemberRawJSON(member.ClientStatusData),
		RawExtraPreview:         extraPreview,
		RawExtraTruncated:       truncated,
	}
}

func buildMemberRecordID(discordUserID string, index int, identity runtimeIdentity) string {
	userID := strings.TrimSpace(discordUserID)
	if userID == "" {
		userID = "member"
	}
	sourceID := firstNonEmpty(identity.RunID, identity.AccountSessionID, identity.DeviceID, "runtime")
	return fmt.Sprintf("%s:%s:%06d", sourceID, userID, index)
}

func normalizeMemberRawJSON(input json.RawMessage) json.RawMessage {
	trimmed := bytes.TrimSpace(input)
	if len(trimmed) == 0 || !json.Valid(trimmed) {
		return nil
	}
	if bytes.Equal(trimmed, []byte("null")) || bytes.Equal(trimmed, []byte("{}")) || bytes.Equal(trimmed, []byte("[]")) {
		return nil
	}
	return append(json.RawMessage(nil), trimmed...)
}

func previewMemberJSON(input json.RawMessage, limit int) (string, bool) {
	trimmed := bytes.TrimSpace(input)
	if len(trimmed) == 0 || !json.Valid(trimmed) {
		return "", false
	}

	var compact bytes.Buffer
	if err := json.Compact(&compact, trimmed); err != nil {
		return "", false
	}

	content := compact.String()
	if limit <= 0 || len(content) <= limit {
		return content, false
	}
	if limit <= 3 {
		return content[:limit], true
	}
	return content[:limit-3] + "...", true
}

func dedupeFrontendMemberRecords(items []FrontendMemberRecord) []FrontendMemberRecord {
	if len(items) == 0 {
		return nil
	}

	type indexedRecord struct {
		record FrontendMemberRecord
		index  int
	}

	latestByUser := make(map[string]indexedRecord, len(items))
	for index, item := range items {
		key := strings.TrimSpace(item.DiscordUserID)
		if key == "" {
			key = item.RecordID
		}

		current, exists := latestByUser[key]
		if !exists || memberRecordLess(current.record, item, current.index, index) {
			latestByUser[key] = indexedRecord{record: item, index: index}
		}
	}

	out := make([]FrontendMemberRecord, 0, len(latestByUser))
	for _, item := range latestByUser {
		out = append(out, item.record)
	}

	sort.SliceStable(out, func(i, j int) bool {
		return compareMemberRecordOrder(out[i], out[j]) < 0
	})
	return out
}

func memberRecordLess(current FrontendMemberRecord, incoming FrontendMemberRecord, currentIndex int, incomingIndex int) bool {
	currentTime := parseMemberTime(current.RecTime)
	incomingTime := parseMemberTime(incoming.RecTime)

	switch {
	case currentTime.IsZero() && incomingTime.IsZero():
		return incomingIndex > currentIndex
	case currentTime.IsZero():
		return true
	case incomingTime.IsZero():
		return false
	case incomingTime.After(currentTime):
		return true
	case incomingTime.Before(currentTime):
		return false
	default:
		return incomingIndex > currentIndex
	}
}

func compareMemberRecordOrder(left FrontendMemberRecord, right FrontendMemberRecord) int {
	leftTime := parseMemberTime(left.RecTime)
	rightTime := parseMemberTime(right.RecTime)

	switch {
	case !leftTime.IsZero() && !rightTime.IsZero():
		if leftTime.After(rightTime) {
			return -1
		}
		if leftTime.Before(rightTime) {
			return 1
		}
	case !leftTime.IsZero():
		return -1
	case !rightTime.IsZero():
		return 1
	}

	if left.DiscordUserID < right.DiscordUserID {
		return -1
	}
	if left.DiscordUserID > right.DiscordUserID {
		return 1
	}
	if left.RecordID < right.RecordID {
		return -1
	}
	if left.RecordID > right.RecordID {
		return 1
	}
	return 0
}

func buildMemberSourceBuckets(
	rawItems []FrontendMemberRecord,
) ([]FrontendMemberSourceBucket, []FrontendMemberSourceBucket, []FrontendMemberSourceBucket, []FrontendMemberSourceBucket) {
	guildAccumulators := map[string]*memberBucketAccumulator{}
	channelAccumulators := map[string]*memberBucketAccumulator{}
	accountAccumulators := map[string]*memberBucketAccumulator{}
	deviceAccumulators := map[string]*memberBucketAccumulator{}
	guildSeen := map[string]map[string]struct{}{}
	channelSeen := map[string]map[string]struct{}{}
	accountSeen := map[string]map[string]struct{}{}
	deviceSeen := map[string]map[string]struct{}{}

	for _, item := range rawItems {
		if accumulator := ensureGuildBucket(guildAccumulators, item); accumulator != nil {
			accumulator.RawCount++
			accumulator.LatestAt = laterMemberTimestamp(accumulator.LatestAt, item.RecTime)
			trackBucketUnique(guildSeen, accumulator.BucketID, item)
		}
		if accumulator := ensureChannelBucket(channelAccumulators, item); accumulator != nil {
			accumulator.RawCount++
			accumulator.LatestAt = laterMemberTimestamp(accumulator.LatestAt, item.RecTime)
			trackBucketUnique(channelSeen, accumulator.BucketID, item)
		}
		if accumulator := ensureAccountBucket(accountAccumulators, item); accumulator != nil {
			accumulator.RawCount++
			accumulator.LatestAt = laterMemberTimestamp(accumulator.LatestAt, item.RecTime)
			trackBucketUnique(accountSeen, accumulator.BucketID, item)
		}
		if accumulator := ensureDeviceBucket(deviceAccumulators, item); accumulator != nil {
			accumulator.RawCount++
			accumulator.LatestAt = laterMemberTimestamp(accumulator.LatestAt, item.RecTime)
			trackBucketUnique(deviceSeen, accumulator.BucketID, item)
		}
	}

	applyBucketDedupedCounts(guildAccumulators, guildSeen)
	applyBucketDedupedCounts(channelAccumulators, channelSeen)
	applyBucketDedupedCounts(accountAccumulators, accountSeen)
	applyBucketDedupedCounts(deviceAccumulators, deviceSeen)

	guildBuckets := flattenMemberBuckets(guildAccumulators)
	channelBuckets := flattenMemberBuckets(channelAccumulators)
	accountBuckets := flattenMemberBuckets(accountAccumulators)
	deviceBuckets := flattenMemberBuckets(deviceAccumulators)
	return guildBuckets, channelBuckets, accountBuckets, deviceBuckets
}

func ensureGuildBucket(
	accumulators map[string]*memberBucketAccumulator,
	item FrontendMemberRecord,
) *memberBucketAccumulator {
	guildID := strings.TrimSpace(item.GuildID)
	if guildID == "" {
		return nil
	}

	accumulator := accumulators[guildID]
	if accumulator == nil {
		accumulator = &memberBucketAccumulator{
			FrontendMemberSourceBucket: FrontendMemberSourceBucket{
				BucketType: "guild",
				BucketID:   guildID,
				BucketName: firstNonEmptyMember(item.GuildName, guildID),
				GuildID:    guildID,
				GuildName:  firstNonEmptyMember(item.GuildName, guildID),
			},
		}
		accumulators[guildID] = accumulator
	}

	if accumulator.BucketName == "" {
		accumulator.BucketName = firstNonEmptyMember(item.GuildName, guildID)
	}
	if accumulator.GuildName == "" {
		accumulator.GuildName = firstNonEmptyMember(item.GuildName, guildID)
	}
	return accumulator
}

func ensureChannelBucket(
	accumulators map[string]*memberBucketAccumulator,
	item FrontendMemberRecord,
) *memberBucketAccumulator {
	channelID := strings.TrimSpace(item.ChannelID)
	if channelID == "" {
		return nil
	}

	accumulator := accumulators[channelID]
	if accumulator == nil {
		accumulator = &memberBucketAccumulator{
			FrontendMemberSourceBucket: FrontendMemberSourceBucket{
				BucketType:  "channel",
				BucketID:    channelID,
				BucketName:  firstNonEmptyMember(item.ChannelName, channelID),
				GuildID:     strings.TrimSpace(item.GuildID),
				GuildName:   strings.TrimSpace(item.GuildName),
				ChannelID:   channelID,
				ChannelName: firstNonEmptyMember(item.ChannelName, channelID),
			},
		}
		accumulators[channelID] = accumulator
	}

	if accumulator.BucketName == "" {
		accumulator.BucketName = firstNonEmptyMember(item.ChannelName, channelID)
	}
	if accumulator.ChannelName == "" {
		accumulator.ChannelName = firstNonEmptyMember(item.ChannelName, channelID)
	}
	if accumulator.GuildID == "" {
		accumulator.GuildID = strings.TrimSpace(item.GuildID)
	}
	if accumulator.GuildName == "" {
		accumulator.GuildName = strings.TrimSpace(item.GuildName)
	}
	return accumulator
}

func ensureAccountBucket(
	accumulators map[string]*memberBucketAccumulator,
	item FrontendMemberRecord,
) *memberBucketAccumulator {
	accountID := strings.TrimSpace(item.SourceAccountIdentityID)
	if accountID == "" {
		return nil
	}

	accumulator := accumulators[accountID]
	if accumulator == nil {
		accumulator = &memberBucketAccumulator{
			FrontendMemberSourceBucket: FrontendMemberSourceBucket{
				BucketType:        "account",
				BucketID:          accountID,
				BucketName:        firstNonEmptyMember(item.SourceAccountLabel, accountID),
				AccountIdentityID: accountID,
				AccountLabel:      firstNonEmptyMember(item.SourceAccountLabel, accountID),
				AccountSessionID:  strings.TrimSpace(item.SourceAccountSessionID),
			},
		}
		accumulators[accountID] = accumulator
	}

	if accumulator.BucketName == "" {
		accumulator.BucketName = firstNonEmptyMember(item.SourceAccountLabel, accountID)
	}
	if accumulator.AccountLabel == "" {
		accumulator.AccountLabel = firstNonEmptyMember(item.SourceAccountLabel, accountID)
	}
	if accumulator.AccountSessionID == "" {
		accumulator.AccountSessionID = strings.TrimSpace(item.SourceAccountSessionID)
	}
	return accumulator
}

func ensureDeviceBucket(
	accumulators map[string]*memberBucketAccumulator,
	item FrontendMemberRecord,
) *memberBucketAccumulator {
	deviceID := strings.TrimSpace(item.SourceDeviceID)
	if deviceID == "" {
		return nil
	}

	accumulator := accumulators[deviceID]
	if accumulator == nil {
		accumulator = &memberBucketAccumulator{
			FrontendMemberSourceBucket: FrontendMemberSourceBucket{
				BucketType:  "device",
				BucketID:    deviceID,
				BucketName:  firstNonEmptyMember(item.SourceDeviceLabel, deviceID),
				DeviceID:    deviceID,
				DeviceLabel: firstNonEmptyMember(item.SourceDeviceLabel, deviceID),
				RunID:       strings.TrimSpace(item.SourceRunID),
			},
		}
		accumulators[deviceID] = accumulator
	}

	if accumulator.BucketName == "" {
		accumulator.BucketName = firstNonEmptyMember(item.SourceDeviceLabel, deviceID)
	}
	if accumulator.DeviceLabel == "" {
		accumulator.DeviceLabel = firstNonEmptyMember(item.SourceDeviceLabel, deviceID)
	}
	if accumulator.RunID == "" {
		accumulator.RunID = strings.TrimSpace(item.SourceRunID)
	}
	return accumulator
}

func trackBucketUnique(seen map[string]map[string]struct{}, bucketID string, item FrontendMemberRecord) {
	key := strings.TrimSpace(bucketID)
	if key == "" {
		return
	}
	if seen[key] == nil {
		seen[key] = make(map[string]struct{})
	}
	seen[key][memberDedupKey(item)] = struct{}{}
}

func applyBucketDedupedCounts(
	accumulators map[string]*memberBucketAccumulator,
	seen map[string]map[string]struct{},
) {
	for bucketID, accumulator := range accumulators {
		if accumulator == nil {
			continue
		}
		accumulator.DedupedCount = len(seen[bucketID])
	}
}

func flattenMemberBuckets(accumulators map[string]*memberBucketAccumulator) []FrontendMemberSourceBucket {
	out := make([]FrontendMemberSourceBucket, 0, len(accumulators))
	for _, accumulator := range accumulators {
		out = append(out, accumulator.FrontendMemberSourceBucket)
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].DedupedCount != out[j].DedupedCount {
			return out[i].DedupedCount > out[j].DedupedCount
		}
		if out[i].RawCount != out[j].RawCount {
			return out[i].RawCount > out[j].RawCount
		}

		leftTime := parseMemberTime(out[i].LatestAt)
		rightTime := parseMemberTime(out[j].LatestAt)
		switch {
		case !leftTime.IsZero() && !rightTime.IsZero():
			if leftTime.After(rightTime) {
				return true
			}
			if leftTime.Before(rightTime) {
				return false
			}
		case !leftTime.IsZero():
			return true
		case !rightTime.IsZero():
			return false
		}

		return out[i].BucketName < out[j].BucketName
	})

	return out
}

func memberDedupKey(item FrontendMemberRecord) string {
	key := strings.TrimSpace(item.DiscordUserID)
	if key != "" {
		return key
	}
	return strings.TrimSpace(item.RecordID)
}

func laterMemberTimestamp(current string, candidate string) string {
	currentTime := parseMemberTime(current)
	candidateTime := parseMemberTime(candidate)

	switch {
	case currentTime.IsZero():
		return candidate
	case candidateTime.IsZero():
		return current
	case candidateTime.After(currentTime):
		return candidate
	default:
		return current
	}
}

func parseMemberTime(value string) time.Time {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return time.Time{}
	}

	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05",
	}

	for _, layout := range layouts {
		if parsed, err := time.Parse(layout, trimmed); err == nil {
			return parsed
		}
	}
	return time.Time{}
}

func formatMemberTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.Format(time.RFC3339Nano)
}

func firstNonEmptyMember(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
