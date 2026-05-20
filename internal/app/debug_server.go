package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"discord_manager/internal/model"
)

type debugResponseEnvelope struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

type debugAPIServer struct {
	app        *App
	httpServer *http.Server
}

type debugSendSubscriptionRequest struct {
	GuildID      string                  `json:"guild_id"`
	ChannelID    string                  `json:"channel_id"`
	Theology     int                     `json:"theology,omitempty"`
	IncludeFlags *bool                   `json:"include_flags,omitempty"`
	Ranges       []model.MemberListRange `json:"ranges,omitempty"`
}

type debugSendRawRequest struct {
	Theology    int             `json:"theology,omitempty"`
	MessageType int             `json:"message_type,omitempty"`
	Payload     json.RawMessage `json:"payload,omitempty"`
}

type debugCancelCollectionRequest struct {
	Reason string `json:"reason,omitempty"`
}

type debugSingleGuildRequest struct {
	GuildID string `json:"guild_id"`
}

type debugGuildRequest struct {
	GuildID string `json:"guild_id"`
}

type debugChannelRequest struct {
	ChannelID string `json:"channel_id"`
}

type debugReplaySubscriptionRequest struct {
	Theology int `json:"theology,omitempty"`
}

type debugCDPEvaluateRequest struct {
	Expression string `json:"expression"`
}

type debugCDPNavigateChannelRequest struct {
	GuildID   string `json:"guild_id"`
	ChannelID string `json:"channel_id"`
}

func (a *App) startDebugServer(ctx context.Context) error {
	if a.cfg == nil || !a.cfg.DebugAPIEnabled() {
		return nil
	}

	server := &debugAPIServer{app: a}
	return server.Start(ctx)
}

func (s *debugAPIServer) Start(ctx context.Context) error {
	listener, err := net.Listen("tcp", s.app.cfg.Runtime.DebugAPIListen)
	if err != nil {
		return fmt.Errorf("listen debug API on %s: %w", s.app.cfg.Runtime.DebugAPIListen, err)
	}

	s.httpServer = &http.Server{
		Addr:    s.app.cfg.Runtime.DebugAPIListen,
		Handler: s.routes(),
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := s.httpServer.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.app.logger.Warn("debug_api", "debug API graceful shutdown failed", "error", err.Error())
		}
	}()

	go func() {
		if err := s.httpServer.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.app.logger.Error("debug_api", "debug API stopped unexpectedly", "error", err.Error())
		}
	}()

	s.app.logger.Info("debug_api", "collector debug API started", "listen", s.app.cfg.Runtime.DebugAPIListen, "mutation_enabled", s.app.cfg.Runtime.DebugAPIAllowMutation)
	return nil
}

func (s *debugAPIServer) routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/debug/health", s.handleHealth)
	mux.HandleFunc("/debug/state", s.handleState)
	mux.HandleFunc("/debug/runtime/files", s.handleRuntimeFiles)
	mux.HandleFunc("/debug/collection/current", s.handleCollectionCurrent)
	mux.HandleFunc("/debug/target", s.handleTarget)
	mux.HandleFunc("/debug/channel-probe/history", s.handleProbeHistory)
	mux.HandleFunc("/debug/paging", s.handlePaging)
	mux.HandleFunc("/debug/gateway/connections", s.handleGatewayConnections)
	mux.HandleFunc("/debug/gateway/last-subscription", s.handleGatewayLastSubscription)
	mux.HandleFunc("/debug/events", s.handleEvents)
	mux.HandleFunc("/debug/member-list/recent", s.handleMemberListRecent)
	mux.HandleFunc("/debug/members/summary", s.handleMembersSummary)
	mux.HandleFunc("/debug/members/recent", s.handleMembersRecent)
	mux.HandleFunc("/debug/rest/last-requests", s.handleRESTLastRequests)
	mux.HandleFunc("/debug/cdp/page-context", s.handleCDPPageContext)
	mux.HandleFunc("/debug/cdp/discord-runtime", s.handleCDPDiscordRuntime)

	mux.HandleFunc("/debug/rest/get-guild", s.handleRESTGetGuild)
	mux.HandleFunc("/debug/rest/get-guild-channels", s.handleRESTGetGuildChannels)
	mux.HandleFunc("/debug/rest/get-channel", s.handleRESTGetChannel)
	mux.HandleFunc("/debug/rest/probe-channel", s.handleRESTProbeChannel)
	mux.HandleFunc("/debug/rest/replay-last", s.handleRESTReplayLast)
	mux.HandleFunc("/debug/cdp/navigate-channel", s.handleCDPNavigateChannel)
	mux.HandleFunc("/debug/cdp/evaluate", s.handleCDPEvaluate)
	mux.HandleFunc("/debug/gateway/send-subscription", s.handleGatewaySendSubscription)
	mux.HandleFunc("/debug/gateway/replay-last-subscription", s.handleGatewayReplayLastSubscription)
	mux.HandleFunc("/debug/gateway/send-raw", s.handleGatewaySendRaw)
	mux.HandleFunc("/debug/gateway/drain-events", s.handleGatewayDrainEvents)
	mux.HandleFunc("/debug/collection/reset-state", s.handleCollectionResetState)
	mux.HandleFunc("/debug/collection/start-single-guild", s.handleCollectionStartSingleGuild)
	mux.HandleFunc("/debug/collection/cancel-current", s.handleCollectionCancelCurrent)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := s.authorize(r); err != nil {
			s.writeError(w, http.StatusUnauthorized, err.Error())
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (s *debugAPIServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet) {
		return
	}

	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{
		Code:    200,
		Message: "ok",
		Data: map[string]any{
			"status":                              "ok",
			"collector_state":                     s.app.snapshotCollectorState(),
			"observation_mode":                    s.app.cfg.Runtime.ObservationMode,
			"automatic_collection_running":        s.app.snapshotAutomaticRunning(),
			"automatic_collection_blocked_reason": s.app.automaticCollectionBlockedReason(),
			"listen":                              s.app.cfg.Runtime.DebugAPIListen,
			"mutation_enabled":                    s.app.cfg.Runtime.DebugAPIAllowMutation,
			"time":                                time.Now().Format(time.RFC3339),
		},
	})
}

func (s *debugAPIServer) handleState(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet) {
		return
	}
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{Code: 200, Message: "ok", Data: s.app.SnapshotDebugState()})
}

func (s *debugAPIServer) handleRuntimeFiles(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet) {
		return
	}

	files, err := s.app.SnapshotRuntimeFiles(queryLimit(r, 200, 1000))
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{Code: 200, Message: "ok", Data: files})
}

func (s *debugAPIServer) handleCollectionCurrent(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet) {
		return
	}
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{Code: 200, Message: "ok", Data: s.app.SnapshotCollectionCurrent()})
}

func (s *debugAPIServer) handleTarget(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet) {
		return
	}
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{Code: 200, Message: "ok", Data: s.app.SnapshotTargetState()})
}

func (s *debugAPIServer) handleProbeHistory(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet) {
		return
	}
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{
		Code:    200,
		Message: "ok",
		Data:    s.app.SnapshotProbeHistory(queryLimit(r, 50, 500)),
	})
}

func (s *debugAPIServer) handlePaging(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet) {
		return
	}
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{Code: 200, Message: "ok", Data: s.app.SnapshotPagingState()})
}

func (s *debugAPIServer) handleGatewayConnections(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet) {
		return
	}
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{Code: 200, Message: "ok", Data: s.app.SnapshotGatewayConnections()})
}

func (s *debugAPIServer) handleGatewayLastSubscription(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet) {
		return
	}

	var lastRecord *debugGatewaySendRecord
	sends := s.app.SnapshotGatewaySendHistory(0)
	for i := len(sends) - 1; i >= 0; i-- {
		if strings.Contains(sends[i].Kind, "subscription") {
			record := sends[i]
			lastRecord = &record
			break
		}
	}

	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{
		Code:    200,
		Message: "ok",
		Data: map[string]any{
			"last_subscription_payload": s.app.latestSubscriptionPayload(),
			"last_subscription_ranges":  s.app.snapshotCollectionProgress().LastSubscriptionRanges,
			"last_send":                 lastRecord,
		},
	})
}

func (s *debugAPIServer) handleEvents(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet) {
		return
	}
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{
		Code:    200,
		Message: "ok",
		Data:    s.app.ensureDebugState().gatewayEvents.Snapshot(queryLimit(r, 50, 200)),
	})
}

func (s *debugAPIServer) handleMemberListRecent(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet) {
		return
	}

	guildID := strings.TrimSpace(r.URL.Query().Get("guild_id"))
	items := s.app.SnapshotMemberListDetails(queryLimit(r, 20, 200), guildID)
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{
		Code:    200,
		Message: "ok",
		Data: map[string]any{
			"guild_id": guildID,
			"count":    len(items),
			"items":    items,
		},
	})
}

func (s *debugAPIServer) handleMembersSummary(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet) {
		return
	}
	state := s.app.ensureDebugState()
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{
		Code:    200,
		Message: "ok",
		Data: map[string]any{
			"gateway_diagnostics": s.app.snapshotGatewayDiagnostics(),
			"recent_batch_count":  len(state.memberBatches.Snapshot(0)),
			"recent_batches":      state.memberBatches.Snapshot(20),
			"recent_member_count": len(state.recentMembers.Snapshot(0)),
			"recent_observations": state.memberObservations.Snapshot(20),
		},
	})
}

func (s *debugAPIServer) handleMembersRecent(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet) {
		return
	}
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{
		Code:    200,
		Message: "ok",
		Data:    s.app.SnapshotRecentMembers(queryLimit(r, 50, 200)),
	})
}

func (s *debugAPIServer) handleRESTLastRequests(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet) {
		return
	}
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{
		Code:    200,
		Message: "ok",
		Data:    s.app.SnapshotRESTDebugHistory(queryLimit(r, 50, 200)),
	})
}

func (s *debugAPIServer) handleCDPPageContext(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet) {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	data, err := s.app.SnapshotCDPPageContext(ctx)
	if err != nil {
		s.writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{Code: 200, Message: "ok", Data: data})
}

func (s *debugAPIServer) handleCDPDiscordRuntime(w http.ResponseWriter, r *http.Request) {
	if !s.requireMethod(w, r, http.MethodGet) {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	data, err := s.app.SnapshotDiscordRuntime(ctx)
	if err != nil {
		s.writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{Code: 200, Message: "ok", Data: data})
}

func (s *debugAPIServer) handleRESTGetGuild(w http.ResponseWriter, r *http.Request) {
	if !s.requireMutationAllowed(w, r) {
		return
	}
	var req debugGuildRequest
	if !s.decodeJSONBody(w, r, &req) {
		return
	}

	body, err := s.app.debugGetGuild(r.Context(), req.GuildID)
	if err != nil {
		s.writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{Code: 200, Message: "ok", Data: rawJSONOrString(body)})
}

func (s *debugAPIServer) handleRESTGetGuildChannels(w http.ResponseWriter, r *http.Request) {
	if !s.requireMutationAllowed(w, r) {
		return
	}
	var req debugGuildRequest
	if !s.decodeJSONBody(w, r, &req) {
		return
	}

	body, err := s.app.debugGetGuildChannels(r.Context(), req.GuildID)
	if err != nil {
		s.writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{Code: 200, Message: "ok", Data: rawJSONOrString(body)})
}

func (s *debugAPIServer) handleRESTGetChannel(w http.ResponseWriter, r *http.Request) {
	if !s.requireMutationAllowed(w, r) {
		return
	}
	var req debugChannelRequest
	if !s.decodeJSONBody(w, r, &req) {
		return
	}

	body, err := s.app.debugGetChannel(r.Context(), req.ChannelID)
	if err != nil {
		s.writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{Code: 200, Message: "ok", Data: rawJSONOrString(body)})
}

func (s *debugAPIServer) handleRESTProbeChannel(w http.ResponseWriter, r *http.Request) {
	if !s.requireMutationAllowed(w, r) {
		return
	}
	var req debugChannelRequest
	if !s.decodeJSONBody(w, r, &req) {
		return
	}

	ok, body, err := s.app.debugProbeChannel(r.Context(), req.ChannelID)
	if err != nil {
		s.writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{
		Code:    200,
		Message: "ok",
		Data: map[string]any{
			"ok":   ok,
			"body": rawJSONOrString(body),
		},
	})
}

func (s *debugAPIServer) handleRESTReplayLast(w http.ResponseWriter, r *http.Request) {
	if !s.requireMutationAllowed(w, r) {
		return
	}
	record, result, err := s.app.debugReplayLastREST(r.Context())
	if err != nil {
		s.writeError(w, http.StatusConflict, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{
		Code:    200,
		Message: "ok",
		Data: map[string]any{
			"replayed": record,
			"result":   result,
		},
	})
}

func (s *debugAPIServer) handleCDPEvaluate(w http.ResponseWriter, r *http.Request) {
	if !s.requireMutationAllowed(w, r) {
		return
	}
	var req debugCDPEvaluateRequest
	if !s.decodeJSONBody(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Expression) == "" {
		s.writeError(w, http.StatusBadRequest, "expression is required")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	result, err := s.app.debugEvaluateCDP(ctx, req.Expression)
	if err != nil {
		s.writeError(w, http.StatusBadGateway, err.Error())
		return
	}

	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{
		Code:    200,
		Message: "ok",
		Data: map[string]any{
			"expression": req.Expression,
			"result":     result,
		},
	})
}

func (s *debugAPIServer) handleCDPNavigateChannel(w http.ResponseWriter, r *http.Request) {
	if !s.requireMutationAllowed(w, r) {
		return
	}
	var req debugCDPNavigateChannelRequest
	if !s.decodeJSONBody(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.GuildID) == "" || strings.TrimSpace(req.ChannelID) == "" {
		s.writeError(w, http.StatusBadRequest, "guild_id and channel_id are required")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), cdpNavigationWaitTimeout)
	defer cancel()

	data, err := s.app.debugNavigateCDPChannel(ctx, req.GuildID, req.ChannelID)
	if err != nil {
		s.writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{Code: 200, Message: "ok", Data: data})
}

func (s *debugAPIServer) handleGatewaySendSubscription(w http.ResponseWriter, r *http.Request) {
	if !s.requireMutationAllowed(w, r) {
		return
	}
	var req debugSendSubscriptionRequest
	if !s.decodeJSONBody(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.GuildID) == "" || strings.TrimSpace(req.ChannelID) == "" {
		s.writeError(w, http.StatusBadRequest, "guild_id and channel_id are required")
		return
	}

	ranges := req.Ranges
	if len(ranges) == 0 {
		ranges = buildInitialSubscriptionRanges()
	}
	includeFlags := true
	if req.IncludeFlags != nil {
		includeFlags = *req.IncludeFlags
	}

	payload := buildSubscriptionPayload(req.GuildID, req.ChannelID, ranges, includeFlags)
	theology, err := s.app.sendGatewayMessage(r.Context(), req.Theology, 1, []byte(payload), debugSourceManual, "subscription_manual")
	if err != nil {
		s.writeError(w, http.StatusBadGateway, err.Error())
		return
	}

	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{
		Code:    200,
		Message: "ok",
		Data: map[string]any{
			"theology": theology,
			"payload":  payload,
		},
	})
}

func (s *debugAPIServer) handleGatewayReplayLastSubscription(w http.ResponseWriter, r *http.Request) {
	if !s.requireMutationAllowed(w, r) {
		return
	}
	var req debugReplaySubscriptionRequest
	if r.ContentLength > 0 {
		if !s.decodeJSONBody(w, r, &req) {
			return
		}
	}

	payload := s.app.latestSubscriptionPayload()
	if strings.TrimSpace(payload) == "" {
		s.writeError(w, http.StatusConflict, "no subscription payload recorded")
		return
	}

	theology, err := s.app.sendGatewayMessage(r.Context(), req.Theology, 1, []byte(payload), debugSourceManual, "subscription_replay")
	if err != nil {
		s.writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{
		Code:    200,
		Message: "ok",
		Data: map[string]any{
			"theology": theology,
			"payload":  payload,
		},
	})
}

func (s *debugAPIServer) handleGatewaySendRaw(w http.ResponseWriter, r *http.Request) {
	if !s.requireMutationAllowed(w, r) {
		return
	}
	var req debugSendRawRequest
	if !s.decodeJSONBody(w, r, &req) {
		return
	}
	if len(req.Payload) == 0 {
		s.writeError(w, http.StatusBadRequest, "payload is required")
		return
	}
	messageType := req.MessageType
	if messageType == 0 {
		messageType = 1
	}
	theology, err := s.app.sendGatewayMessage(r.Context(), req.Theology, messageType, req.Payload, debugSourceManual, "raw_manual")
	if err != nil {
		s.writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{
		Code:    200,
		Message: "ok",
		Data: map[string]any{
			"theology": theology,
			"payload":  rawJSONOrString(req.Payload),
		},
	})
}

func (s *debugAPIServer) handleGatewayDrainEvents(w http.ResponseWriter, r *http.Request) {
	if !s.requireMutationAllowed(w, r) {
		return
	}
	events := s.app.DrainGatewayEventHistory(queryLimit(r, 200, 500))
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{
		Code:    200,
		Message: "ok",
		Data: map[string]any{
			"count": len(events),
			"items": events,
		},
	})
}

func (s *debugAPIServer) handleCollectionResetState(w http.ResponseWriter, r *http.Request) {
	if !s.requireMutationAllowed(w, r) {
		return
	}
	autoTask, manualTask := s.app.snapshotTaskStates()
	if autoTask.Running || manualTask.Running {
		s.writeError(w, http.StatusConflict, "cannot reset state while a collection task is running")
		return
	}
	s.app.resetDebugState()
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{Code: 200, Message: "ok", Data: s.app.SnapshotCollectionCurrent()})
}

func (s *debugAPIServer) handleCollectionStartSingleGuild(w http.ResponseWriter, r *http.Request) {
	if !s.requireMutationAllowed(w, r) {
		return
	}
	var req debugSingleGuildRequest
	if !s.decodeJSONBody(w, r, &req) {
		return
	}

	task, err := s.app.startSingleGuildDebugCollection(req.GuildID)
	if err != nil {
		s.writeError(w, http.StatusConflict, err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{Code: 200, Message: "ok", Data: task})
}

func (s *debugAPIServer) handleCollectionCancelCurrent(w http.ResponseWriter, r *http.Request) {
	if !s.requireMutationAllowed(w, r) {
		return
	}
	var req debugCancelCollectionRequest
	if r.ContentLength > 0 {
		if !s.decodeJSONBody(w, r, &req) {
			return
		}
	}

	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = "canceled_by_debug_api"
	}
	task, ok := s.app.cancelCurrentCollection(reason)
	if !ok {
		s.writeError(w, http.StatusConflict, "no collection task is running")
		return
	}
	s.writeJSON(w, http.StatusOK, debugResponseEnvelope{Code: 200, Message: "ok", Data: task})
}

func (s *debugAPIServer) authorize(r *http.Request) error {
	if s.app == nil || s.app.cfg == nil {
		return nil
	}
	token := strings.TrimSpace(s.app.cfg.Runtime.DebugAPIToken)
	if token != "" {
		header := strings.TrimSpace(r.Header.Get("Authorization"))
		if !strings.HasPrefix(strings.ToLower(header), "bearer ") {
			return fmt.Errorf("missing bearer token")
		}
		if strings.TrimSpace(header[len("Bearer "):]) != token {
			return fmt.Errorf("invalid bearer token")
		}
		return nil
	}

	if !remoteIsLoopback(r.RemoteAddr) {
		return fmt.Errorf("debug API requires loopback access when no token is configured")
	}
	return nil
}

func (s *debugAPIServer) requireMutationAllowed(w http.ResponseWriter, r *http.Request) bool {
	if !s.requireMethod(w, r, http.MethodPost) {
		return false
	}
	if s.app == nil || s.app.cfg == nil || !s.app.cfg.Runtime.DebugAPIAllowMutation {
		s.writeError(w, http.StatusForbidden, "debug mutation endpoints are disabled")
		return false
	}
	return true
}

func (s *debugAPIServer) requireMethod(w http.ResponseWriter, r *http.Request, method string) bool {
	if r.Method == method {
		return true
	}
	w.Header().Set("Allow", method)
	s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	return false
}

func (s *debugAPIServer) decodeJSONBody(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		s.writeError(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	return true
}

func (s *debugAPIServer) writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (s *debugAPIServer) writeError(w http.ResponseWriter, status int, message string) {
	s.writeJSON(w, status, debugResponseEnvelope{
		Code:    status,
		Message: message,
	})
}

func queryLimit(r *http.Request, def int, max int) int {
	raw := strings.TrimSpace(r.URL.Query().Get("limit"))
	if raw == "" {
		return def
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return def
	}
	if value > max {
		return max
	}
	return value
}

func remoteIsLoopback(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(strings.TrimSpace(host))
	return ip != nil && ip.IsLoopback()
}
