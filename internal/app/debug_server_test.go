package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"discord_manager/internal/cdp"
	"discord_manager/internal/logging"
	"discord_manager/internal/model"
	"discord_manager/internal/session"
)

func TestDebugAPIRequiresLoopbackWhenTokenIsEmpty(t *testing.T) {
	server := newDebugAPITestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/debug/health", nil)
	req.RemoteAddr = "192.0.2.1:12345"
	rec := httptest.NewRecorder()
	server.routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected unauthorized for non-loopback request, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/debug/health", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	rec = httptest.NewRecorder()
	server.routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected loopback request to succeed, got %d", rec.Code)
	}
}

func TestDebugAPIHonorsBearerTokenWhenConfigured(t *testing.T) {
	server := newDebugAPITestServer(t)
	server.app.cfg.Runtime.DebugAPIToken = "secret-token"

	req := httptest.NewRequest(http.MethodGet, "/debug/health", nil)
	req.RemoteAddr = "192.0.2.1:12345"
	rec := httptest.NewRecorder()
	server.routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected unauthorized without bearer token, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/debug/health", nil)
	req.RemoteAddr = "192.0.2.1:12345"
	req.Header.Set("Authorization", "Bearer secret-token")
	rec = httptest.NewRecorder()
	server.routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected bearer token request to succeed, got %d", rec.Code)
	}
}

func TestDebugAPIMutationEndpointsAreGated(t *testing.T) {
	server := newDebugAPITestServer(t)
	server.app.cfg.Runtime.DebugAPIAllowMutation = false

	req := httptest.NewRequest(http.MethodPost, "/debug/collection/reset-state", strings.NewReader(`{}`))
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	server.routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected forbidden when mutation is disabled, got %d", rec.Code)
	}
}

func TestDebugStateExposesObservationModeAndBlockedReason(t *testing.T) {
	server := newDebugAPITestServer(t)
	server.app.cfg.Runtime.ObservationMode = true
	server.app.noteAutomaticCollectionBlocked("observation_mode")
	server.app.updateCollectionProgress(func(progress *model.CollectionProgress) {
		progress.ObservationMode = true
		progress.RunStatus = "observation"
		progress.UpdatedAt = time.Now()
	})

	req := httptest.NewRequest(http.MethodGet, "/debug/state", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	server.routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected state request to succeed, got %d", rec.Code)
	}

	var payload struct {
		Code int `json:"code"`
		Data struct {
			ObservationMode                  bool   `json:"observation_mode"`
			AutomaticCollectionRunning       bool   `json:"automatic_collection_running"`
			AutomaticCollectionBlockedReason string `json:"automatic_collection_blocked_reason"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if !payload.Data.ObservationMode {
		t.Fatal("expected observation_mode to be true in debug state")
	}
	if payload.Data.AutomaticCollectionRunning {
		t.Fatal("expected automatic_collection_running to be false")
	}
	if payload.Data.AutomaticCollectionBlockedReason != "observation_mode" {
		t.Fatalf("expected blocked reason observation_mode, got %q", payload.Data.AutomaticCollectionBlockedReason)
	}
}

func TestDebugMemberListRecentExposesGroupsAndOps(t *testing.T) {
	server := newDebugAPITestServer(t)

	raw := json.RawMessage(`{
		"guild_id":"guild-1",
		"id":"everyone",
		"online_count":1234,
		"member_count":5678,
		"groups":[
			{"id":"role-1","count":2},
			{"id":"online","count":1200}
		],
		"ops":[
			{
				"op":"SYNC",
				"range":[0,99],
				"items":[
					{"group":{"id":"role-1"}},
					{"member":{"user":{"id":"user-1"}}},
					{"member":{"user":{"id":"user-2"}}}
				]
			},
			{
				"op":"UPDATE",
				"index":25,
				"item":{"member":{"user":{"id":"user-3"}}}
			},
			{
				"op":"INVALIDATE",
				"range":[100,199]
			}
		]
	}`)
	server.app.recordGatewayEvent(model.GatewayEvent{
		Time:      time.Date(2026, 4, 6, 18, 0, 0, 0, time.UTC),
		Stage:     "server_send",
		Direction: "server_to_client",
		Payload: model.GatewayPayload{
			Type:     "GUILD_MEMBER_LIST_UPDATE",
			Sequence: 42,
			Data:     raw,
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/debug/member-list/recent?guild_id=guild-1", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	server.routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected member list request to succeed, got %d", rec.Code)
	}

	var payload struct {
		Code int `json:"code"`
		Data struct {
			GuildID string `json:"guild_id"`
			Count   int    `json:"count"`
			Items   []struct {
				ListID           string `json:"list_id"`
				GroupCount       int    `json:"group_count"`
				GroupsTotalCount int    `json:"groups_total_count"`
				Ops              []struct {
					Op              string   `json:"op"`
					Range           []int    `json:"range"`
					Index           *int     `json:"index"`
					ItemCount       int      `json:"item_count"`
					MemberItemCount int      `json:"member_item_count"`
					GroupItemCount  int      `json:"group_item_count"`
					MemberIDsSample []string `json:"member_ids_sample"`
					GroupIDsSample  []string `json:"group_ids_sample"`
				} `json:"ops"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if payload.Data.GuildID != "guild-1" {
		t.Fatalf("expected guild_id guild-1, got %q", payload.Data.GuildID)
	}
	if payload.Data.Count != 1 || len(payload.Data.Items) != 1 {
		t.Fatalf("expected one member list detail record, got count=%d items=%d", payload.Data.Count, len(payload.Data.Items))
	}

	item := payload.Data.Items[0]
	if item.ListID != "everyone" {
		t.Fatalf("expected list_id everyone, got %q", item.ListID)
	}
	if item.GroupCount != 2 || item.GroupsTotalCount != 1202 {
		t.Fatalf("expected group_count=2 groups_total_count=1202, got %d and %d", item.GroupCount, item.GroupsTotalCount)
	}
	if len(item.Ops) != 3 {
		t.Fatalf("expected 3 ops, got %d", len(item.Ops))
	}
	if item.Ops[0].Op != "SYNC" || item.Ops[0].ItemCount != 3 || item.Ops[0].GroupItemCount != 1 || item.Ops[0].MemberItemCount != 2 {
		t.Fatalf("unexpected SYNC detail: %+v", item.Ops[0])
	}
	if len(item.Ops[0].Range) != 2 || item.Ops[0].Range[0] != 0 || item.Ops[0].Range[1] != 99 {
		t.Fatalf("unexpected SYNC range: %+v", item.Ops[0].Range)
	}
	if len(item.Ops[0].MemberIDsSample) != 2 || item.Ops[0].MemberIDsSample[0] != "user-1" {
		t.Fatalf("unexpected member sample: %+v", item.Ops[0].MemberIDsSample)
	}
	if len(item.Ops[0].GroupIDsSample) != 1 || item.Ops[0].GroupIDsSample[0] != "role-1" {
		t.Fatalf("unexpected group sample: %+v", item.Ops[0].GroupIDsSample)
	}
	if item.Ops[1].Op != "UPDATE" || item.Ops[1].Index == nil || *item.Ops[1].Index != 25 {
		t.Fatalf("unexpected UPDATE detail: %+v", item.Ops[1])
	}
	if item.Ops[2].Op != "INVALIDATE" || len(item.Ops[2].Range) != 2 || item.Ops[2].Range[0] != 100 || item.Ops[2].Range[1] != 199 {
		t.Fatalf("unexpected INVALIDATE detail: %+v", item.Ops[2])
	}
}

func TestDebugCDPPageContextExposesTabAndPageState(t *testing.T) {
	server := newDebugAPITestServer(t)
	server.app.cdpClient = &stubCDPClient{
		tab: cdp.Tab{
			ID:                   "tab-1",
			Type:                 "page",
			Title:                "Discord",
			URL:                  "https://discord.com/channels/guild-1/channel-2",
			WebSocketDebuggerURL: "ws://127.0.0.1:33001/devtools/page/tab-1",
		},
		pageContext: cdp.PageContext{
			Href:            "https://discord.com/channels/guild-1/channel-2",
			Pathname:        "/channels/guild-1/channel-2",
			Referrer:        "https://discord.com/app",
			Title:           "rules",
			VisibilityState: "visible",
			HasFocus:        true,
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/debug/cdp/page-context", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	server.routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected page-context request to succeed, got %d", rec.Code)
	}

	var payload struct {
		Code int `json:"code"`
		Data struct {
			Connected bool `json:"connected"`
			Tab       struct {
				ID string `json:"id"`
			} `json:"tab"`
			PageContext struct {
				Pathname        string `json:"pathname"`
				Title           string `json:"title"`
				VisibilityState string `json:"visibility_state"`
				HasFocus        bool   `json:"has_focus"`
			} `json:"page_context"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if !payload.Data.Connected {
		t.Fatal("expected connected page-context snapshot")
	}
	if payload.Data.Tab.ID != "tab-1" {
		t.Fatalf("expected tab id tab-1, got %q", payload.Data.Tab.ID)
	}
	if payload.Data.PageContext.Pathname != "/channels/guild-1/channel-2" {
		t.Fatalf("unexpected pathname: %q", payload.Data.PageContext.Pathname)
	}
	if payload.Data.PageContext.Title != "rules" || payload.Data.PageContext.VisibilityState != "visible" || !payload.Data.PageContext.HasFocus {
		t.Fatalf("unexpected page context: %+v", payload.Data.PageContext)
	}
}

func TestDebugCDPNavigateChannelNavigatesAndReturnsUpdatedContext(t *testing.T) {
	server := newDebugAPITestServer(t)
	server.app.cfg.Runtime.DebugAPIAllowMutation = true
	server.app.sessionMgr = session.NewManager(server.app.cfg.Discord, server.app.logger)
	server.app.cdpClient = &stubCDPClient{
		tab: cdp.Tab{
			ID:                   "tab-1",
			Type:                 "page",
			URL:                  "https://discord.com/channels/@me",
			WebSocketDebuggerURL: "ws://127.0.0.1:33001/devtools/page/tab-1",
		},
		pageContextSequence: []cdp.PageContext{
			{Href: "https://discord.com/channels/@me", Pathname: "/channels/@me"},
			{Href: "https://discord.com/channels/@me", Pathname: "/channels/@me"},
			{Href: "https://discord.com/channels/guild-1/channel-2", Pathname: "/channels/guild-1/channel-2"},
		},
	}

	req := httptest.NewRequest(http.MethodPost, "/debug/cdp/navigate-channel", strings.NewReader(`{"guild_id":"guild-1","channel_id":"channel-2"}`))
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	server.routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected navigate-channel request to succeed, got %d", rec.Code)
	}

	var payload struct {
		Code int `json:"code"`
		Data struct {
			TargetURL   string `json:"target_url"`
			PageContext struct {
				Pathname string `json:"pathname"`
			} `json:"page_context"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	stub, ok := server.app.cdpClient.(*stubCDPClient)
	if !ok {
		t.Fatal("expected stub CDP client")
	}
	if stub.navigatedURL != "https://discord.com/channels/guild-1/channel-2" {
		t.Fatalf("unexpected navigated URL: %q", stub.navigatedURL)
	}
	if payload.Data.TargetURL != stub.navigatedURL {
		t.Fatalf("unexpected response target URL: %q", payload.Data.TargetURL)
	}
	if payload.Data.PageContext.Pathname != "/channels/guild-1/channel-2" {
		t.Fatalf("unexpected response pathname: %q", payload.Data.PageContext.Pathname)
	}
}

func TestDebugCDPDiscordRuntimeExposesTargetMatch(t *testing.T) {
	server := newDebugAPITestServer(t)
	server.app.collectionState = model.CollectionProgress{
		CurrentGuildID:   "guild-1",
		CurrentGuildName: "Guild One",
		CurrentChildID:   "channel-2",
		CurrentChildName: "rules",
	}
	server.app.cdpClient = &stubCDPClient{
		tab: cdp.Tab{
			ID:                   "tab-1",
			Type:                 "page",
			Title:                "Discord",
			URL:                  "https://discord.com/channels/guild-1/channel-2",
			WebSocketDebuggerURL: "ws://127.0.0.1:33001/devtools/page/tab-1",
		},
		runtimeSnapshot: cdp.DiscordRuntimeSnapshot{
			Href:              "https://discord.com/channels/guild-1/channel-2",
			Pathname:          "/channels/guild-1/channel-2",
			RouteGuildID:      "guild-1",
			RouteChannelID:    "channel-2",
			IsGuildRoute:      true,
			WebpackAvailable:  true,
			StoreCount:        3,
			StoreNames:        []string{"ChannelStore", "GuildStore", "SelectedChannelStore"},
			SelectedGuildID:   "guild-1",
			SelectedChannelID: "channel-2",
			SelectedGuildCandidates: []cdp.DiscordRuntimeCandidate{
				{Store: "SelectedChannelStore", Method: "getGuildId", Value: "guild-1"},
			},
			SelectedChannelCandidates: []cdp.DiscordRuntimeCandidate{
				{Store: "SelectedChannelStore", Method: "getChannelId", Value: "channel-2"},
			},
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/debug/cdp/discord-runtime", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	server.routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected discord-runtime request to succeed, got %d", rec.Code)
	}

	var payload struct {
		Code int `json:"code"`
		Data struct {
			Connected bool `json:"connected"`
			Runtime   struct {
				SelectedGuildID   string `json:"selected_guild_id"`
				SelectedChannelID string `json:"selected_channel_id"`
			} `json:"runtime"`
			MatchesCollectionTarget struct {
				GuildMatched   bool `json:"guild_matched"`
				ChannelMatched bool `json:"channel_matched"`
				OverallMatched bool `json:"overall_matched"`
			} `json:"matches_collection_target"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if !payload.Data.Connected {
		t.Fatal("expected connected runtime snapshot")
	}
	if payload.Data.Runtime.SelectedGuildID != "guild-1" || payload.Data.Runtime.SelectedChannelID != "channel-2" {
		t.Fatalf("unexpected selected ids: %+v", payload.Data.Runtime)
	}
	if !payload.Data.MatchesCollectionTarget.GuildMatched || !payload.Data.MatchesCollectionTarget.ChannelMatched || !payload.Data.MatchesCollectionTarget.OverallMatched {
		t.Fatalf("expected full collection target match, got %+v", payload.Data.MatchesCollectionTarget)
	}
}

func TestDebugCDPEvaluateReturnsEvaluatorResult(t *testing.T) {
	server := newDebugAPITestServer(t)
	server.app.cfg.Runtime.DebugAPIAllowMutation = true
	server.app.cdpClient = &stubCDPClient{
		tab: cdp.Tab{
			ID:                   "tab-1",
			Type:                 "page",
			Title:                "Discord",
			URL:                  "https://discord.com/app",
			WebSocketDebuggerURL: "ws://127.0.0.1:33001/devtools/page/tab-1",
		},
		evaluateValue: map[string]any{
			"selectedChannelId": "channel-2",
			"visible":           true,
		},
	}

	req := httptest.NewRequest(http.MethodPost, "/debug/cdp/evaluate", strings.NewReader(`{"expression":"(() => ({selectedChannelId: 'channel-2', visible: true}))()"}`))
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	server.routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected cdp evaluate request to succeed, got %d", rec.Code)
	}

	var payload struct {
		Code int `json:"code"`
		Data struct {
			Expression string `json:"expression"`
			Result     struct {
				SelectedChannelID string `json:"selectedChannelId"`
				Visible           bool   `json:"visible"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if payload.Data.Expression == "" {
		t.Fatal("expected expression to be echoed back")
	}
	if payload.Data.Result.SelectedChannelID != "channel-2" || !payload.Data.Result.Visible {
		t.Fatalf("unexpected evaluate result: %+v", payload.Data.Result)
	}
}

func newDebugAPITestServer(t *testing.T) *debugAPIServer {
	t.Helper()

	root := t.TempDir()
	logger, err := logging.New(filepath.Join(root, "logs"), true)
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}
	t.Cleanup(func() {
		_ = logger.Close()
	})

	cfg := &model.Config{BaseDir: root}
	cfg.ApplyDefaults()
	cfg.Runtime.DebugAPIListen = "127.0.0.1:19090"

	app := &App{
		cfg:        cfg,
		logger:     logger,
		debugState: newCollectorDebugState(),
	}

	return &debugAPIServer{app: app}
}

type stubCDPClient struct {
	tab                 cdp.Tab
	pageContext         cdp.PageContext
	pageContextSequence []cdp.PageContext
	pageContextCalls    int
	runtimeSnapshot     cdp.DiscordRuntimeSnapshot
	evaluateValue       any
	pageContextErr      error
	runtimeErr          error
	evaluateErr         error
	bringToFrontErr     error
	reloadErr           error
	navigateErr         error
	bringToFrontCalls   int
	reloadCalls         int
	navigatedURL        string
}

func (s *stubCDPClient) Connect(ctx context.Context, debugPort int, targetHint string) error {
	return nil
}

func (s *stubCDPClient) Close() error {
	return nil
}

func (s *stubCDPClient) CurrentTab() cdp.Tab {
	return s.tab
}

func (s *stubCDPClient) GetCookies(ctx context.Context) (map[string]string, error) {
	return nil, nil
}

func (s *stubCDPClient) GetLocalStorage(ctx context.Context) (map[string]string, error) {
	return nil, nil
}

func (s *stubCDPClient) GetPageContext(ctx context.Context) (cdp.PageContext, error) {
	if s.pageContextErr != nil {
		return cdp.PageContext{}, s.pageContextErr
	}
	if len(s.pageContextSequence) > 0 {
		index := s.pageContextCalls
		if index >= len(s.pageContextSequence) {
			index = len(s.pageContextSequence) - 1
		}
		s.pageContextCalls++
		return s.pageContextSequence[index], nil
	}
	return s.pageContext, nil
}

func (s *stubCDPClient) GetDiscordSessionSecrets(ctx context.Context) (string, string, error) {
	return "", "", nil
}

func (s *stubCDPClient) GetDiscordRuntimeSnapshot(ctx context.Context) (cdp.DiscordRuntimeSnapshot, error) {
	if s.runtimeErr != nil {
		return cdp.DiscordRuntimeSnapshot{}, s.runtimeErr
	}
	return s.runtimeSnapshot, nil
}

func (s *stubCDPClient) EvaluateValue(ctx context.Context, expression string) (any, error) {
	if s.evaluateErr != nil {
		return nil, s.evaluateErr
	}
	return s.evaluateValue, nil
}

func (s *stubCDPClient) BringToFront(ctx context.Context) error {
	if s.bringToFrontErr != nil {
		return s.bringToFrontErr
	}
	s.bringToFrontCalls++
	return nil
}

func (s *stubCDPClient) Reload(ctx context.Context, ignoreCache bool) error {
	if s.reloadErr != nil {
		return s.reloadErr
	}
	s.reloadCalls++
	return nil
}

func (s *stubCDPClient) Navigate(ctx context.Context, targetURL string) error {
	if s.navigateErr != nil {
		return s.navigateErr
	}
	s.navigatedURL = targetURL
	return nil
}
