package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"discord_manager/internal/backend"
	"discord_manager/internal/browser"
	"discord_manager/internal/cdp"
	"discord_manager/internal/cert"
	"discord_manager/internal/collector"
	"discord_manager/internal/discord/gateway"
	"discord_manager/internal/discord/rest"
	"discord_manager/internal/logging"
	"discord_manager/internal/model"
	"discord_manager/internal/proxy"
	"discord_manager/internal/session"
	"discord_manager/internal/userpool"
)

type App struct {
	cfg    *model.Config
	logger *logging.Logger

	certSvc         *cert.Service
	proxySvc        *proxy.Service
	browserMgr      *browser.Manager
	cdpClient       discordCDPClient
	sessionMgr      *session.Manager
	restClient      discordRESTClient
	gateway         *gateway.Collector
	collectorEngine *collector.Engine
	backendClient   *backend.Client
	userPoolClient  *userpool.Client

	backendMu          sync.RWMutex
	backendSession     *model.BackendSession
	runtimeMu          sync.Mutex
	targetCacheMu      sync.RWMutex
	targetCache        map[string]targetCacheEntry
	runtimeEventMu     sync.RWMutex
	runtimeEventNextID int
	runtimeEventSubs   map[int]func(RuntimeChange)
	runSummaryMu       sync.RWMutex
	runSummary         model.CollectionRunSummary
	uploadQueueMu      sync.RWMutex
	uploadStatus       model.UploadQueueStatus

	collectionEvents chan model.GatewayEvent
	collectionMu     sync.RWMutex
	collectionState  model.CollectionProgress

	debugState *collectorDebugState

	taskMu        sync.RWMutex
	runCtx        context.Context
	runCancel     context.CancelFunc
	automaticTask collectionTaskController
	manualTask    collectionTaskController

	browserStopMu      sync.Mutex
	browserStopHandled bool
}

type discordRESTClient interface {
	GetCurrentUser(ctx context.Context) ([]byte, error)
	GetGuilds(ctx context.Context) ([]byte, error)
	GetGuild(ctx context.Context, guildID string) ([]byte, error)
	GetGuildChannels(ctx context.Context, guildID string) ([]byte, error)
	GetCurrentUserGuildMember(ctx context.Context, guildID string) ([]byte, error)
	GetChannel(ctx context.Context, channelID string) ([]byte, error)
	ProbeChannel(ctx context.Context, channelID string) (bool, []byte, error)
}

type discordCDPClient interface {
	Connect(ctx context.Context, debugPort int, targetHint string) error
	Close() error
	CurrentTab() cdp.Tab
	GetCookies(ctx context.Context) (map[string]string, error)
	GetLocalStorage(ctx context.Context) (map[string]string, error)
	GetPageContext(ctx context.Context) (cdp.PageContext, error)
	GetDiscordSessionSecrets(ctx context.Context) (string, string, error)
	GetDiscordRuntimeSnapshot(ctx context.Context) (cdp.DiscordRuntimeSnapshot, error)
	EvaluateValue(ctx context.Context, expression string) (any, error)
	BringToFront(ctx context.Context) error
	Reload(ctx context.Context, ignoreCache bool) error
	Navigate(ctx context.Context, targetURL string) error
}

func New(configPath string) (*App, error) {
	cfg, err := model.LoadConfig(configPath)
	if err != nil {
		return nil, err
	}

	logger, err := logging.New(cfg.Logging.Directory, cfg.Logging.Debug)
	if err != nil {
		return nil, err
	}

	sessionMgr := session.NewManager(cfg.Discord, logger)
	baseRESTClient := rest.NewClient(cfg.Discord, sessionMgr, logger)
	debugState := newCollectorDebugState()

	return &App{
		cfg:              cfg,
		logger:           logger,
		certSvc:          cert.NewService(cfg.Certificate, logger),
		proxySvc:         proxy.NewService(cfg.Proxy, cfg.Runtime.PortFailoverLimit, cfg.Runtime.CallbackQueueSize, logger),
		browserMgr:       browser.NewManager(cfg.Chrome, cfg.Proxy, cfg.Runtime.PortFailoverLimit, logger),
		cdpClient:        cdp.NewClient(logger),
		sessionMgr:       sessionMgr,
		restClient:       newTrackedDiscordRESTClient(baseRESTClient, debugState.restRequests.Add),
		gateway:          gateway.NewCollector(cfg.Runtime.CallbackQueueSize, sessionMgr, logger),
		collectorEngine:  collector.NewEngine(logger),
		backendClient:    backend.NewClient(cfg.Backend, logger, cfg.BackendRequestTimeout()),
		userPoolClient:   userpool.NewClient(cfg.UserPool, logger, cfg.UserPoolRequestTimeout()),
		collectionEvents: make(chan model.GatewayEvent, cfg.Runtime.CallbackQueueSize),
		targetCache:      make(map[string]targetCacheEntry),
		runtimeEventSubs: make(map[int]func(RuntimeChange)),
		debugState:       debugState,
	}, nil
}

func (a *App) Run(ctx context.Context) (err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	a.setRunContext(ctx, cancel)
	defer a.clearRunContext()
	a.browserStopMu.Lock()
	a.browserStopHandled = false
	a.browserStopMu.Unlock()
	a.collectorEngine.Transition(model.CollectorStateInit, "application bootstrap")
	defer func() {
		if err != nil {
			a.collectorEngine.Transition(model.CollectorStateFailed, err.Error())
		}
	}()

	if err := a.prepareRuntimeDirs(); err != nil {
		return err
	}
	a.updateRunSummary(func(summary *model.CollectionRunSummary) {
		summary.StartedAt = time.Now().Format(time.RFC3339)
		summary.Running = true
		summary.UpdatedAt = time.Now()
	})
	a.updateCollectionProgress(func(progress *model.CollectionProgress) {
		progress.ObservationMode = a.cfg.Runtime.ObservationMode
		progress.RunStatus = "starting"
		progress.UpdatedAt = time.Now()
	})
	a.persistSessionRuntime()
	a.persistGatewayDiagnostics()
	a.persistBackendDiagnostics()
	a.persistCollectionRuntime()
	a.persistUploadQueueStatus()
	a.persistRunSummary()

	if err := a.startDebugServer(ctx); err != nil {
		return err
	}

	if err := a.certSvc.Prepare(); err != nil {
		return fmt.Errorf("prepare certificate: %w", err)
	}
	if err := a.certSvc.ApplyToSunny(a.proxySvc.Sunny()); err != nil {
		return fmt.Errorf("apply certificate to proxy: %w", err)
	}
	a.collectorEngine.Transition(model.CollectorStateCertReady, "certificate prepared and applied")

	if err := a.proxySvc.Start(); err != nil {
		return err
	}
	defer a.proxySvc.Stop()
	a.browserMgr.SetProxyListenPort(a.proxySvc.ListenPort())
	a.updateCollectionProgress(func(progress *model.CollectionProgress) {
		progress.EffectiveProxyPort = a.proxySvc.ListenPort()
		progress.RunStatus = "proxy_ready"
		progress.UpdatedAt = time.Now()
	})
	a.collectorEngine.Transition(
		model.CollectorStateProxyReady,
		"SunnyNet proxy started",
		"listen_port",
		a.proxySvc.ListenPort(),
		"upstream_proxy",
		a.cfg.Proxy.UpstreamProxy,
	)

	go a.consumeHTTPEvents(ctx)
	go a.consumeWSEvents(ctx)
	go a.consumeGatewayEvents(ctx)
	go a.consumeCollectedMembers(ctx)
	go a.processUploadQueue(ctx)

	browserInfo, err := a.browserMgr.Start(ctx)
	if err != nil {
		return err
	}
	if err := a.persistBrowserInstance(browserInfo); err != nil {
		a.logger.Warn("browser", "failed to persist browser metadata", "error", err.Error())
	}
	defer func() {
		stoppedBrowserInfo := a.browserMgr.Stop()
		if err := a.persistBrowserInstance(stoppedBrowserInfo); err != nil {
			a.logger.Warn("browser", "failed to persist browser stop metadata", "error", err.Error())
		}
	}()
	a.collectorEngine.Transition(
		model.CollectorStateBrowserStarting,
		"Chrome started",
		"pid",
		browserInfo.PID,
		"debug_port",
		browserInfo.DebugPort,
		"proxy_server",
		browserInfo.ProxyServer,
		"upstream_proxy",
		browserInfo.UpstreamProxy,
		"window_count",
		browserInfo.WindowCount,
		"reused",
		browserInfo.Reused,
	)
	a.updateCollectionProgress(func(progress *model.CollectionProgress) {
		progress.EffectiveDebugPort = browserInfo.DebugPort
		progress.RunStatus = "browser_ready"
		progress.UpdatedAt = time.Now()
	})
	go a.watchBrowserLifecycle(ctx)

	cdpCtx, cancel := context.WithTimeout(ctx, a.cfg.CDPConnectTimeout())
	defer cancel()
	if err := a.cdpClient.Connect(cdpCtx, browserInfo.DebugPort, "discord.com"); err != nil {
		return err
	}
	defer a.cdpClient.Close()
	a.collectorEngine.Transition(model.CollectorStateCDPReady, "CDP connected", "debug_port", browserInfo.DebugPort)

	a.collectorEngine.Transition(model.CollectorStateSessionDiscovering, "waiting for Discord session")
	if err := a.bootstrapFromCDP(ctx); err != nil {
		a.logger.Warn("app", "CDP bootstrap partially failed", "error", err.Error())
	}
	go a.watchPageContext(ctx)
	a.persistSessionRuntime()

	if !a.sessionMgr.WaitReady(a.cfg.SessionWaitTimeout()) {
		a.persistSessionRuntime()
		a.persistGatewayDiagnostics()
		diag := a.sessionMgr.Diagnostics()
		return fmt.Errorf("session was not discovered within %s (blockers: %s)", a.cfg.SessionWaitTimeout(), strings.Join(diag.Blockers, ", "))
	}
	a.persistSessionRuntime()
	a.collectorEngine.Transition(model.CollectorStateSessionReady, "session context discovered",
		"guild_id", a.sessionMgr.Snapshot().GuildID,
		"channel_id", a.sessionMgr.Snapshot().ChannelID)

	preflight, err := a.runPreflight(ctx)
	if err != nil {
		a.logger.Warn("app", "REST preflight failed", "error", err.Error())
	}
	a.collectorEngine.Transition(model.CollectorStateRESTSyncing, "REST preflight completed")

	anchorRecord, hasAnchorRecord := buildAnchorRecord(a.sessionMgr.Snapshot(), a.gateway.Diagnostics(), preflight)
	if hasAnchorRecord {
		if err := a.writeRuntimeJSON("anchor-record.json", anchorRecord); err != nil {
			a.logger.Warn("runtime", "failed to persist anchor record", "error", err.Error())
		}
	}

	if a.shouldLoginBackend() {
		if err := a.ensureBackendSession(ctx); err != nil {
			a.logger.Warn("app", "backend login failed", "error", err.Error())
		}
	} else if a.backendClient.Enabled() {
		a.logger.Info("app", "backend login skipped by runtime mode", "observation_mode", a.cfg.Runtime.ObservationMode)
	}
	a.persistBackendDiagnostics()

	if hasAnchorRecord {
		if !a.shouldUploadKind(model.UploadTaskKindAnchor) {
			a.logger.Info("backend", "anchor upload suppressed by runtime mode", "observation_mode", a.cfg.Runtime.ObservationMode)
		} else if err := a.uploadAnchorRecord(ctx, anchorRecord); err != nil {
			a.logger.Warn("backend", "anchor upload failed", "error", err.Error())
		}
	}

	a.collectorEngine.Transition(model.CollectorStateGatewayCollecting, "gateway collection active")
	a.updateCollectionProgress(func(progress *model.CollectionProgress) {
		if a.cfg.Runtime.ObservationMode {
			progress.RunStatus = "observation"
			progress.GuildPhase = "observation"
		} else {
			progress.RunStatus = "running"
		}
		progress.UpdatedAt = time.Now()
	})
	if a.cfg.Runtime.ObservationMode {
		a.noteAutomaticCollectionBlocked("observation_mode")
		a.logger.Info("app", "observation mode enabled; automatic collection is disabled")
	} else {
		a.startAutomaticCollection(ctx)
	}
	a.logger.Info("app", "application initialized and running")
	<-ctx.Done()
	a.updateRunSummary(func(summary *model.CollectionRunSummary) {
		summary.Running = false
		summary.FinishedAt = time.Now().Format(time.RFC3339)
		summary.UpdatedAt = time.Now()
	})
	a.collectorEngine.Transition(model.CollectorStateStopped, "shutdown requested")
	a.logger.Info("app", "shutdown requested")
	return nil
}

func (a *App) prepareRuntimeDirs() error {
	dirs := []string{
		a.cfg.Chrome.ProfileRoot,
		a.cfg.Certificate.ExportDir,
		a.cfg.Logging.Directory,
		a.runtimePath(),
		a.runtimePath("gateway"),
		a.runtimePath("upload-queue", "pending"),
		a.runtimePath("upload-queue", "failed"),
	}
	for _, dir := range dirs {
		if strings.TrimSpace(dir) == "" {
			continue
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create dir %s: %w", dir, err)
		}
	}
	return nil
}

func (a *App) bootstrapFromCDP(ctx context.Context) error {
	return a.refreshSessionFromCDP(ctx)
}

func (a *App) refreshSessionFromCDP(ctx context.Context) error {
	var (
		cookies          map[string]string
		localStorage     map[string]string
		pageContext      cdp.PageContext
		authorization    string
		xSuperProperties string
		errs             []string
	)

	var err error
	cookies, err = a.cdpClient.GetCookies(ctx)
	if err != nil {
		errs = append(errs, fmt.Sprintf("get cookies: %v", err))
	}

	localStorage, err = a.cdpClient.GetLocalStorage(ctx)
	if err != nil {
		errs = append(errs, fmt.Sprintf("get localStorage: %v", err))
	}

	pageContext, err = a.cdpClient.GetPageContext(ctx)
	if err != nil {
		errs = append(errs, fmt.Sprintf("get page context: %v", err))
	}

	authorization, xSuperProperties, err = a.cdpClient.GetDiscordSessionSecrets(ctx)
	if err != nil {
		errs = append(errs, fmt.Sprintf("get discord session secrets: %v", err))
	}

	a.sessionMgr.UpdateFromCDP(
		cookies,
		localStorage,
		pageContext.Href,
		pageContext.Pathname,
		pageContext.Referrer,
		authorization,
		xSuperProperties,
	)
	a.persistSessionRuntime()

	if len(errs) == 0 {
		return nil
	}
	return fmt.Errorf("%s", strings.Join(errs, "; "))
}

func (a *App) watchPageContext(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	var lastContext cdp.PageContext
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			pollCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			pageContext, err := a.cdpClient.GetPageContext(pollCtx)
			if err != nil {
				cancel()
				a.logger.Debug("cdp", "page context poll failed", "error", err.Error())
				continue
			}
			ready := a.sessionMgr.Diagnostics().Ready
			if !ready {
				if err := a.refreshSessionFromCDP(pollCtx); err != nil {
					a.logger.Debug("cdp", "session recovery poll failed", "error", err.Error())
				}
				lastContext = pageContext
				cancel()
				continue
			}
			cancel()
			if pageContext == lastContext {
				continue
			}

			lastContext = pageContext
			a.sessionMgr.UpdateFromCDP(nil, nil, pageContext.Href, pageContext.Pathname, pageContext.Referrer, "", "")
			a.persistSessionRuntime()
		}
	}
}

func (a *App) watchBrowserLifecycle(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	missedChecks := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if ctx.Err() != nil {
				return
			}
			if a.browserMgr != nil && a.browserMgr.DebugSessionAlive() {
				missedChecks = 0
				continue
			}
			missedChecks++
			if missedChecks < 2 {
				continue
			}

			a.handleBrowserDisconnected("chrome window closed or debug session lost")
			return
		}
	}
}

func (a *App) handleBrowserDisconnected(reason string) {
	if a == nil {
		return
	}

	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "chrome window closed or debug session lost"
	}

	a.browserStopMu.Lock()
	if a.browserStopHandled {
		a.browserStopMu.Unlock()
		return
	}
	a.browserStopHandled = true
	a.browserStopMu.Unlock()

	now := time.Now()
	browserInfo := model.BrowserInstance{}
	if a.browserMgr != nil {
		browserInfo = a.browserMgr.MarkStopped()
	}
	if err := a.persistBrowserInstance(browserInfo); err != nil {
		a.logger.Warn("browser", "failed to persist browser disconnect metadata", "error", err.Error())
	}

	a.cancelCurrentCollection("browser_stopped")
	a.updateCollectionProgress(func(progress *model.CollectionProgress) {
		progress.Running = false
		progress.RunStatus = "browser_stopped"
		progress.GuildPhase = "browser_stopped"
		progress.ChannelPhase = "browser_stopped"
		progress.DegradedReason = reason
		progress.UpdatedAt = now
	})
	a.updateRunSummary(func(summary *model.CollectionRunSummary) {
		summary.Running = false
		summary.FinishedAt = now.Format(time.RFC3339)
		summary.UpdatedAt = now
	})

	if a.collectorEngine != nil {
		a.collectorEngine.Transition(model.CollectorStateStopped, "browser session ended", "debug_port", browserInfo.DebugPort)
	}
	a.logger.Warn("browser", "browser session ended unexpectedly", "reason", reason, "pid", browserInfo.PID, "debug_port", browserInfo.DebugPort)
	a.requestRuntimeShutdown()
}

func (a *App) runPreflight(ctx context.Context) (preflightSnapshot, error) {
	var snapshot preflightSnapshot

	session := a.sessionMgr.Snapshot()
	if session.GuildID == "" && session.ChannelID == "" {
		a.logger.Warn("app", "session is ready but guild/channel context is still empty")
	}

	currentUser, err := a.restClient.GetCurrentUser(ctx)
	if err != nil {
		return snapshot, err
	}
	snapshot.CurrentUser = append([]byte(nil), currentUser...)
	if err := a.writeRuntimeRawJSON("current-user.json", currentUser); err != nil {
		return snapshot, fmt.Errorf("write current-user.json: %w", err)
	}

	guilds, err := a.restClient.GetGuilds(ctx)
	if err != nil {
		return snapshot, err
	}
	snapshot.Guilds = append([]byte(nil), guilds...)
	if err := a.writeRuntimeRawJSON("guilds.json", guilds); err != nil {
		return snapshot, fmt.Errorf("write guilds.json: %w", err)
	}

	if session.GuildID != "" && session.GuildID != "@me" {
		guild, err := a.restClient.GetGuild(ctx, session.GuildID)
		if err == nil {
			snapshot.Guild = append([]byte(nil), guild...)
			_ = a.writeRuntimeRawJSON("guild.json", guild)
		}
	}
	if session.ChannelID != "" {
		ok, body, err := a.restClient.ProbeChannel(ctx, session.ChannelID)
		if err == nil {
			snapshot.Channel = append([]byte(nil), body...)
			_ = a.writeRuntimeRawJSON("channel.json", body)
			a.logger.Info("app", "channel probe completed", "channel_id", session.ChannelID, "valid_channel", ok)
		}
	}
	a.notifyRuntimeChanged("preflight")
	return snapshot, nil
}

func (a *App) ensureBackendSession(ctx context.Context) error {
	if !a.backendClient.Enabled() {
		return nil
	}
	if !a.backendClient.ReadyForLogin() {
		a.logger.Warn("backend", "backend is enabled but credentials are incomplete; skipping login")
		return nil
	}

	session, err := a.backendClient.Login(ctx)
	if err != nil {
		return err
	}

	a.backendMu.Lock()
	a.backendSession = &session
	a.backendMu.Unlock()

	return a.appendRuntimeJSONLine("backend-session.ndjson", session)
}

func (a *App) currentBackendSession() *model.BackendSession {
	a.backendMu.RLock()
	defer a.backendMu.RUnlock()

	if a.backendSession == nil {
		return nil
	}
	copy := *a.backendSession
	return &copy
}

func (a *App) uploadAnchorRecord(ctx context.Context, record model.AnchorRecord) error {
	session := a.currentBackendSession()
	if session == nil {
		if a.backendClient.Enabled() {
			return a.queueAnchorUpload(record, "", fmt.Errorf("backend session unavailable"))
		}
		return nil
	}

	a.collectorEngine.Transition(model.CollectorStateUploading, "uploading anchor record", "anchor_id", record.AnchorID)
	uploadCtx, cancel := context.WithTimeout(ctx, a.cfg.BackendRequestTimeout())
	respBody, err := a.backendClient.UploadAnchorData(uploadCtx, model.AnchorUploadRequest{
		Session: *session,
		Record:  record,
	})
	cancel()
	a.persistBackendDiagnostics()
	if err != nil {
		if queueErr := a.queueAnchorUpload(record, session.MemberID, err); queueErr != nil {
			a.logger.Warn("backend", "failed to queue anchor upload after direct upload failure", "error", queueErr.Error())
			a.collectorEngine.Transition(model.CollectorStateRESTSyncing, "anchor upload failed", "anchor_id", record.AnchorID)
			return err
		}
		a.collectorEngine.Transition(model.CollectorStateRESTSyncing, "anchor upload queued for retry", "anchor_id", record.AnchorID)
		return nil
	}
	if len(respBody) > 0 {
		if err := writeJSON(a.runtimePath("anchor-upload-response.json"), respBody); err != nil {
			a.logger.Warn("runtime", "failed to persist anchor upload response", "error", err.Error())
		}
	}
	a.collectorEngine.Transition(model.CollectorStateRESTSyncing, "anchor upload completed", "anchor_id", record.AnchorID)
	return nil
}

func (a *App) consumeHTTPEvents(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case event := <-a.proxySvc.HTTPEvents():
			a.sessionMgr.UpdateFromHTTPEvent(event)
			a.persistSessionRuntime()
		}
	}
}

func (a *App) consumeWSEvents(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case event := <-a.proxySvc.WSEvents():
			a.gateway.Consume(event)
		}
	}
}

func (a *App) consumeGatewayEvents(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case event := <-a.gateway.Events():
			a.recordGatewayEvent(event)
			if err := a.appendRuntimeJSONLine(filepath.Join("gateway", "events.ndjson"), event); err != nil {
				a.logger.Warn("gateway", "failed to persist gateway event", "error", err.Error())
			}
			if event.MemberList != nil {
				if err := a.appendRuntimeJSONLine(filepath.Join("gateway", "member-list-updates.ndjson"), event.MemberList); err != nil {
					a.logger.Warn("gateway", "failed to persist member-list update summary", "error", err.Error())
				}
			}

			fields := []any{
				"stage", event.Stage,
				"url", event.URL,
				"message_type", event.MessageType,
				"bytes", len(event.RawBody),
			}
			if event.DecodedBytes > 0 {
				fields = append(fields, "decoded_bytes", event.DecodedBytes, "compression", event.Compression)
			}
			if event.Payload.Op != 0 || event.Payload.Type != "" || len(event.Payload.Data) > 0 {
				fields = append(fields, "event", event.Payload.Type, "op", event.Payload.Op, "sequence", event.Payload.Sequence)
			}
			if event.DecodeError != "" {
				fields = append(fields, "decode_error", event.DecodeError)
			}
			if event.ParseError != "" {
				fields = append(fields, "parse_error", event.ParseError)
			}
			if event.MemberList != nil {
				fields = append(
					fields,
					"guild_id", event.MemberList.GuildID,
					"online_count", event.MemberList.OnlineCount,
					"range_start", event.MemberList.RangeStart,
					"range_end", event.MemberList.RangeEnd,
					"ops_count", event.MemberList.OpsCount,
					"items_count", event.MemberList.ItemsCount,
					"extracted_members", event.MemberList.ExtractedMembers,
				)
			}
			a.logger.Debug("gateway", "gateway event observed", fields...)
			a.persistGatewayDiagnostics()
			select {
			case a.collectionEvents <- event:
			default:
				a.logger.Warn("gateway", "dropping collection gateway event because queue is full", "event", event.Payload.Type, "stage", event.Stage)
			}
		}
	}
}

func (a *App) consumeCollectedMembers(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case members := <-a.gateway.Members():
			if len(members) == 0 {
				continue
			}
			a.recordMemberBatch(members)

			if err := a.appendRuntimeJSONLine(filepath.Join("gateway", "members.ndjson"), members); err != nil {
				a.logger.Warn("gateway", "failed to persist collected members", "error", err.Error())
			}

			a.logger.Info("gateway", "member batch collected", "count", len(members))
			a.persistGatewayDiagnostics()
			a.importCollectedMembersToUserPool(ctx, members)

			if !a.shouldUploadKind(model.UploadTaskKindMembers) {
				a.logger.Debug("backend", "member batch upload suppressed by runtime mode", "count", len(members))
				continue
			}

			session := a.currentBackendSession()
			if session == nil {
				if a.backendClient.Enabled() {
					if err := a.queueMemberUpload(members, "", fmt.Errorf("backend session unavailable")); err != nil {
						a.logger.Warn("backend", "failed to queue member batch without backend session", "error", err.Error(), "count", len(members))
					}
				}
				continue
			}

			a.collectorEngine.Transition(model.CollectorStateUploading, "uploading collected member batch", "count", len(members))
			uploadCtx, cancel := context.WithTimeout(ctx, a.cfg.BackendRequestTimeout())
			_, err := a.backendClient.UploadCustomerData(uploadCtx, model.CustomerUploadRequest{
				Session: *session,
				Items:   members,
			})
			cancel()
			a.persistBackendDiagnostics()
			if err != nil {
				if queueErr := a.queueMemberUpload(members, session.MemberID, err); queueErr != nil {
					a.logger.Warn("backend", "failed to queue member batch after upload failure", "error", queueErr.Error(), "count", len(members))
				}
				a.logger.Warn("backend", "customer batch upload failed", "error", err.Error(), "count", len(members))
				a.collectorEngine.Transition(model.CollectorStateGatewayCollecting, "member upload failed; returning to collection", "count", len(members))
				continue
			}
			a.collectorEngine.Transition(model.CollectorStateGatewayCollecting, "member upload completed", "count", len(members))
		}
	}
}

func (a *App) importCollectedMembersToUserPool(ctx context.Context, members []model.CollectedMember) {
	if a.userPoolClient == nil || !a.userPoolClient.Enabled() || len(members) == 0 {
		return
	}

	importCtx, cancel := context.WithTimeout(ctx, a.cfg.UserPoolRequestTimeout())
	defer cancel()

	result, err := a.userPoolClient.ImportMembers(importCtx, members)
	if err != nil {
		a.logger.Warn("user_pool", "failed to import collected usernames", "error", err.Error(), "count", len(members))
		return
	}
	a.logger.Info("user_pool", "collected usernames import completed", "added", result.Added, "count", result.Count)
}

func (a *App) runtimePath(parts ...string) string {
	return a.cfg.RuntimePath(parts...)
}

func (a *App) persistSessionRuntime() {
	if err := a.writeRuntimeJSON("session-context.json", a.sessionMgr.Snapshot()); err != nil {
		a.logger.Warn("runtime", "failed to persist session context", "error", err.Error())
	}
	if err := a.writeRuntimeJSON("session-diagnostics.json", a.sessionMgr.Diagnostics()); err != nil {
		a.logger.Warn("runtime", "failed to persist session diagnostics", "error", err.Error())
	}
	a.notifyRuntimeChanged("session")
}

func (a *App) persistGatewayDiagnostics() {
	if err := a.writeRuntimeJSON(filepath.Join("gateway", "diagnostics.json"), a.gateway.Diagnostics()); err != nil {
		a.logger.Warn("runtime", "failed to persist gateway diagnostics", "error", err.Error())
	}
	if err := a.writeRuntimeJSON(filepath.Join("gateway", "session-state.json"), a.gateway.SessionState()); err != nil {
		a.logger.Warn("runtime", "failed to persist gateway session state", "error", err.Error())
	}
	a.notifyRuntimeChanged("gateway")
}

func (a *App) persistBackendDiagnostics() {
	if err := a.writeRuntimeJSON("backend-diagnostics.json", a.backendClient.Diagnostics()); err != nil {
		a.logger.Warn("runtime", "failed to persist backend diagnostics", "error", err.Error())
	}
	a.notifyRuntimeChanged("backend")
}

func (a *App) persistCollectionRuntime() {
	a.collectionMu.RLock()
	progress := a.collectionState
	a.collectionMu.RUnlock()

	if err := a.writeRuntimeJSON("collection-progress.json", progress); err != nil {
		a.logger.Warn("runtime", "failed to persist collection progress", "error", err.Error())
	}
	a.notifyRuntimeChanged("collection_progress")
}

func (a *App) persistUploadQueueStatus() {
	a.uploadQueueMu.RLock()
	status := a.uploadStatus
	a.uploadQueueMu.RUnlock()

	if err := a.writeRuntimeJSON("upload-queue-status.json", status); err != nil {
		a.logger.Warn("runtime", "failed to persist upload queue status", "error", err.Error())
	}
	a.notifyRuntimeChanged("upload_queue")
}

func (a *App) persistRunSummary() {
	a.runSummaryMu.RLock()
	summary := a.runSummary
	a.runSummaryMu.RUnlock()

	if err := a.writeRuntimeJSON("run-summary.json", summary); err != nil {
		a.logger.Warn("runtime", "failed to persist run summary", "error", err.Error())
	}
	a.notifyRuntimeChanged("run_summary")
}

func (a *App) persistBrowserInstance(info model.BrowserInstance) error {
	if err := a.writeRuntimeJSON("browser-instance.json", info); err != nil {
		return err
	}
	a.notifyRuntimeChanged("browser")
	return nil
}

func (a *App) updateRunSummary(update func(*model.CollectionRunSummary)) {
	a.runSummaryMu.Lock()
	update(&a.runSummary)
	if a.runSummary.UpdatedAt.IsZero() {
		a.runSummary.UpdatedAt = time.Now()
	}
	a.runSummaryMu.Unlock()
	a.persistRunSummary()
}

func (a *App) writeRuntimeJSON(relativePath string, value any) error {
	a.runtimeMu.Lock()
	defer a.runtimeMu.Unlock()

	return appendPrettyJSON(a.runtimePath(relativePath), value)
}

func (a *App) writeRuntimeRawJSON(relativePath string, data []byte) error {
	a.runtimeMu.Lock()
	defer a.runtimeMu.Unlock()

	return writeJSON(a.runtimePath(relativePath), data)
}

func (a *App) appendRuntimeJSONLine(relativePath string, value any) error {
	a.runtimeMu.Lock()
	defer a.runtimeMu.Unlock()

	return appendJSONLine(a.runtimePath(relativePath), value)
}

func appendJSONLine(path string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("marshal json line: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create jsonl dir %s: %w", filepath.Dir(path), err)
	}

	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open jsonl file %s: %w", path, err)
	}
	defer file.Close()

	if _, err := file.Write(append(data, '\n')); err != nil {
		return fmt.Errorf("write jsonl file %s: %w", path, err)
	}
	return nil
}

func appendPrettyJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal json file: %w", err)
	}
	return os.WriteFile(path, data, 0o644)
}

func writeJSON(path string, raw []byte) error {
	if json.Valid(raw) {
		var payload any
		if err := json.Unmarshal(raw, &payload); err == nil {
			return appendPrettyJSON(path, payload)
		}
	}
	return os.WriteFile(path, raw, 0o644)
}

func (a *App) shouldLoginBackend() bool {
	if !a.backendClient.Enabled() {
		return false
	}
	if a.cfg.Runtime.ObservationMode {
		return a.shouldUploadKind(model.UploadTaskKindAnchor) || a.shouldUploadKind(model.UploadTaskKindMembers)
	}
	return true
}

func (a *App) shouldUploadKind(kind model.UploadTaskKind) bool {
	if !a.cfg.Runtime.ObservationMode {
		return true
	}

	switch kind {
	case model.UploadTaskKindAnchor:
		return a.cfg.Runtime.UploadAnchorInObservation
	case model.UploadTaskKindMembers:
		return a.cfg.Runtime.UploadMembersInObservation
	default:
		return false
	}
}
