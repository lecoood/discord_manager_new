package gateway

import (
	"bytes"
	"compress/zlib"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"

	"discord_manager/internal/logging"
	"discord_manager/internal/model"
)

type SessionProvider interface {
	Snapshot() model.SessionContext
}

type streamState struct {
	compressed []byte
	decodedLen int
}

type Collector struct {
	logger  *logging.Logger
	session SessionProvider
	events  chan model.GatewayEvent
	members chan []model.CollectedMember

	mu           sync.RWMutex
	diagnostics  model.GatewayDiagnostics
	sessionState model.GatewaySessionState
	activeConn   model.GatewayConnection
	guilds       []model.GatewayGuild
	target       model.CollectionTarget

	streamMu sync.Mutex
	streams  map[string]*streamState
}

func NewCollector(queueSize int, session SessionProvider, logger *logging.Logger) *Collector {
	return &Collector{
		logger:  logger,
		session: session,
		events:  make(chan model.GatewayEvent, queueSize),
		members: make(chan []model.CollectedMember, queueSize),
		streams: make(map[string]*streamState),
		sessionState: model.GatewaySessionState{
			Status: model.GatewaySessionStatusIdle,
		},
	}
}

func (c *Collector) Events() <-chan model.GatewayEvent {
	return c.events
}

func (c *Collector) Members() <-chan []model.CollectedMember {
	return c.members
}

func (c *Collector) Diagnostics() model.GatewayDiagnostics {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.diagnostics
}

func (c *Collector) SessionState() model.GatewaySessionState {
	c.mu.RLock()
	defer c.mu.RUnlock()

	state := c.sessionState
	if c.sessionState.ActiveConnection != nil {
		connCopy := *c.sessionState.ActiveConnection
		state.ActiveConnection = &connCopy
	}
	return state
}

func (c *Collector) Guilds() []model.GatewayGuild {
	c.mu.RLock()
	defer c.mu.RUnlock()

	out := make([]model.GatewayGuild, len(c.guilds))
	copy(out, c.guilds)
	return out
}

func (c *Collector) SetGuilds(guilds []model.GatewayGuild) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if len(guilds) == 0 {
		c.guilds = nil
		c.diagnostics.GuildCatalogCount = 0
		return
	}

	c.guilds = make([]model.GatewayGuild, len(guilds))
	copy(c.guilds, guilds)
	c.diagnostics.GuildCatalogCount = len(c.guilds)
}

func (c *Collector) ActiveConnection() (model.GatewayConnection, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.activeConn.Theology == 0 {
		return model.GatewayConnection{}, false
	}
	return c.activeConn, true
}

func (c *Collector) SetCollectionTarget(target model.CollectionTarget) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.target = target
}

func (c *Collector) CollectionTarget() model.CollectionTarget {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.target
}

func (c *Collector) Consume(event model.ProxyWSEvent) {
	if !isDiscordGateway(event.URL) {
		return
	}

	gatewayEvent := model.GatewayEvent{
		Time:        event.Time,
		Stage:       stageName(event.Type),
		Type:        event.Type,
		URL:         event.URL,
		MessageType: event.MessageType,
		Direction:   directionName(event.Type),
		PID:         event.PID,
		ProcessName: event.ProcessName,
		ClientIP:    event.ClientIP,
		RawBody:     append([]byte(nil), event.Body...),
	}

	switch event.Type {
	case 1:
		c.resetStream(event)
	case 4:
		c.dropStream(event)
	}

	c.populatePayload(&gatewayEvent)
	c.updateConnectionState(event)
	c.updateReadyState(gatewayEvent)

	var members []model.CollectedMember
	if gatewayEvent.Payload.Type == "GUILD_MEMBER_LIST_UPDATE" {
		summary, extracted, ok := ExtractMembersFromMemberList(
			gatewayEvent.Payload.Data,
			gatewayEvent.Time,
			c.session.Snapshot(),
			c.collectionTarget(),
		)
		if ok {
			gatewayEvent.MemberList = &summary
			members = extracted
		}
	}

	c.recordEvent(gatewayEvent)

	select {
	case c.events <- gatewayEvent:
	default:
		c.logger.Warn("gateway", "dropping gateway event because queue is full", "stage", gatewayEvent.Stage, "url", gatewayEvent.URL)
	}

	if len(members) == 0 {
		return
	}

	c.recordMembers(len(members), gatewayEvent.Time)

	select {
	case c.members <- members:
	default:
		c.logger.Warn("gateway", "dropping collected members because queue is full", "count", len(members), "event", gatewayEvent.Payload.Type)
	}
}

func (c *Collector) populatePayload(event *model.GatewayEvent) {
	if len(event.RawBody) == 0 {
		return
	}

	if event.Type == 3 && event.MessageType == 2 && usesZlibStream(event.URL) {
		decoded, err := c.decodeServerZlibStream(*event)
		if err != nil {
			event.DecodeError = err.Error()
			return
		}
		if len(decoded) == 0 {
			return
		}

		event.DecodedBody = append([]byte(nil), decoded...)
		event.DecodedBytes = len(decoded)
		event.Compression = "zlib-stream"

		payload, err := parseGatewayPayload(decoded)
		if err != nil {
			event.ParseError = err.Error()
			return
		}
		event.Payload = payload
		return
	}

	if !shouldParseJSON(event.MessageType, event.RawBody) {
		return
	}

	payload, err := parseGatewayPayload(event.RawBody)
	if err != nil {
		event.ParseError = err.Error()
		return
	}
	event.Payload = payload
}

func (c *Collector) decodeServerZlibStream(event model.GatewayEvent) ([]byte, error) {
	key := streamKey(event.PID, event.ClientIP, event.URL)

	c.streamMu.Lock()
	defer c.streamMu.Unlock()

	state := c.streams[key]
	if state == nil {
		state = &streamState{}
		c.streams[key] = state
	}

	state.compressed = append(state.compressed, event.RawBody...)
	decoded, err := inflateCompressedHistory(state.compressed)
	if err != nil {
		return nil, err
	}

	previousLen := state.decodedLen
	if len(decoded) < previousLen {
		previousLen = 0
	}
	delta := append([]byte(nil), decoded[previousLen:]...)
	state.decodedLen = len(decoded)
	return delta, nil
}

func (c *Collector) resetStream(event model.ProxyWSEvent) {
	key := streamKey(event.PID, event.ClientIP, event.URL)

	c.streamMu.Lock()
	c.streams[key] = &streamState{}
	c.streamMu.Unlock()
}

func (c *Collector) dropStream(event model.ProxyWSEvent) {
	key := streamKey(event.PID, event.ClientIP, event.URL)

	c.streamMu.Lock()
	delete(c.streams, key)
	c.streamMu.Unlock()
}

func (c *Collector) recordEvent(event model.GatewayEvent) {
	c.mu.Lock()
	defer c.mu.Unlock()

	eventTime := event.Time
	if eventTime.IsZero() {
		eventTime = time.Now()
	}

	c.diagnostics.UpdatedAt = eventTime
	c.diagnostics.TotalEvents++
	c.diagnostics.LastEventAt = &eventTime
	c.diagnostics.LastStage = event.Stage
	c.diagnostics.LastDirection = event.Direction
	c.diagnostics.LastURL = event.URL
	c.diagnostics.LastMessageType = event.MessageType
	c.diagnostics.LastPayloadType = event.Payload.Type
	c.diagnostics.LastDecodeError = event.DecodeError
	c.diagnostics.LastParseError = event.ParseError
	c.diagnostics.ActiveTheology = c.activeConn.Theology
	c.diagnostics.ActiveGatewayURL = c.activeConn.URL
	c.diagnostics.GuildCatalogCount = len(c.guilds)
	c.diagnostics.LastDisconnectAt = c.sessionState.LastDisconnectAt
	c.diagnostics.LastReconnectAt = c.sessionState.LastReconnectAt
	c.diagnostics.RecoveryStartedAt = c.sessionState.RecoveryStartedAt
	c.diagnostics.ReconnectCount = c.sessionState.ReconnectCount
	c.diagnostics.SessionStatus = c.sessionState.Status

	switch event.Type {
	case 1:
		c.diagnostics.ConnectionOKCount++
	case 2:
		c.diagnostics.ClientSendCount++
	case 3:
		c.diagnostics.ServerSendCount++
	case 4:
		c.diagnostics.DisconnectCount++
	}

	if event.DecodedBytes > 0 {
		c.diagnostics.DecodedPayloadCount++
	}
	if event.DecodeError != "" {
		c.diagnostics.DecodeErrorCount++
	}
	if hasParsedPayload(event) {
		c.diagnostics.ParsedPayloadCount++
	}
	if event.ParseError != "" {
		c.diagnostics.ParseErrorCount++
	}

	if isRelevantPayload(event.Payload.Type) {
		c.diagnostics.RelevantPayloadCount++
	}

	switch event.Payload.Type {
	case "READY":
		c.diagnostics.LastReadyAt = &eventTime
	case "GUILD_MEMBER_LIST_UPDATE":
		c.diagnostics.LastMemberListUpdateAt = &eventTime
		if event.MemberList != nil {
			c.diagnostics.LastMemberListGuildID = event.MemberList.GuildID
			c.diagnostics.LastMemberListOnlineCount = event.MemberList.OnlineCount
			c.diagnostics.LastMemberListRangeStart = event.MemberList.RangeStart
			c.diagnostics.LastMemberListRangeEnd = event.MemberList.RangeEnd
			c.diagnostics.LastMemberListOpsCount = event.MemberList.OpsCount
			c.diagnostics.LastMemberListItemCount = event.MemberList.ItemsCount
			c.diagnostics.LastMemberListExtractedCount = event.MemberList.ExtractedMembers
		}
	}
}

func (c *Collector) collectionTarget() model.CollectionTarget {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.target
}

func (c *Collector) updateConnectionState(event model.ProxyWSEvent) {
	if event.Theology == 0 {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	eventTime := event.Time
	if eventTime.IsZero() {
		eventTime = time.Now()
	}

	switch event.Type {
	case 1:
		reconnecting := c.sessionState.Status == model.GatewaySessionStatusRecovering ||
			c.sessionState.Status == model.GatewaySessionStatusDisconnected ||
			c.sessionState.LastDisconnectAt != nil
		c.activeConn = model.GatewayConnection{
			Theology:  event.Theology,
			URL:       event.URL,
			PID:       event.PID,
			ClientIP:  event.ClientIP,
			UpdatedAt: eventTime,
		}
		c.sessionState.ActiveConnection = cloneGatewayConnection(c.activeConn)
		c.sessionState.Status = model.GatewaySessionStatusConnecting
		c.sessionState.UpdatedAt = eventTime
		if reconnecting {
			c.sessionState.ReconnectCount++
			c.sessionState.LastReconnectAt = cloneTimePtr(eventTime)
		}
	case 4:
		if c.activeConn.Theology == event.Theology {
			c.activeConn = model.GatewayConnection{}
		}
		c.sessionState.ActiveConnection = nil
		c.sessionState.Status = model.GatewaySessionStatusRecovering
		c.sessionState.UpdatedAt = eventTime
		c.sessionState.LastDisconnectAt = cloneTimePtr(eventTime)
		c.sessionState.RecoveryStartedAt = cloneTimePtr(eventTime)
	default:
		if c.activeConn.Theology == event.Theology {
			c.activeConn.UpdatedAt = eventTime
			c.activeConn.URL = event.URL
			c.activeConn.PID = event.PID
			c.activeConn.ClientIP = event.ClientIP
			c.sessionState.ActiveConnection = cloneGatewayConnection(c.activeConn)
			c.sessionState.UpdatedAt = eventTime
		}
	}
}

func (c *Collector) updateReadyState(event model.GatewayEvent) {
	if event.Payload.Type != "READY" || len(event.Payload.Data) == 0 {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if guilds := parseReadyGuilds(event.Payload.Data); len(guilds) > 0 {
		c.guilds = guilds
	}
	eventTime := event.Time
	if eventTime.IsZero() {
		eventTime = time.Now()
	}
	c.sessionState.Status = model.GatewaySessionStatusReady
	c.sessionState.UpdatedAt = eventTime
	c.sessionState.LastReadyAt = cloneTimePtr(eventTime)
	c.sessionState.RecoveryStartedAt = nil
	if c.activeConn.Theology != 0 {
		c.sessionState.ActiveConnection = cloneGatewayConnection(c.activeConn)
	}
}

func (c *Collector) recordMembers(count int, when time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if when.IsZero() {
		when = time.Now()
	}
	c.diagnostics.UpdatedAt = when
	c.diagnostics.LastMemberBatchAt = &when
	c.diagnostics.LastMemberBatchCount = count
	c.diagnostics.TotalMembersEmitted += count
}

func isDiscordGateway(rawURL string) bool {
	url := strings.ToLower(rawURL)
	if strings.Contains(url, "remote-auth-gateway.discord.gg") {
		return false
	}
	return strings.Contains(url, "gateway.discord.gg")
}

func usesZlibStream(rawURL string) bool {
	return strings.Contains(strings.ToLower(rawURL), "compress=zlib-stream")
}

func stageName(typ int) string {
	switch typ {
	case 1:
		return "connection_ok"
	case 2:
		return "client_send"
	case 3:
		return "server_send"
	case 4:
		return "disconnect"
	default:
		return "unknown"
	}
}

func directionName(typ int) string {
	switch typ {
	case 2:
		return "client_to_server"
	case 3:
		return "server_to_client"
	default:
		return "control"
	}
}

func inflateCompressedHistory(compressed []byte) ([]byte, error) {
	reader, err := zlib.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, fmt.Errorf("create zlib reader: %w", err)
	}
	defer reader.Close()

	decoded, err := io.ReadAll(reader)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !strings.Contains(err.Error(), "unexpected EOF") {
		return nil, fmt.Errorf("inflate zlib stream: %w", err)
	}
	return decoded, nil
}

func parseGatewayPayload(body []byte) (model.GatewayPayload, error) {
	var payload struct {
		Op       int             `json:"op"`
		Sequence *int            `json:"s"`
		Type     *string         `json:"t"`
		Data     json.RawMessage `json:"d"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return model.GatewayPayload{}, err
	}

	result := model.GatewayPayload{
		Op:   payload.Op,
		Data: payload.Data,
	}
	if payload.Sequence != nil {
		result.Sequence = *payload.Sequence
	}
	if payload.Type != nil {
		result.Type = *payload.Type
	}
	return result, nil
}

func shouldParseJSON(messageType int, body []byte) bool {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return false
	}
	if messageType == 1 {
		return true
	}
	return trimmed[0] == '{' || trimmed[0] == '['
}

func hasParsedPayload(event model.GatewayEvent) bool {
	return event.Payload.Op != 0 || event.Payload.Type != "" || len(event.Payload.Data) > 0
}

func isRelevantPayload(eventType string) bool {
	switch eventType {
	case "READY", "READY_SUPPLEMENTAL", "GUILD_MEMBER_LIST_UPDATE":
		return true
	default:
		return false
	}
}

func streamKey(pid int, clientIP string, rawURL string) string {
	return fmt.Sprintf("%d|%s|%s", pid, clientIP, strings.ToLower(rawURL))
}

func extractMembers(raw json.RawMessage, session model.SessionContext, target model.CollectionTarget) []model.CollectedMember {
	if len(raw) == 0 {
		return nil
	}

	var root any
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil
	}

	seen := make(map[string]model.CollectedMember)
	walk(root, session, target, seen)

	out := make([]model.CollectedMember, 0, len(seen))
	for _, member := range seen {
		out = append(out, member)
	}
	return out
}

func walk(node any, session model.SessionContext, target model.CollectionTarget, seen map[string]model.CollectedMember) {
	switch value := node.(type) {
	case map[string]any:
		if member, ok := maybeMember(value, session, target); ok {
			seen[member.DiscordUserID] = mergeMember(seen[member.DiscordUserID], member)
		}
		for _, child := range value {
			walk(child, session, target, seen)
		}
	case []any:
		for _, child := range value {
			walk(child, session, target, seen)
		}
	}
}

func maybeMember(obj map[string]any, session model.SessionContext, target model.CollectionTarget) (model.CollectedMember, bool) {
	memberObj := map[string]any(nil)
	userObj := map[string]any(nil)

	if value, ok := obj["member"].(map[string]any); ok {
		memberObj = value
		if user, ok := value["user"].(map[string]any); ok {
			userObj = user
		}
	}
	if user, ok := obj["user"].(map[string]any); ok {
		userObj = user
		if memberObj == nil {
			memberObj = obj
		}
	}
	if userObj == nil && hasUserShape(obj) {
		userObj = obj
		if memberObj == nil {
			memberObj = obj
		}
	}
	if userObj == nil {
		return model.CollectedMember{}, false
	}

	userID := stringField(userObj, "id")
	if userID == "" {
		return model.CollectedMember{}, false
	}

	joinedAt := stringField(memberObj, "joined_at")
	if joinedAt == "" {
		joinedAt = stringField(obj, "joined_at")
	}

	presence := firstObject(obj["presence"])
	if presence == nil {
		presence = firstObject(memberObj["presence"])
	}

	tags := firstArray(memberObj["roles"])
	if len(tags) == 0 {
		tags = firstArray(obj["roles"])
	}

	clientStatus := map[string]any(nil)
	if presence != nil {
		clientStatus = firstObject(presence["client_status"])
	}

	userSign := stringField(userObj, "bio")
	if userSign == "" {
		userSign = stringField(memberObj, "bio")
	}

	extra, _ := json.Marshal(obj)
	tagData, _ := json.Marshal(tags)
	statusData, _ := json.Marshal(clientStatus)
	channelID := session.ChannelID
	channelChildID := session.ChannelID
	channelName := ""
	if target.GuildID != "" {
		channelID = target.GuildID
		channelName = target.GuildName
	}
	if target.ChildChannelID != "" {
		channelChildID = target.ChildChannelID
	}

	return model.CollectedMember{
		DiscordUserID:    userID,
		Username:         stringField(userObj, "username"),
		GlobalName:       firstNonEmpty(stringField(userObj, "global_name"), stringField(userObj, "display_name")),
		Avatar:           stringField(userObj, "avatar"),
		JoinedAt:         joinedAt,
		ClientStatusData: emptyJSON(statusData),
		Tags:             emptyJSON(tagData),
		Extra:            emptyJSON(extra),
		ChannelID:        channelID,
		ChannelName:      channelName,
		ChannelChildID:   channelChildID,
		RecTime:          time.Now().Format(time.RFC3339),
		UserSign:         userSign,
	}, true
}

func mergeMember(current, incoming model.CollectedMember) model.CollectedMember {
	if current.DiscordUserID == "" {
		return incoming
	}
	if current.Username == "" {
		current.Username = incoming.Username
	}
	if current.GlobalName == "" {
		current.GlobalName = incoming.GlobalName
	}
	if current.Avatar == "" {
		current.Avatar = incoming.Avatar
	}
	if current.JoinedAt == "" {
		current.JoinedAt = incoming.JoinedAt
	}
	if len(current.ClientStatusData) == 0 {
		current.ClientStatusData = incoming.ClientStatusData
	}
	if len(current.Tags) == 0 {
		current.Tags = incoming.Tags
	}
	if len(current.Extra) == 0 {
		current.Extra = incoming.Extra
	}
	if current.ChannelID == "" {
		current.ChannelID = incoming.ChannelID
	}
	if current.ChannelChildID == "" {
		current.ChannelChildID = incoming.ChannelChildID
	}
	if current.RecTime == "" {
		current.RecTime = incoming.RecTime
	}
	if current.UserSign == "" {
		current.UserSign = incoming.UserSign
	}
	return current
}

func hasUserShape(obj map[string]any) bool {
	return stringField(obj, "id") != "" &&
		(stringField(obj, "username") != "" || stringField(obj, "global_name") != "" || stringField(obj, "display_name") != "")
}

func stringField(obj map[string]any, key string) string {
	if obj == nil {
		return ""
	}
	switch value := obj[key].(type) {
	case string:
		return value
	case json.Number:
		return value.String()
	case float64:
		return formatFloat(value)
	default:
		return ""
	}
}

func firstObject(value any) map[string]any {
	obj, _ := value.(map[string]any)
	return obj
}

func firstArray(value any) []any {
	list, _ := value.([]any)
	return list
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func emptyJSON(data []byte) json.RawMessage {
	if len(data) == 0 || string(data) == "null" || string(data) == "{}" || string(data) == "[]" {
		return nil
	}
	return json.RawMessage(data)
}

func formatFloat(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func parseReadyGuilds(raw json.RawMessage) []model.GatewayGuild {
	var root struct {
		Guilds []struct {
			ID         string `json:"id"`
			Name       string `json:"name"`
			Properties struct {
				RulesChannelID string `json:"rules_channel_id"`
			} `json:"properties"`
		} `json:"guilds"`
	}
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil
	}

	guilds := make([]model.GatewayGuild, 0, len(root.Guilds))
	for _, guild := range root.Guilds {
		if guild.ID == "" {
			continue
		}
		guilds = append(guilds, model.GatewayGuild{
			ID:             guild.ID,
			Name:           guild.Name,
			RulesChannelID: guild.Properties.RulesChannelID,
		})
	}
	return guilds
}

func cloneTimePtr(value time.Time) *time.Time {
	copy := value
	return &copy
}

func cloneGatewayConnection(conn model.GatewayConnection) *model.GatewayConnection {
	copy := conn
	return &copy
}
