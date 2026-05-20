package model

import (
	"encoding/json"
	"net/http"
	"time"
)

type SessionContext struct {
	Authorization    string            `json:"authorization"`
	XSuperProperties string            `json:"x_super_properties"`
	Referer          string            `json:"referer"`
	CurrentPageURL   string            `json:"current_page_url,omitempty"`
	CurrentPathname  string            `json:"current_pathname,omitempty"`
	GuildID          string            `json:"guild_id"`
	ChannelID        string            `json:"channel_id"`
	Cookies          map[string]string `json:"cookies,omitempty"`
	LocalStorage     map[string]string `json:"local_storage,omitempty"`
	UserAgent        string            `json:"user_agent"`
	Locale           string            `json:"locale"`
	Timezone         string            `json:"timezone"`
	Source           string            `json:"source"`
	UpdatedAt        time.Time         `json:"updated_at"`
}

type SessionDiagnostics struct {
	UpdatedAt           time.Time  `json:"updated_at"`
	Ready               bool       `json:"ready"`
	HasContext          bool       `json:"has_context"`
	Blockers            []string   `json:"blockers,omitempty"`
	LastSource          string     `json:"last_source,omitempty"`
	LastHTTPEventAt     *time.Time `json:"last_http_event_at,omitempty"`
	LastHTTPURL         string     `json:"last_http_url,omitempty"`
	LastHTTPMethod      string     `json:"last_http_method,omitempty"`
	LastCDPUpdateAt     *time.Time `json:"last_cdp_update_at,omitempty"`
	LastCDPURL          string     `json:"last_cdp_url,omitempty"`
	CurrentPageURL      string     `json:"current_page_url,omitempty"`
	CurrentPathname     string     `json:"current_pathname,omitempty"`
	ParsedContextSource string     `json:"parsed_context_source,omitempty"`
	Referer             string     `json:"referer,omitempty"`
	ParsedGuildID       string     `json:"parsed_guild_id,omitempty"`
	ParsedChannelID     string     `json:"parsed_channel_id,omitempty"`
	HasAuthorization    bool       `json:"has_authorization"`
	HasXSuperProperties bool       `json:"has_x_super_properties"`
	CookiesCount        int        `json:"cookies_count"`
	LocalStorageCount   int        `json:"local_storage_count"`
}

type ProxyHTTPEvent struct {
	Time         time.Time   `json:"time"`
	Type         int         `json:"type"`
	URL          string      `json:"url"`
	Method       string      `json:"method"`
	RequestHead  http.Header `json:"request_head"`
	ResponseHead http.Header `json:"response_head"`
	ResponseCode int         `json:"response_code"`
	Proto        string      `json:"proto"`
	ClientIP     string      `json:"client_ip"`
	ProcessName  string      `json:"process_name"`
	Error        string      `json:"error"`
}

type ProxyWSEvent struct {
	Time        time.Time `json:"time"`
	Type        int       `json:"type"`
	URL         string    `json:"url"`
	Method      string    `json:"method"`
	MessageType int       `json:"message_type"`
	Body        []byte    `json:"body"`
	Theology    int       `json:"theology"`
	PID         int       `json:"pid"`
	ProcessName string    `json:"process_name"`
	ClientIP    string    `json:"client_ip"`
}

type BrowserInstance struct {
	Path               string     `json:"path"`
	CommandLine        string     `json:"command_line,omitempty"`
	RequestedDebugPort int        `json:"requested_debug_port,omitempty"`
	DebugPort          int        `json:"debug_port"`
	ProfileDir         string     `json:"profile_dir"`
	RequestedProxyPort int        `json:"requested_proxy_port,omitempty"`
	EffectiveProxyPort int        `json:"effective_proxy_port,omitempty"`
	ProxyServer        string     `json:"proxy_server,omitempty"`
	UpstreamProxy      string     `json:"upstream_proxy,omitempty"`
	PID                int        `json:"pid"`
	StartedAt          time.Time  `json:"started_at"`
	StoppedAt          *time.Time `json:"stopped_at,omitempty"`
	WindowCount        int        `json:"window_count"`
	PortFailoverCount  int        `json:"port_failover_count,omitempty"`
	Reused             bool       `json:"reused"`
}

type Cookie struct {
	Name     string `json:"name"`
	Value    string `json:"value"`
	Domain   string `json:"domain"`
	Path     string `json:"path"`
	Secure   bool   `json:"secure"`
	HTTPOnly bool   `json:"httpOnly"`
}

type CollectorState string

const (
	CollectorStateInit               CollectorState = "INIT"
	CollectorStateCertReady          CollectorState = "CERT_READY"
	CollectorStateProxyReady         CollectorState = "PROXY_READY"
	CollectorStateBrowserStarting    CollectorState = "BROWSER_STARTING"
	CollectorStateCDPReady           CollectorState = "CDP_READY"
	CollectorStateSessionDiscovering CollectorState = "SESSION_DISCOVERING"
	CollectorStateSessionReady       CollectorState = "SESSION_READY"
	CollectorStateRESTSyncing        CollectorState = "REST_SYNCING"
	CollectorStateGatewayCollecting  CollectorState = "GATEWAY_COLLECTING"
	CollectorStateUploading          CollectorState = "UPLOADING"
	CollectorStateRetryWait          CollectorState = "RETRY_WAIT"
	CollectorStateStopped            CollectorState = "STOPPED"
	CollectorStateFailed             CollectorState = "FAILED"
)

type StateTransition struct {
	Time   time.Time      `json:"time"`
	From   CollectorState `json:"from"`
	To     CollectorState `json:"to"`
	Reason string         `json:"reason"`
}

type GatewayPayload struct {
	Op       int             `json:"op"`
	Sequence int             `json:"s"`
	Type     string          `json:"t"`
	Data     json.RawMessage `json:"d"`
}

type GatewayEvent struct {
	Time         time.Time              `json:"time"`
	Stage        string                 `json:"stage"`
	Type         int                    `json:"type"`
	URL          string                 `json:"url"`
	MessageType  int                    `json:"message_type"`
	Direction    string                 `json:"direction"`
	PID          int                    `json:"pid"`
	ProcessName  string                 `json:"process_name"`
	ClientIP     string                 `json:"client_ip"`
	RawBody      []byte                 `json:"raw_body,omitempty"`
	DecodedBody  []byte                 `json:"decoded_body,omitempty"`
	DecodedBytes int                    `json:"decoded_bytes,omitempty"`
	Compression  string                 `json:"compression,omitempty"`
	Payload      GatewayPayload         `json:"payload"`
	MemberList   *MemberListObservation `json:"member_list,omitempty"`
	ParseError   string                 `json:"parse_error,omitempty"`
	DecodeError  string                 `json:"decode_error,omitempty"`
}

type GatewayDiagnostics struct {
	UpdatedAt                    time.Time            `json:"updated_at"`
	TotalEvents                  int                  `json:"total_events"`
	ConnectionOKCount            int                  `json:"connection_ok_count"`
	ClientSendCount              int                  `json:"client_send_count"`
	ServerSendCount              int                  `json:"server_send_count"`
	DisconnectCount              int                  `json:"disconnect_count"`
	DecodedPayloadCount          int                  `json:"decoded_payload_count"`
	DecodeErrorCount             int                  `json:"decode_error_count"`
	ParsedPayloadCount           int                  `json:"parsed_payload_count"`
	ParseErrorCount              int                  `json:"parse_error_count"`
	RelevantPayloadCount         int                  `json:"relevant_payload_count"`
	LastEventAt                  *time.Time           `json:"last_event_at,omitempty"`
	LastStage                    string               `json:"last_stage,omitempty"`
	LastDirection                string               `json:"last_direction,omitempty"`
	LastURL                      string               `json:"last_url,omitempty"`
	LastMessageType              int                  `json:"last_message_type,omitempty"`
	LastPayloadType              string               `json:"last_payload_type,omitempty"`
	LastDecodeError              string               `json:"last_decode_error,omitempty"`
	LastParseError               string               `json:"last_parse_error,omitempty"`
	LastReadyAt                  *time.Time           `json:"last_ready_at,omitempty"`
	LastDisconnectAt             *time.Time           `json:"last_disconnect_at,omitempty"`
	LastReconnectAt              *time.Time           `json:"last_reconnect_at,omitempty"`
	RecoveryStartedAt            *time.Time           `json:"recovery_started_at,omitempty"`
	LastMemberListUpdateAt       *time.Time           `json:"last_member_list_update_at,omitempty"`
	LastMemberBatchAt            *time.Time           `json:"last_member_batch_at,omitempty"`
	LastMemberBatchCount         int                  `json:"last_member_batch_count,omitempty"`
	TotalMembersEmitted          int                  `json:"total_members_emitted"`
	LastMemberListGuildID        string               `json:"last_member_list_guild_id,omitempty"`
	LastMemberListOnlineCount    int                  `json:"last_member_list_online_count,omitempty"`
	LastMemberListRangeStart     int                  `json:"last_member_list_range_start,omitempty"`
	LastMemberListRangeEnd       int                  `json:"last_member_list_range_end,omitempty"`
	LastMemberListOpsCount       int                  `json:"last_member_list_ops_count,omitempty"`
	LastMemberListItemCount      int                  `json:"last_member_list_item_count,omitempty"`
	LastMemberListExtractedCount int                  `json:"last_member_list_extracted_count,omitempty"`
	ActiveTheology               int                  `json:"active_theology,omitempty"`
	ActiveGatewayURL             string               `json:"active_gateway_url,omitempty"`
	GuildCatalogCount            int                  `json:"guild_catalog_count,omitempty"`
	ReconnectCount               int                  `json:"reconnect_count,omitempty"`
	SessionStatus                GatewaySessionStatus `json:"session_status,omitempty"`
}

type GatewayGuild struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	RulesChannelID string `json:"rules_channel_id,omitempty"`
}

type GatewayConnection struct {
	Theology  int       `json:"theology"`
	URL       string    `json:"url"`
	PID       int       `json:"pid"`
	ClientIP  string    `json:"client_ip"`
	UpdatedAt time.Time `json:"updated_at"`
}

type GatewaySessionStatus string

const (
	GatewaySessionStatusIdle         GatewaySessionStatus = "idle"
	GatewaySessionStatusConnecting   GatewaySessionStatus = "connecting"
	GatewaySessionStatusReady        GatewaySessionStatus = "ready"
	GatewaySessionStatusRecovering   GatewaySessionStatus = "recovering"
	GatewaySessionStatusDisconnected GatewaySessionStatus = "disconnected"
)

type GatewaySessionState struct {
	UpdatedAt         time.Time            `json:"updated_at"`
	Status            GatewaySessionStatus `json:"status"`
	ActiveConnection  *GatewayConnection   `json:"active_connection,omitempty"`
	LastReadyAt       *time.Time           `json:"last_ready_at,omitempty"`
	LastDisconnectAt  *time.Time           `json:"last_disconnect_at,omitempty"`
	LastReconnectAt   *time.Time           `json:"last_reconnect_at,omitempty"`
	RecoveryStartedAt *time.Time           `json:"recovery_started_at,omitempty"`
	ReconnectCount    int                  `json:"reconnect_count,omitempty"`
}

type PermissionOverwrite struct {
	ID    string `json:"id"`
	Type  int    `json:"type"`
	Allow string `json:"allow,omitempty"`
	Deny  string `json:"deny,omitempty"`
}

type CollectionChannelCandidate struct {
	ID                   string                `json:"id"`
	Name                 string                `json:"name,omitempty"`
	Type                 int                   `json:"type"`
	Position             int                   `json:"position,omitempty"`
	ParentID             string                `json:"parent_id,omitempty"`
	Flags                int                   `json:"flags,omitempty"`
	LastMessageID        string                `json:"last_message_id,omitempty"`
	PermissionOverwrites []PermissionOverwrite `json:"permission_overwrites,omitempty"`
}

type CollectionTarget struct {
	GuildID          string                       `json:"guild_id,omitempty"`
	GuildName        string                       `json:"guild_name,omitempty"`
	ChildChannelID   string                       `json:"child_channel_id,omitempty"`
	ChildChannelName string                       `json:"child_channel_name,omitempty"`
	RulesChannelID   string                       `json:"rules_channel_id,omitempty"`
	Candidates       []CollectionChannelCandidate `json:"candidates,omitempty"`
	Theology         int                          `json:"theology,omitempty"`
	UpdatedAt        time.Time                    `json:"updated_at,omitempty"`
}

type CollectionProgress struct {
	UpdatedAt                 time.Time         `json:"updated_at"`
	Running                   bool              `json:"running"`
	RunStatus                 string            `json:"run_status,omitempty"`
	ObservationMode           bool              `json:"observation_mode,omitempty"`
	GuildTotal                int               `json:"guild_total"`
	GuildIndex                int               `json:"guild_index"`
	GuildCompleted            int               `json:"guild_completed"`
	GuildSkipped              int               `json:"guild_skipped,omitempty"`
	GuildFailed               int               `json:"guild_failed,omitempty"`
	ChannelTotal              int               `json:"channel_total,omitempty"`
	ChannelCompleted          int               `json:"channel_completed,omitempty"`
	ChannelFailed             int               `json:"channel_failed,omitempty"`
	CurrentGuildID            string            `json:"current_guild_id,omitempty"`
	CurrentGuildName          string            `json:"current_guild_name,omitempty"`
	CurrentGuildChannelTotal  int               `json:"current_guild_channel_total,omitempty"`
	CurrentGuildChannelIndex  int               `json:"current_guild_channel_index,omitempty"`
	CurrentChildID            string            `json:"current_child_channel_id,omitempty"`
	CurrentChildName          string            `json:"current_child_channel_name,omitempty"`
	GuildPhase                string            `json:"guild_phase,omitempty"`
	ChannelPhase              string            `json:"channel_phase,omitempty"`
	CurrentChannelType        int               `json:"current_channel_type,omitempty"`
	CurrentChannelLastMessage string            `json:"current_channel_last_message_id,omitempty"`
	CurrentChannelAttempt     int               `json:"current_channel_attempt,omitempty"`
	Phase                     string            `json:"phase,omitempty"`
	CurrentRangeStart         int               `json:"current_range_start,omitempty"`
	CurrentRangeEnd           int               `json:"current_range_end,omitempty"`
	CurrentBaseRangeStart     int               `json:"current_base_range_start,omitempty"`
	CurrentBaseRangeEnd       int               `json:"current_base_range_end,omitempty"`
	NextExpectedRangeStart    int               `json:"next_expected_range_start,omitempty"`
	NextExpectedRangeEnd      int               `json:"next_expected_range_end,omitempty"`
	CurrentOnlineCount        int               `json:"current_online_count,omitempty"`
	LastSubscription          string            `json:"last_subscription,omitempty"`
	LastSubscriptionRanges    []MemberListRange `json:"last_subscription_ranges,omitempty"`
	LastEventType             string            `json:"last_event_type,omitempty"`
	LastError                 string            `json:"last_error,omitempty"`
	LastCompletedGuild        string            `json:"last_completed_guild,omitempty"`
	LastCompletedAt           string            `json:"last_completed_at,omitempty"`
	UsedRulesChannelID        bool              `json:"used_rules_channel_id"`
	ActiveGatewayConnID       int               `json:"active_gateway_connection_id,omitempty"`
	LastRoundTripMS           int64             `json:"last_round_trip_ms,omitempty"`
	NextPageDelayMS           int64             `json:"next_page_delay_ms,omitempty"`
	NextChannelDelayMS        int64             `json:"next_channel_delay_ms,omitempty"`
	PagingDelayReason         string            `json:"paging_delay_reason,omitempty"`
	RecoveryState             string            `json:"recovery_state,omitempty"`
	RecoveryAttempts          int               `json:"recovery_attempts,omitempty"`
	LastEffectiveUpdateRanges []MemberListRange `json:"last_effective_update_ranges,omitempty"`
	StallCount                int               `json:"stall_count,omitempty"`
	MaintenanceCount          int               `json:"maintenance_count,omitempty"`
	TailCandidate             bool              `json:"tail_candidate,omitempty"`
	MemberPagesConfirmed      int               `json:"member_pages_confirmed,omitempty"`
	LastDisconnectAt          string            `json:"last_disconnect_at,omitempty"`
	LastReconnectAt           string            `json:"last_reconnect_at,omitempty"`
	LastSuccessAt             string            `json:"last_success_at,omitempty"`
	EffectiveProxyPort        int               `json:"effective_proxy_port,omitempty"`
	EffectiveDebugPort        int               `json:"effective_debug_port,omitempty"`
	DegradedReason            string            `json:"degraded_reason,omitempty"`
}

type MemberListRange struct {
	Start            int `json:"start"`
	End              int `json:"end"`
	ItemsCount       int `json:"items_count,omitempty"`
	ExtractedMembers int `json:"extracted_members,omitempty"`
}

type MemberListUpdate struct {
	GuildID          string            `json:"guild_id,omitempty"`
	OnlineCount      int               `json:"online_count,omitempty"`
	RangeStart       int               `json:"range_start,omitempty"`
	RangeEnd         int               `json:"range_end,omitempty"`
	ItemsCount       int               `json:"items_count,omitempty"`
	ExtractedMembers int               `json:"extracted_members,omitempty"`
	GroupCount       int               `json:"group_count,omitempty"`
	GroupsTotalCount int               `json:"groups_total_count,omitempty"`
	OpsCount         int               `json:"ops_count,omitempty"`
	ValidRangeCount  int               `json:"valid_range_count,omitempty"`
	MaintenanceOps   int               `json:"maintenance_ops,omitempty"`
	Ranges           []MemberListRange `json:"ranges,omitempty"`
	ObservedAt       time.Time         `json:"observed_at"`
}

type MemberListObservation struct {
	GuildID          string            `json:"guild_id,omitempty"`
	OnlineCount      int               `json:"online_count,omitempty"`
	RangeStart       int               `json:"range_start,omitempty"`
	RangeEnd         int               `json:"range_end,omitempty"`
	OpsCount         int               `json:"ops_count,omitempty"`
	ValidRangeCount  int               `json:"valid_range_count,omitempty"`
	MaintenanceOps   int               `json:"maintenance_ops,omitempty"`
	ItemsCount       int               `json:"items_count,omitempty"`
	ExtractedMembers int               `json:"extracted_members,omitempty"`
	GroupCount       int               `json:"group_count,omitempty"`
	GroupsTotalCount int               `json:"groups_total_count,omitempty"`
	Ranges           []MemberListRange `json:"ranges,omitempty"`
	ObservedAt       time.Time         `json:"observed_at"`
}

type CollectedMember struct {
	DiscordUserID    string          `json:"discordUserId"`
	Username         string          `json:"username,omitempty"`
	GlobalName       string          `json:"globalName,omitempty"`
	Avatar           string          `json:"avatar,omitempty"`
	JoinedAt         string          `json:"joinedAt,omitempty"`
	ClientStatusData json.RawMessage `json:"clientStatusData,omitempty"`
	Tags             json.RawMessage `json:"tags,omitempty"`
	Extra            json.RawMessage `json:"extra,omitempty"`
	ChannelID        string          `json:"channelId,omitempty"`
	ChannelName      string          `json:"channelName,omitempty"`
	ChannelChildID   string          `json:"channelChildId,omitempty"`
	RecTime          string          `json:"recTime,omitempty"`
	UserSign         string          `json:"userSign,omitempty"`
}

type BackendSession struct {
	AccessToken string          `json:"accessToken"`
	MemberID    string          `json:"memberId"`
	ExpiresAt   string          `json:"expiresAt"`
	RawBody     json.RawMessage `json:"raw_body,omitempty"`
}

type AnchorRecord struct {
	UniqueID      string `json:"uniqueId,omitempty"`
	RoomID        string `json:"roomId,omitempty"`
	NickName      string `json:"nickName,omitempty"`
	StartTime     string `json:"startTime,omitempty"`
	FollowerCount string `json:"followerCount,omitempty"`
	BroadcastTime string `json:"broadcastTime,omitempty"`
	GoldNow       string `json:"goldNow,omitempty"`
	GoldDay       string `json:"goldDay,omitempty"`
	GoldRank      string `json:"goldRank,omitempty"`
	League        string `json:"league,omitempty"`
	Avatar        string `json:"avatar,omitempty"`
	Region        string `json:"region,omitempty"`
	CountryCode   string `json:"countryCode,omitempty"`
	BroadcastSum  string `json:"broadcastSum,omitempty"`
	LiveLabel     string `json:"liveLabel,omitempty"`
	RecTime       string `json:"recTime,omitempty"`
	UserCount     string `json:"userCount,omitempty"`
	UniqueSource  string `json:"uniqueSource,omitempty"`
	AnchorID      string `json:"anchorId,omitempty"`
	Status        string `json:"status,omitempty"`
}

type AnchorUploadRequest struct {
	Session BackendSession `json:"session"`
	Record  AnchorRecord   `json:"record"`
}

type CustomerUploadRequest struct {
	Session BackendSession    `json:"session"`
	Items   []CollectedMember `json:"items"`
}

type BackendOperationDiagnostics struct {
	Time                time.Time `json:"time"`
	Operation           string    `json:"operation"`
	URL                 string    `json:"url"`
	RequestBytes        int       `json:"request_bytes"`
	ResponseStatusCode  int       `json:"response_status_code,omitempty"`
	ResponseBytes       int       `json:"response_bytes"`
	ResponseBodyPreview string    `json:"response_body_preview,omitempty"`
	Success             bool      `json:"success"`
	Error               string    `json:"error,omitempty"`
	MemberID            string    `json:"member_id,omitempty"`
	DataCount           int       `json:"data_count,omitempty"`
	HasAccessToken      bool      `json:"has_access_token,omitempty"`
	Username            string    `json:"username,omitempty"`
	DeviceCodeLength    int       `json:"device_code_length,omitempty"`
}

type BackendDiagnostics struct {
	UpdatedAt          time.Time                    `json:"updated_at"`
	LastLogin          *BackendOperationDiagnostics `json:"last_login,omitempty"`
	LastAnchorUpload   *BackendOperationDiagnostics `json:"last_anchor_upload,omitempty"`
	LastCustomerUpload *BackendOperationDiagnostics `json:"last_customer_upload,omitempty"`
}

type UploadTaskKind string

const (
	UploadTaskKindAnchor  UploadTaskKind = "anchor"
	UploadTaskKindMembers UploadTaskKind = "members"
)

type QueuedUploadTask struct {
	ID            string            `json:"id"`
	Kind          UploadTaskKind    `json:"kind"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
	NextAttemptAt time.Time         `json:"next_attempt_at"`
	RetryCount    int               `json:"retry_count"`
	LastError     string            `json:"last_error,omitempty"`
	MemberID      string            `json:"member_id,omitempty"`
	Record        *AnchorRecord     `json:"record,omitempty"`
	Items         []CollectedMember `json:"items,omitempty"`
}

type UploadQueueStatus struct {
	UpdatedAt      time.Time `json:"updated_at"`
	PendingCount   int       `json:"pending_count"`
	FailedCount    int       `json:"failed_count"`
	LastDequeuedID string    `json:"last_dequeued_id,omitempty"`
	LastSuccessAt  string    `json:"last_success_at,omitempty"`
	LastError      string    `json:"last_error,omitempty"`
	Degraded       bool      `json:"degraded"`
}

type CollectionRunSummary struct {
	UpdatedAt              time.Time `json:"updated_at"`
	StartedAt              string    `json:"started_at,omitempty"`
	FinishedAt             string    `json:"finished_at,omitempty"`
	Running                bool      `json:"running"`
	GuildTotal             int       `json:"guild_total"`
	GuildCompleted         int       `json:"guild_completed"`
	GuildSkipped           int       `json:"guild_skipped"`
	GuildFailed            int       `json:"guild_failed"`
	ChannelTotal           int       `json:"channel_total"`
	ChannelAttempted       int       `json:"channel_attempted"`
	ChannelCompleted       int       `json:"channel_completed"`
	ChannelFailed          int       `json:"channel_failed"`
	RecoveryCount          int       `json:"recovery_count"`
	MemberPagesConfirmed   int       `json:"member_pages_confirmed"`
	MaintenancePacketsSeen int       `json:"maintenance_packets_seen"`
	TailPagesConfirmed     int       `json:"tail_pages_confirmed"`
	LastError              string    `json:"last_error,omitempty"`
}
