package gateway

import (
	"bytes"
	"compress/zlib"
	"encoding/json"
	"os"
	"testing"
	"time"

	"discord_manager/internal/logging"
	"discord_manager/internal/model"
)

type staticSessionProvider struct {
	session model.SessionContext
}

func (s staticSessionProvider) Snapshot() model.SessionContext {
	return s.session
}

func TestGatewayDiagnosticsTrackReadyAndMemberUpdates(t *testing.T) {
	logger := newTestLogger(t)
	collector := NewCollector(8, staticSessionProvider{
		session: model.SessionContext{
			ChannelID: "chan-1",
		},
	}, logger)

	collector.Consume(model.ProxyWSEvent{
		Time:     time.Now(),
		Type:     1,
		URL:      "wss://gateway.discord.gg/?encoding=json&v=9",
		Theology: 12,
	})

	readyPayload, _ := json.Marshal(model.GatewayPayload{
		Type: "READY",
		Data: json.RawMessage(`{"session_id":"abc","guilds":[{"id":"guild-1","name":"Guild One","properties":{"rules_channel_id":"rules-1"}}]}`),
	})
	collector.Consume(model.ProxyWSEvent{
		Time:     time.Now(),
		Type:     3,
		URL:      "wss://gateway.discord.gg/?encoding=json&v=9",
		Body:     readyPayload,
		Theology: 12,
	})

	memberPayload, _ := json.Marshal(model.GatewayPayload{
		Type: "GUILD_MEMBER_LIST_UPDATE",
		Data: json.RawMessage(`{"guild_id":"guild-1","online_count":3260,"ops":[{"range":[0,99],"items":[{"member":{"user":{"id":"42","username":"alice"}}}]}]}`),
	})
	collector.Consume(model.ProxyWSEvent{
		Time: time.Now(),
		Type: 3,
		URL:  "wss://gateway.discord.gg/?encoding=json&v=9",
		Body: memberPayload,
	})

	diag := collector.Diagnostics()
	if diag.TotalEvents != 3 {
		t.Fatalf("expected 3 total events, got %d", diag.TotalEvents)
	}
	if diag.ConnectionOKCount != 1 {
		t.Fatalf("expected 1 connection event, got %d", diag.ConnectionOKCount)
	}
	if diag.ServerSendCount != 2 {
		t.Fatalf("expected 2 server_send events, got %d", diag.ServerSendCount)
	}
	if diag.ParsedPayloadCount != 2 {
		t.Fatalf("expected 2 parsed payloads, got %d", diag.ParsedPayloadCount)
	}
	if diag.RelevantPayloadCount != 2 {
		t.Fatalf("expected 2 relevant payloads, got %d", diag.RelevantPayloadCount)
	}
	if diag.LastReadyAt == nil {
		t.Fatal("expected last ready timestamp to be recorded")
	}
	if diag.LastMemberListUpdateAt == nil {
		t.Fatal("expected last member list update timestamp to be recorded")
	}
	if diag.LastMemberBatchAt == nil || diag.LastMemberBatchCount != 1 || diag.TotalMembersEmitted != 1 {
		t.Fatalf("unexpected member diagnostics: %+v", diag)
	}
	if diag.LastMemberListGuildID != "guild-1" || diag.LastMemberListOnlineCount != 3260 {
		t.Fatalf("unexpected member-list guild summary: %+v", diag)
	}
	if diag.LastMemberListRangeStart != 0 || diag.LastMemberListRangeEnd != 99 {
		t.Fatalf("unexpected member-list range summary: %+v", diag)
	}
	if diag.LastMemberListOpsCount != 1 || diag.LastMemberListItemCount != 1 || diag.LastMemberListExtractedCount != 1 {
		t.Fatalf("unexpected member-list extraction summary: %+v", diag)
	}
	if diag.GuildCatalogCount != 1 {
		t.Fatalf("expected guild catalog count 1, got %d", diag.GuildCatalogCount)
	}
	conn, ok := collector.ActiveConnection()
	if !ok || conn.Theology != 12 {
		t.Fatalf("expected active connection theology 12, got %+v ok=%v", conn, ok)
	}
	guilds := collector.Guilds()
	if len(guilds) != 1 || guilds[0].ID != "guild-1" || guilds[0].RulesChannelID != "rules-1" {
		t.Fatalf("unexpected guild catalog: %+v", guilds)
	}

	<-collector.Events()
	<-collector.Events()
	memberEvent := <-collector.Events()
	if memberEvent.MemberList == nil {
		t.Fatal("expected member-list summary on gateway event")
	}
	if memberEvent.MemberList.OnlineCount != 3260 || memberEvent.MemberList.RangeStart != 0 || memberEvent.MemberList.ExtractedMembers != 1 {
		t.Fatalf("unexpected member-list event summary: %+v", memberEvent.MemberList)
	}
	if len(memberEvent.MemberList.Ranges) != 1 || memberEvent.MemberList.Ranges[0].ItemsCount != 1 {
		t.Fatalf("unexpected member-list ranges: %+v", memberEvent.MemberList.Ranges)
	}
}

func TestGatewayCollectorDecodesZlibStreamFrames(t *testing.T) {
	logger := newTestLogger(t)
	collector := NewCollector(8, staticSessionProvider{
		session: model.SessionContext{
			ChannelID: "chan-zlib",
		},
	}, logger)

	frames := buildZlibFrames(t,
		`{"op":10,"s":null,"t":null,"d":{"heartbeat_interval":41250}}`,
		`{"op":0,"s":1,"t":"READY","d":{"users":[{"id":"42","username":"alice"}]}}`,
	)

	collector.Consume(model.ProxyWSEvent{
		Time:     time.Now(),
		Type:     1,
		URL:      "wss://gateway.discord.gg/?encoding=json&v=9&compress=zlib-stream",
		Theology: 34,
	})
	collector.Consume(model.ProxyWSEvent{
		Time:        time.Now(),
		Type:        3,
		URL:         "wss://gateway.discord.gg/?encoding=json&v=9&compress=zlib-stream",
		MessageType: 2,
		Body:        frames[0],
		PID:         100,
		ClientIP:    "127.0.0.1",
	})
	collector.Consume(model.ProxyWSEvent{
		Time:        time.Now(),
		Type:        3,
		URL:         "wss://gateway.discord.gg/?encoding=json&v=9&compress=zlib-stream",
		MessageType: 2,
		Body:        frames[1],
		PID:         100,
		ClientIP:    "127.0.0.1",
	})

	first := <-collector.Events()
	second := <-collector.Events()
	third := <-collector.Events()

	if first.Stage != "connection_ok" {
		t.Fatalf("unexpected first event stage: %q", first.Stage)
	}
	if second.Payload.Op != 10 || second.Compression != "zlib-stream" || second.DecodedBytes == 0 {
		t.Fatalf("expected HELLO payload to be decoded, got %+v", second)
	}
	if third.Payload.Type != "READY" || third.Payload.Sequence != 1 {
		t.Fatalf("expected READY payload from second frame, got %+v", third.Payload)
	}

	diag := collector.Diagnostics()
	if diag.DecodedPayloadCount != 2 {
		t.Fatalf("expected 2 decoded payloads, got %d", diag.DecodedPayloadCount)
	}
	if diag.ParsedPayloadCount != 2 {
		t.Fatalf("expected 2 parsed payloads, got %d", diag.ParsedPayloadCount)
	}
	if diag.ParseErrorCount != 0 || diag.DecodeErrorCount != 0 {
		t.Fatalf("expected no decode/parse errors, got %+v", diag)
	}
	if diag.RelevantPayloadCount != 1 {
		t.Fatalf("expected 1 relevant payload, got %d", diag.RelevantPayloadCount)
	}
	if diag.TotalMembersEmitted != 0 {
		t.Fatalf("expected READY payload not to emit members, got %d", diag.TotalMembersEmitted)
	}
	if diag.ActiveTheology != 34 {
		t.Fatalf("expected active theology 34, got %d", diag.ActiveTheology)
	}
}

func TestGatewaySessionStateTracksRecoveryLifecycle(t *testing.T) {
	logger := newTestLogger(t)
	collector := NewCollector(4, staticSessionProvider{}, logger)

	startedAt := time.Now()
	collector.Consume(model.ProxyWSEvent{
		Time:     startedAt,
		Type:     1,
		URL:      "wss://gateway.discord.gg/?encoding=json&v=9",
		Theology: 99,
		PID:      42,
		ClientIP: "127.0.0.1:12345",
	})

	state := collector.SessionState()
	if state.Status != model.GatewaySessionStatusConnecting {
		t.Fatalf("expected connecting state after connection_ok, got %+v", state)
	}

	readyPayload, _ := json.Marshal(model.GatewayPayload{
		Type: "READY",
		Data: json.RawMessage(`{"guilds":[{"id":"guild-1","name":"Guild One","properties":{"rules_channel_id":"rules-1"}}]}`),
	})
	collector.Consume(model.ProxyWSEvent{
		Time:     startedAt.Add(time.Second),
		Type:     3,
		URL:      "wss://gateway.discord.gg/?encoding=json&v=9",
		Body:     readyPayload,
		Theology: 99,
	})

	state = collector.SessionState()
	if state.Status != model.GatewaySessionStatusReady || state.LastReadyAt == nil {
		t.Fatalf("expected ready state after READY event, got %+v", state)
	}

	collector.Consume(model.ProxyWSEvent{
		Time:     startedAt.Add(2 * time.Second),
		Type:     4,
		URL:      "wss://gateway.discord.gg/?encoding=json&v=9",
		Theology: 99,
	})

	state = collector.SessionState()
	if state.Status != model.GatewaySessionStatusRecovering || state.LastDisconnectAt == nil {
		t.Fatalf("expected recovering state after disconnect, got %+v", state)
	}

	collector.Consume(model.ProxyWSEvent{
		Time:     startedAt.Add(3 * time.Second),
		Type:     1,
		URL:      "wss://gateway.discord.gg/?encoding=json&v=9",
		Theology: 100,
		PID:      43,
		ClientIP: "127.0.0.1:12346",
	})

	state = collector.SessionState()
	if state.Status != model.GatewaySessionStatusConnecting || state.ReconnectCount != 1 || state.LastReconnectAt == nil {
		t.Fatalf("expected reconnect to be tracked, got %+v", state)
	}
}

func TestGatewayDiagnosticsTrackParseErrors(t *testing.T) {
	logger := newTestLogger(t)
	collector := NewCollector(4, staticSessionProvider{}, logger)

	collector.Consume(model.ProxyWSEvent{
		Time: time.Now(),
		Type: 3,
		URL:  "wss://gateway.discord.gg/?encoding=json&v=9",
		Body: []byte(`{not-json`),
	})

	diag := collector.Diagnostics()
	if diag.ParseErrorCount != 1 {
		t.Fatalf("expected parse error count 1, got %d", diag.ParseErrorCount)
	}
	if diag.LastParseError == "" {
		t.Fatal("expected last parse error to be recorded")
	}
}

func TestExtractMembersFromMemberListIgnoresMaintenanceOps(t *testing.T) {
	summary, members, ok := ExtractMembersFromMemberList(
		json.RawMessage(`{"guild_id":"guild-1","online_count":3260,"ops":[{"range":[-1,-1],"items":[{"member":{"user":{"id":"41","username":"ghost"}}}]},{"range":[0,99],"items":[{"member":{"user":{"id":"42","username":"alice"}}}]}]}`),
		time.Unix(1700000000, 0),
		model.SessionContext{ChannelID: "chan-1"},
		model.CollectionTarget{GuildID: "guild-1", GuildName: "Guild One", ChildChannelID: "child-1"},
	)
	if !ok {
		t.Fatal("expected member-list payload to parse")
	}
	if summary.ValidRangeCount != 1 || summary.MaintenanceOps != 1 {
		t.Fatalf("unexpected summary counters: %+v", summary)
	}
	if summary.RangeStart != 0 || summary.RangeEnd != 99 || len(summary.Ranges) != 1 {
		t.Fatalf("unexpected summary ranges: %+v", summary)
	}
	if len(members) != 1 || members[0].DiscordUserID != "42" {
		t.Fatalf("unexpected members: %+v", members)
	}
}

func TestExtractMembersFromMemberListIgnoresInvalidateRangesWithoutItems(t *testing.T) {
	summary, members, ok := ExtractMembersFromMemberList(
		json.RawMessage(`{"guild_id":"guild-1","online_count":3260,"ops":[{"op":"INVALIDATE","range":[100,199]},{"op":"SYNC","range":[0,99],"items":[{"member":{"user":{"id":"42","username":"alice"}}}]}]}`),
		time.Unix(1700000000, 0),
		model.SessionContext{ChannelID: "chan-1"},
		model.CollectionTarget{GuildID: "guild-1", GuildName: "Guild One", ChildChannelID: "child-1"},
	)
	if !ok {
		t.Fatal("expected member-list payload to parse")
	}
	if summary.ValidRangeCount != 1 || summary.MaintenanceOps != 1 {
		t.Fatalf("unexpected summary counters: %+v", summary)
	}
	if summary.RangeStart != 0 || summary.RangeEnd != 99 || len(summary.Ranges) != 1 {
		t.Fatalf("unexpected summary ranges: %+v", summary)
	}
	if len(members) != 1 || members[0].DiscordUserID != "42" {
		t.Fatalf("unexpected members: %+v", members)
	}
}

func TestExtractMembersFromMemberListAcceptsEmptySyncRanges(t *testing.T) {
	summary, members, ok := ExtractMembersFromMemberList(
		json.RawMessage(`{"guild_id":"guild-1","online_count":3260,"ops":[{"op":"SYNC","range":[100,199]}]}`),
		time.Unix(1700000000, 0),
		model.SessionContext{ChannelID: "chan-1"},
		model.CollectionTarget{GuildID: "guild-1", GuildName: "Guild One", ChildChannelID: "child-1"},
	)
	if !ok {
		t.Fatal("expected empty SYNC payload to parse")
	}
	if summary.ValidRangeCount != 1 || summary.MaintenanceOps != 0 {
		t.Fatalf("unexpected summary counters: %+v", summary)
	}
	if summary.RangeStart != 100 || summary.RangeEnd != 199 || len(summary.Ranges) != 1 {
		t.Fatalf("unexpected summary ranges: %+v", summary)
	}
	if summary.Ranges[0].ItemsCount != 0 || summary.Ranges[0].ExtractedMembers != 0 {
		t.Fatalf("unexpected empty SYNC range summary: %+v", summary.Ranges[0])
	}
	if len(members) != 0 {
		t.Fatalf("expected no extracted members for empty SYNC range, got %+v", members)
	}
}

func newTestLogger(t *testing.T) *logging.Logger {
	t.Helper()

	dir, err := os.MkdirTemp("", "discord-manager-gateway-test-logs-*")
	if err != nil {
		t.Fatalf("create temp log dir: %v", err)
	}

	logger, err := logging.New(dir, false)
	if err != nil {
		t.Fatalf("create test logger: %v", err)
	}
	t.Cleanup(func() {
		_ = logger.Close()
		_ = os.RemoveAll(dir)
	})
	return logger
}

func buildZlibFrames(t *testing.T, payloads ...string) [][]byte {
	t.Helper()

	var buffer bytes.Buffer
	writer := zlib.NewWriter(&buffer)
	frames := make([][]byte, 0, len(payloads))
	lastLen := 0

	for _, payload := range payloads {
		if _, err := writer.Write([]byte(payload)); err != nil {
			t.Fatalf("write zlib payload: %v", err)
		}
		if err := writer.Flush(); err != nil {
			t.Fatalf("flush zlib payload: %v", err)
		}

		current := buffer.Bytes()
		frames = append(frames, append([]byte(nil), current[lastLen:]...))
		lastLen = len(current)
	}

	return frames
}
