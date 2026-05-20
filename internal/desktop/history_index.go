package desktop

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"discord_manager/internal/model"

	_ "github.com/mattn/go-sqlite3"
)

type HistoryIndex struct {
	path string
	db   *sql.DB
}

type RunRecord struct {
	DeviceID               string
	AccountIdentityID      string
	AccountSessionID       string
	AccountLabel           string
	RunID                  string
	RuntimeRoot            string
	StartedAt              string
	UpdatedAt              string
	FinishedAt             string
	Running                bool
	RunStatus              string
	ObservationMode        bool
	GuildTotal             int
	GuildCompleted         int
	GuildSkipped           int
	GuildFailed            int
	ChannelTotal           int
	ChannelAttempted       int
	ChannelCompleted       int
	ChannelFailed          int
	RecoveryCount          int
	MemberPagesConfirmed   int
	MaintenancePacketsSeen int
	TailPagesConfirmed     int
	CurrentPhase           string
	CurrentGuildID         string
	CurrentGuildName       string
	CurrentChannelID       string
	CurrentChannelName     string
	LastError              string
	IndexedAt              string
}

type GuildResultRecord struct {
	DeviceID                         string
	AccountIdentityID                string
	AccountSessionID                 string
	RunID                           string
	GuildID                         string
	GuildName                       string
	ObservedAt                      string
	CandidateTotal                  int
	EligibleTotal                   int
	FilteredNonTextCount            int
	FilteredNonPrimaryPositionCount int
	FilteredStaticPermissionCount   int
	ProbeAttemptCount               int
	ProbeSuccessCount               int
	ProbeSuccessChannelID           string
	SelectedChannelID               string
	SelectedChannelName             string
	SelectedByRulesChannel          bool
	UsedGuildChannelsList           bool
	ResolutionTimeoutMS             int
	Status                          string
}

type ChannelAttemptRecord struct {
	DeviceID          string
	AccountIdentityID string
	AccountSessionID  string
	RunID              string
	GuildID            string
	ChannelID          string
	ObservedAt         string
	Source             string
	ChannelName        string
	QueueIndex         int
	QueueTotal         int
	Attempt            int
	Result             string
	FirstValidSignalAt string
	MembersObserved    int
	MemberPages        int
	MaintenanceCount   int
	StallCount         int
	LastRangeStart     int
	LastRangeEnd       int
	DurationMS         int
	FailureReason      string
}

type runtimeSnapshot struct {
	Browser     model.BrowserInstance
	RunSummary  model.CollectionRunSummary
	Progress    model.CollectionProgress
	CurrentUser managedProfileCurrentUser
	Resolutions []targetResolutionSnapshot
	Attempts    []channelAttemptSnapshot
}

type HistoryAccountSummary struct {
	AccountCount        int
	DeviceCount         int
	LatestAccountID     string
	LatestAccountLabel  string
	LatestDeviceID      string
}

type targetResolutionSnapshot struct {
	ObservedAt                      string `json:"observed_at"`
	GuildID                         string `json:"guild_id"`
	GuildName                       string `json:"guild_name"`
	CandidateTotal                  int    `json:"candidate_total"`
	EligibleTotal                   int    `json:"eligible_total"`
	FilteredNonTextCount            int    `json:"filtered_non_text_count"`
	FilteredNonPrimaryPositionCount int    `json:"filtered_non_primary_position_count"`
	FilteredStaticPermissionCount   int    `json:"filtered_static_permission_count"`
	ProbeAttemptCount               int    `json:"probe_attempt_count"`
	ProbeSuccessCount               int    `json:"probe_success_count"`
	ProbeSuccessChannelID           string `json:"probe_success_channel_id"`
	SelectedChannelID               string `json:"selected_channel_id"`
	SelectedChannelName             string `json:"selected_channel_name"`
	SelectedByRulesChannel          bool   `json:"selected_by_rules_channel"`
	UsedGuildChannelsList           bool   `json:"used_guild_channels_list"`
	ResolutionTimeoutMS             int    `json:"resolution_timeout_ms"`
	Status                          string `json:"status"`
}

type channelAttemptSnapshot struct {
	ObservedAt         string `json:"observed_at"`
	Source             string `json:"source"`
	GuildID            string `json:"guild_id"`
	ChannelID          string `json:"channel_id"`
	ChannelName        string `json:"channel_name"`
	QueueIndex         int    `json:"queue_index"`
	QueueTotal         int    `json:"queue_total"`
	Attempt            int    `json:"attempt"`
	Result             string `json:"result"`
	FirstValidSignalAt string `json:"first_valid_signal_at"`
	MembersObserved    int    `json:"members_observed"`
	MemberPages        int    `json:"member_pages"`
	MaintenanceCount   int    `json:"maintenance_count"`
	StallCount         int    `json:"stall_count"`
	LastRangeStart     int    `json:"last_range_start"`
	LastRangeEnd       int    `json:"last_range_end"`
	DurationMS         int    `json:"duration_ms"`
	FailureReason      string `json:"failure_reason"`
}

func NewHistoryIndex(path string) (*HistoryIndex, error) {
	cleanPath := filepath.Clean(path)
	if err := os.MkdirAll(filepath.Dir(cleanPath), 0o755); err != nil {
		return nil, fmt.Errorf("create history dir %s: %w", filepath.Dir(cleanPath), err)
	}

	db, err := sql.Open("sqlite3", cleanPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", cleanPath, err)
	}
	db.SetMaxOpenConns(1)

	index := &HistoryIndex{
		path: cleanPath,
		db:   db,
	}
	if err := index.init(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return index, nil
}

func (h *HistoryIndex) Path() string {
	if h == nil {
		return ""
	}
	return h.path
}

func (h *HistoryIndex) Close() error {
	if h == nil || h.db == nil {
		return nil
	}
	return h.db.Close()
}

func (h *HistoryIndex) IndexRuntime(ctx context.Context, runtimeRoot string) (string, error) {
	if h == nil || h.db == nil {
		return "", fmt.Errorf("history index is not initialized")
	}

	snapshot, err := loadRuntimeSnapshot(runtimeRoot)
	if err != nil {
		return "", err
	}

	runID := deriveRunID(snapshot.RunSummary, snapshot.Progress, runtimeRoot)
	identity := deriveRuntimeIdentity(runtimeRoot, managedProfileRuntimeData{
		Browser:     snapshot.Browser,
		Progress:    snapshot.Progress,
		RunSummary:  snapshot.RunSummary,
		CurrentUser: snapshot.CurrentUser,
	}, nil)
	indexedAt := time.Now().UTC().Format(time.RFC3339Nano)

	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("begin history transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if err := upsertRunRecord(tx, runID, runtimeRoot, snapshot, indexedAt); err != nil {
		return "", err
	}
	if err := replaceGuildResults(tx, runID, identity, snapshot.Resolutions); err != nil {
		return "", err
	}
	if err := replaceChannelAttempts(tx, runID, identity, snapshot.Attempts); err != nil {
		return "", err
	}

	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit history transaction: %w", err)
	}
	return runID, nil
}

func (h *HistoryIndex) ListRuns(ctx context.Context, limit int) ([]RunRecord, error) {
	if h == nil || h.db == nil {
		return nil, fmt.Errorf("history index is not initialized")
	}
	if limit <= 0 {
		limit = 20
	}

	rows, err := h.db.QueryContext(ctx, `
		SELECT
			device_id,
			account_identity_id,
			account_session_id,
			account_label,
			run_id,
			runtime_root,
			started_at,
			updated_at,
			finished_at,
			running,
			run_status,
			observation_mode,
			guild_total,
			guild_completed,
			guild_skipped,
			guild_failed,
			channel_total,
			channel_attempted,
			channel_completed,
			channel_failed,
			recovery_count,
			member_pages_confirmed,
			maintenance_packets_seen,
			tail_pages_confirmed,
			current_phase,
			current_guild_id,
			current_guild_name,
			current_channel_id,
			current_channel_name,
			last_error,
			indexed_at
		FROM runs
		ORDER BY indexed_at DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("query runs: %w", err)
	}
	defer rows.Close()

	var records []RunRecord
	for rows.Next() {
		var (
			record          RunRecord
			running         int
			observationMode int
		)
		if err := rows.Scan(
			&record.DeviceID,
			&record.AccountIdentityID,
			&record.AccountSessionID,
			&record.AccountLabel,
			&record.RunID,
			&record.RuntimeRoot,
			&record.StartedAt,
			&record.UpdatedAt,
			&record.FinishedAt,
			&running,
			&record.RunStatus,
			&observationMode,
			&record.GuildTotal,
			&record.GuildCompleted,
			&record.GuildSkipped,
			&record.GuildFailed,
			&record.ChannelTotal,
			&record.ChannelAttempted,
			&record.ChannelCompleted,
			&record.ChannelFailed,
			&record.RecoveryCount,
			&record.MemberPagesConfirmed,
			&record.MaintenancePacketsSeen,
			&record.TailPagesConfirmed,
			&record.CurrentPhase,
			&record.CurrentGuildID,
			&record.CurrentGuildName,
			&record.CurrentChannelID,
			&record.CurrentChannelName,
			&record.LastError,
			&record.IndexedAt,
		); err != nil {
			return nil, fmt.Errorf("scan run record: %w", err)
		}
		record.Running = running == 1
		record.ObservationMode = observationMode == 1
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate run records: %w", err)
	}
	return records, nil
}

func (h *HistoryIndex) CountRuns(ctx context.Context) (int, error) {
	if h == nil || h.db == nil {
		return 0, fmt.Errorf("history index is not initialized")
	}

	var count int
	if err := h.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM runs`).Scan(&count); err != nil {
		return 0, fmt.Errorf("count runs: %w", err)
	}
	return count, nil
}

func (h *HistoryIndex) AccountSummary(ctx context.Context) (HistoryAccountSummary, error) {
	if h == nil || h.db == nil {
		return HistoryAccountSummary{}, fmt.Errorf("history index is not initialized")
	}

	summary := HistoryAccountSummary{}
	if err := h.db.QueryRowContext(ctx, `
		SELECT COUNT(DISTINCT NULLIF(account_identity_id, '')) FROM runs
	`).Scan(&summary.AccountCount); err != nil {
		return summary, fmt.Errorf("count indexed accounts: %w", err)
	}
	if err := h.db.QueryRowContext(ctx, `
		SELECT COUNT(DISTINCT NULLIF(device_id, '')) FROM runs
	`).Scan(&summary.DeviceCount); err != nil {
		return summary, fmt.Errorf("count indexed devices: %w", err)
	}

	row := h.db.QueryRowContext(ctx, `
		SELECT
			account_identity_id,
			account_label,
			device_id
		FROM runs
		ORDER BY indexed_at DESC
		LIMIT 1
	`)
	if err := row.Scan(&summary.LatestAccountID, &summary.LatestAccountLabel, &summary.LatestDeviceID); err != nil && err != sql.ErrNoRows {
		return summary, fmt.Errorf("query latest indexed account: %w", err)
	}
	return summary, nil
}

func (h *HistoryIndex) ListGuildResults(ctx context.Context, runID string) ([]GuildResultRecord, error) {
	if h == nil || h.db == nil {
		return nil, fmt.Errorf("history index is not initialized")
	}

	rows, err := h.db.QueryContext(ctx, `
		SELECT
			device_id,
			account_identity_id,
			account_session_id,
			run_id,
			guild_id,
			guild_name,
			observed_at,
			candidate_total,
			eligible_total,
			filtered_non_text_count,
			filtered_non_primary_position_count,
			filtered_static_permission_count,
			probe_attempt_count,
			probe_success_count,
			probe_success_channel_id,
			selected_channel_id,
			selected_channel_name,
			selected_by_rules_channel,
			used_guild_channels_list,
			resolution_timeout_ms,
			status
		FROM guild_results
		WHERE run_id = ?
		ORDER BY observed_at DESC, guild_id ASC
	`, runID)
	if err != nil {
		return nil, fmt.Errorf("query guild results: %w", err)
	}
	defer rows.Close()

	var records []GuildResultRecord
	for rows.Next() {
		var (
			record                GuildResultRecord
			selectedByRules       int
			usedGuildChannelsList int
		)
		if err := rows.Scan(
			&record.DeviceID,
			&record.AccountIdentityID,
			&record.AccountSessionID,
			&record.RunID,
			&record.GuildID,
			&record.GuildName,
			&record.ObservedAt,
			&record.CandidateTotal,
			&record.EligibleTotal,
			&record.FilteredNonTextCount,
			&record.FilteredNonPrimaryPositionCount,
			&record.FilteredStaticPermissionCount,
			&record.ProbeAttemptCount,
			&record.ProbeSuccessCount,
			&record.ProbeSuccessChannelID,
			&record.SelectedChannelID,
			&record.SelectedChannelName,
			&selectedByRules,
			&usedGuildChannelsList,
			&record.ResolutionTimeoutMS,
			&record.Status,
		); err != nil {
			return nil, fmt.Errorf("scan guild result: %w", err)
		}
		record.SelectedByRulesChannel = selectedByRules == 1
		record.UsedGuildChannelsList = usedGuildChannelsList == 1
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate guild results: %w", err)
	}
	return records, nil
}

func (h *HistoryIndex) ListChannelAttempts(ctx context.Context, runID string, guildID string) ([]ChannelAttemptRecord, error) {
	if h == nil || h.db == nil {
		return nil, fmt.Errorf("history index is not initialized")
	}

	var (
		rows *sql.Rows
		err  error
	)
	if strings.TrimSpace(guildID) == "" {
		rows, err = h.db.QueryContext(ctx, `
			SELECT
				device_id,
				account_identity_id,
				account_session_id,
				run_id,
				guild_id,
				channel_id,
				observed_at,
				source,
				channel_name,
				queue_index,
				queue_total,
				attempt,
				result,
				first_valid_signal_at,
				members_observed,
				member_pages,
				maintenance_count,
				stall_count,
				last_range_start,
				last_range_end,
				duration_ms,
				failure_reason
			FROM channel_attempts
			WHERE run_id = ?
			ORDER BY observed_at DESC, guild_id ASC, channel_id ASC
		`, runID)
	} else {
		rows, err = h.db.QueryContext(ctx, `
			SELECT
				device_id,
				account_identity_id,
				account_session_id,
				run_id,
				guild_id,
				channel_id,
				observed_at,
				source,
				channel_name,
				queue_index,
				queue_total,
				attempt,
				result,
				first_valid_signal_at,
				members_observed,
				member_pages,
				maintenance_count,
				stall_count,
				last_range_start,
				last_range_end,
				duration_ms,
				failure_reason
			FROM channel_attempts
			WHERE run_id = ? AND guild_id = ?
			ORDER BY observed_at DESC, channel_id ASC
		`, runID, guildID)
	}
	if err != nil {
		return nil, fmt.Errorf("query channel attempts: %w", err)
	}
	defer rows.Close()

	var records []ChannelAttemptRecord
	for rows.Next() {
		var record ChannelAttemptRecord
		if err := rows.Scan(
			&record.DeviceID,
			&record.AccountIdentityID,
			&record.AccountSessionID,
			&record.RunID,
			&record.GuildID,
			&record.ChannelID,
			&record.ObservedAt,
			&record.Source,
			&record.ChannelName,
			&record.QueueIndex,
			&record.QueueTotal,
			&record.Attempt,
			&record.Result,
			&record.FirstValidSignalAt,
			&record.MembersObserved,
			&record.MemberPages,
			&record.MaintenanceCount,
			&record.StallCount,
			&record.LastRangeStart,
			&record.LastRangeEnd,
			&record.DurationMS,
			&record.FailureReason,
		); err != nil {
			return nil, fmt.Errorf("scan channel attempt: %w", err)
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate channel attempts: %w", err)
	}
	return records, nil
}

func (h *HistoryIndex) init() error {
	if h == nil || h.db == nil {
		return fmt.Errorf("history index is not initialized")
	}

	statements := []string{
		`PRAGMA journal_mode = WAL;`,
		`PRAGMA foreign_keys = ON;`,
		`CREATE TABLE IF NOT EXISTS runs (
			run_id TEXT PRIMARY KEY,
			device_id TEXT NOT NULL DEFAULT '',
			account_identity_id TEXT NOT NULL DEFAULT '',
			account_session_id TEXT NOT NULL DEFAULT '',
			account_label TEXT NOT NULL DEFAULT '',
			runtime_root TEXT NOT NULL,
			started_at TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL DEFAULT '',
			finished_at TEXT NOT NULL DEFAULT '',
			running INTEGER NOT NULL DEFAULT 0,
			run_status TEXT NOT NULL DEFAULT '',
			observation_mode INTEGER NOT NULL DEFAULT 0,
			guild_total INTEGER NOT NULL DEFAULT 0,
			guild_completed INTEGER NOT NULL DEFAULT 0,
			guild_skipped INTEGER NOT NULL DEFAULT 0,
			guild_failed INTEGER NOT NULL DEFAULT 0,
			channel_total INTEGER NOT NULL DEFAULT 0,
			channel_attempted INTEGER NOT NULL DEFAULT 0,
			channel_completed INTEGER NOT NULL DEFAULT 0,
			channel_failed INTEGER NOT NULL DEFAULT 0,
			recovery_count INTEGER NOT NULL DEFAULT 0,
			member_pages_confirmed INTEGER NOT NULL DEFAULT 0,
			maintenance_packets_seen INTEGER NOT NULL DEFAULT 0,
			tail_pages_confirmed INTEGER NOT NULL DEFAULT 0,
			current_phase TEXT NOT NULL DEFAULT '',
			current_guild_id TEXT NOT NULL DEFAULT '',
			current_guild_name TEXT NOT NULL DEFAULT '',
			current_channel_id TEXT NOT NULL DEFAULT '',
			current_channel_name TEXT NOT NULL DEFAULT '',
			last_error TEXT NOT NULL DEFAULT '',
			indexed_at TEXT NOT NULL DEFAULT ''
		);`,
		`CREATE TABLE IF NOT EXISTS guild_results (
			device_id TEXT NOT NULL DEFAULT '',
			account_identity_id TEXT NOT NULL DEFAULT '',
			account_session_id TEXT NOT NULL DEFAULT '',
			run_id TEXT NOT NULL,
			guild_id TEXT NOT NULL,
			guild_name TEXT NOT NULL DEFAULT '',
			observed_at TEXT NOT NULL DEFAULT '',
			candidate_total INTEGER NOT NULL DEFAULT 0,
			eligible_total INTEGER NOT NULL DEFAULT 0,
			filtered_non_text_count INTEGER NOT NULL DEFAULT 0,
			filtered_non_primary_position_count INTEGER NOT NULL DEFAULT 0,
			filtered_static_permission_count INTEGER NOT NULL DEFAULT 0,
			probe_attempt_count INTEGER NOT NULL DEFAULT 0,
			probe_success_count INTEGER NOT NULL DEFAULT 0,
			probe_success_channel_id TEXT NOT NULL DEFAULT '',
			selected_channel_id TEXT NOT NULL DEFAULT '',
			selected_channel_name TEXT NOT NULL DEFAULT '',
			selected_by_rules_channel INTEGER NOT NULL DEFAULT 0,
			used_guild_channels_list INTEGER NOT NULL DEFAULT 0,
			resolution_timeout_ms INTEGER NOT NULL DEFAULT 0,
			status TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (run_id, guild_id),
			FOREIGN KEY (run_id) REFERENCES runs(run_id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS channel_attempts (
			device_id TEXT NOT NULL DEFAULT '',
			account_identity_id TEXT NOT NULL DEFAULT '',
			account_session_id TEXT NOT NULL DEFAULT '',
			run_id TEXT NOT NULL,
			guild_id TEXT NOT NULL,
			channel_id TEXT NOT NULL,
			observed_at TEXT NOT NULL,
			source TEXT NOT NULL DEFAULT '',
			channel_name TEXT NOT NULL DEFAULT '',
			queue_index INTEGER NOT NULL DEFAULT 0,
			queue_total INTEGER NOT NULL DEFAULT 0,
			attempt INTEGER NOT NULL DEFAULT 0,
			result TEXT NOT NULL DEFAULT '',
			first_valid_signal_at TEXT NOT NULL DEFAULT '',
			members_observed INTEGER NOT NULL DEFAULT 0,
			member_pages INTEGER NOT NULL DEFAULT 0,
			maintenance_count INTEGER NOT NULL DEFAULT 0,
			stall_count INTEGER NOT NULL DEFAULT 0,
			last_range_start INTEGER NOT NULL DEFAULT 0,
			last_range_end INTEGER NOT NULL DEFAULT 0,
			duration_ms INTEGER NOT NULL DEFAULT 0,
			failure_reason TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (run_id, guild_id, channel_id, attempt, observed_at),
			FOREIGN KEY (run_id) REFERENCES runs(run_id) ON DELETE CASCADE
		);`,
		`CREATE INDEX IF NOT EXISTS idx_guild_results_run_id ON guild_results(run_id);`,
		`CREATE INDEX IF NOT EXISTS idx_channel_attempts_run_guild ON channel_attempts(run_id, guild_id);`,
		`CREATE INDEX IF NOT EXISTS idx_runs_account_identity ON runs(account_identity_id, indexed_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_runs_device_id ON runs(device_id, indexed_at DESC);`,
	}

	for _, statement := range statements {
		if _, err := h.db.Exec(statement); err != nil {
			return fmt.Errorf("initialize history index: %w", err)
		}
	}
	if err := h.ensureRunSchema(); err != nil {
		return err
	}
	return nil
}

func (h *HistoryIndex) ensureRunSchema() error {
	migrations := []struct {
		table  string
		column string
		ddl    string
	}{
		{table: "runs", column: "device_id", ddl: `ALTER TABLE runs ADD COLUMN device_id TEXT NOT NULL DEFAULT ''`},
		{table: "runs", column: "account_identity_id", ddl: `ALTER TABLE runs ADD COLUMN account_identity_id TEXT NOT NULL DEFAULT ''`},
		{table: "runs", column: "account_session_id", ddl: `ALTER TABLE runs ADD COLUMN account_session_id TEXT NOT NULL DEFAULT ''`},
		{table: "runs", column: "account_label", ddl: `ALTER TABLE runs ADD COLUMN account_label TEXT NOT NULL DEFAULT ''`},
		{table: "guild_results", column: "device_id", ddl: `ALTER TABLE guild_results ADD COLUMN device_id TEXT NOT NULL DEFAULT ''`},
		{table: "guild_results", column: "account_identity_id", ddl: `ALTER TABLE guild_results ADD COLUMN account_identity_id TEXT NOT NULL DEFAULT ''`},
		{table: "guild_results", column: "account_session_id", ddl: `ALTER TABLE guild_results ADD COLUMN account_session_id TEXT NOT NULL DEFAULT ''`},
		{table: "channel_attempts", column: "device_id", ddl: `ALTER TABLE channel_attempts ADD COLUMN device_id TEXT NOT NULL DEFAULT ''`},
		{table: "channel_attempts", column: "account_identity_id", ddl: `ALTER TABLE channel_attempts ADD COLUMN account_identity_id TEXT NOT NULL DEFAULT ''`},
		{table: "channel_attempts", column: "account_session_id", ddl: `ALTER TABLE channel_attempts ADD COLUMN account_session_id TEXT NOT NULL DEFAULT ''`},
	}

	for _, migration := range migrations {
		exists, err := h.tableColumnExists(migration.table, migration.column)
		if err != nil {
			return fmt.Errorf("inspect history schema %s.%s: %w", migration.table, migration.column, err)
		}
		if exists {
			continue
		}
		if _, err := h.db.Exec(migration.ddl); err != nil {
			return fmt.Errorf("migrate history schema %s.%s: %w", migration.table, migration.column, err)
		}
	}
	return nil
}

func (h *HistoryIndex) tableColumnExists(table string, column string) (bool, error) {
	rows, err := h.db.Query(fmt.Sprintf(`PRAGMA table_info(%s)`, table))
	if err != nil {
		return false, err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			cid        int
			name       string
			dataType   string
			notNull    int
			defaultVal sql.NullString
			primaryKey int
		)
		if err := rows.Scan(&cid, &name, &dataType, &notNull, &defaultVal, &primaryKey); err != nil {
			return false, err
		}
		if strings.EqualFold(name, column) {
			return true, nil
		}
	}
	return false, rows.Err()
}

func upsertRunRecord(tx *sql.Tx, runID string, runtimeRoot string, snapshot runtimeSnapshot, indexedAt string) error {
	identity := deriveRuntimeIdentity(runtimeRoot, managedProfileRuntimeData{
		Browser:     snapshot.Browser,
		Progress:    snapshot.Progress,
		RunSummary:  snapshot.RunSummary,
		CurrentUser: snapshot.CurrentUser,
	}, nil)

	_, err := tx.Exec(`
		INSERT INTO runs (
			run_id,
			device_id,
			account_identity_id,
			account_session_id,
			account_label,
			runtime_root,
			started_at,
			updated_at,
			finished_at,
			running,
			run_status,
			observation_mode,
			guild_total,
			guild_completed,
			guild_skipped,
			guild_failed,
			channel_total,
			channel_attempted,
			channel_completed,
			channel_failed,
			recovery_count,
			member_pages_confirmed,
			maintenance_packets_seen,
			tail_pages_confirmed,
			current_phase,
			current_guild_id,
			current_guild_name,
			current_channel_id,
			current_channel_name,
			last_error,
			indexed_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(run_id) DO UPDATE SET
			device_id = excluded.device_id,
			account_identity_id = excluded.account_identity_id,
			account_session_id = excluded.account_session_id,
			account_label = excluded.account_label,
			runtime_root = excluded.runtime_root,
			started_at = excluded.started_at,
			updated_at = excluded.updated_at,
			finished_at = excluded.finished_at,
			running = excluded.running,
			run_status = excluded.run_status,
			observation_mode = excluded.observation_mode,
			guild_total = excluded.guild_total,
			guild_completed = excluded.guild_completed,
			guild_skipped = excluded.guild_skipped,
			guild_failed = excluded.guild_failed,
			channel_total = excluded.channel_total,
			channel_attempted = excluded.channel_attempted,
			channel_completed = excluded.channel_completed,
			channel_failed = excluded.channel_failed,
			recovery_count = excluded.recovery_count,
			member_pages_confirmed = excluded.member_pages_confirmed,
			maintenance_packets_seen = excluded.maintenance_packets_seen,
			tail_pages_confirmed = excluded.tail_pages_confirmed,
			current_phase = excluded.current_phase,
			current_guild_id = excluded.current_guild_id,
			current_guild_name = excluded.current_guild_name,
			current_channel_id = excluded.current_channel_id,
			current_channel_name = excluded.current_channel_name,
			last_error = excluded.last_error,
			indexed_at = excluded.indexed_at
	`,
		runID,
		identity.DeviceID,
		identity.AccountIdentityID,
		identity.AccountSessionID,
		identity.AccountLabel,
		filepath.Clean(runtimeRoot),
		snapshot.RunSummary.StartedAt,
		snapshot.RunSummary.UpdatedAt.Format(time.RFC3339Nano),
		snapshot.RunSummary.FinishedAt,
		boolToInt(snapshot.RunSummary.Running),
		snapshot.Progress.RunStatus,
		boolToInt(snapshot.Progress.ObservationMode),
		snapshot.RunSummary.GuildTotal,
		snapshot.RunSummary.GuildCompleted,
		snapshot.RunSummary.GuildSkipped,
		snapshot.RunSummary.GuildFailed,
		snapshot.RunSummary.ChannelTotal,
		snapshot.RunSummary.ChannelAttempted,
		snapshot.RunSummary.ChannelCompleted,
		snapshot.RunSummary.ChannelFailed,
		snapshot.RunSummary.RecoveryCount,
		snapshot.RunSummary.MemberPagesConfirmed,
		snapshot.RunSummary.MaintenancePacketsSeen,
		snapshot.RunSummary.TailPagesConfirmed,
		snapshot.Progress.Phase,
		snapshot.Progress.CurrentGuildID,
		snapshot.Progress.CurrentGuildName,
		snapshot.Progress.CurrentChildID,
		snapshot.Progress.CurrentChildName,
		firstNonEmpty(snapshot.Progress.LastError, snapshot.RunSummary.LastError),
		indexedAt,
	)
	if err != nil {
		return fmt.Errorf("upsert run record: %w", err)
	}
	return nil
}

func replaceGuildResults(tx *sql.Tx, runID string, identity runtimeIdentity, resolutions []targetResolutionSnapshot) error {
	if _, err := tx.Exec(`DELETE FROM guild_results WHERE run_id = ?`, runID); err != nil {
		return fmt.Errorf("clear guild results: %w", err)
	}

	stmt, err := tx.Prepare(`
		INSERT INTO guild_results (
			device_id,
			account_identity_id,
			account_session_id,
			run_id,
			guild_id,
			guild_name,
			observed_at,
			candidate_total,
			eligible_total,
			filtered_non_text_count,
			filtered_non_primary_position_count,
			filtered_static_permission_count,
			probe_attempt_count,
			probe_success_count,
			probe_success_channel_id,
			selected_channel_id,
			selected_channel_name,
			selected_by_rules_channel,
			used_guild_channels_list,
			resolution_timeout_ms,
			status
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return fmt.Errorf("prepare guild insert: %w", err)
	}
	defer stmt.Close()

	for _, resolution := range dedupeGuildResolutionSnapshots(resolutions) {
		if _, err := stmt.Exec(
			identity.DeviceID,
			identity.AccountIdentityID,
			identity.AccountSessionID,
			runID,
			resolution.GuildID,
			resolution.GuildName,
			resolution.ObservedAt,
			resolution.CandidateTotal,
			resolution.EligibleTotal,
			resolution.FilteredNonTextCount,
			resolution.FilteredNonPrimaryPositionCount,
			resolution.FilteredStaticPermissionCount,
			resolution.ProbeAttemptCount,
			resolution.ProbeSuccessCount,
			resolution.ProbeSuccessChannelID,
			resolution.SelectedChannelID,
			resolution.SelectedChannelName,
			boolToInt(resolution.SelectedByRulesChannel),
			boolToInt(resolution.UsedGuildChannelsList),
			resolution.ResolutionTimeoutMS,
			resolution.Status,
		); err != nil {
			return fmt.Errorf("insert guild result %s: %w", resolution.GuildID, err)
		}
	}
	return nil
}

func replaceChannelAttempts(tx *sql.Tx, runID string, identity runtimeIdentity, attempts []channelAttemptSnapshot) error {
	if _, err := tx.Exec(`DELETE FROM channel_attempts WHERE run_id = ?`, runID); err != nil {
		return fmt.Errorf("clear channel attempts: %w", err)
	}

	stmt, err := tx.Prepare(`
		INSERT INTO channel_attempts (
			device_id,
			account_identity_id,
			account_session_id,
			run_id,
			guild_id,
			channel_id,
			observed_at,
			source,
			channel_name,
			queue_index,
			queue_total,
			attempt,
			result,
			first_valid_signal_at,
			members_observed,
			member_pages,
			maintenance_count,
			stall_count,
			last_range_start,
			last_range_end,
			duration_ms,
			failure_reason
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return fmt.Errorf("prepare channel insert: %w", err)
	}
	defer stmt.Close()

	for _, attempt := range attempts {
		if _, err := stmt.Exec(
			identity.DeviceID,
			identity.AccountIdentityID,
			identity.AccountSessionID,
			runID,
			attempt.GuildID,
			attempt.ChannelID,
			attempt.ObservedAt,
			attempt.Source,
			attempt.ChannelName,
			attempt.QueueIndex,
			attempt.QueueTotal,
			attempt.Attempt,
			attempt.Result,
			attempt.FirstValidSignalAt,
			attempt.MembersObserved,
			attempt.MemberPages,
			attempt.MaintenanceCount,
			attempt.StallCount,
			attempt.LastRangeStart,
			attempt.LastRangeEnd,
			attempt.DurationMS,
			attempt.FailureReason,
		); err != nil {
			return fmt.Errorf("insert channel attempt %s/%s: %w", attempt.GuildID, attempt.ChannelID, err)
		}
	}
	return nil
}

func loadRuntimeSnapshot(runtimeRoot string) (runtimeSnapshot, error) {
	root := filepath.Clean(runtimeRoot)

	browser, err := readJSONFile[model.BrowserInstance](filepath.Join(root, "browser-instance.json"))
	if err != nil {
		browser = model.BrowserInstance{}
	}
	runSummary, err := readJSONFile[model.CollectionRunSummary](filepath.Join(root, "run-summary.json"))
	if err != nil {
		return runtimeSnapshot{}, fmt.Errorf("load run summary: %w", err)
	}
	progress, err := readJSONFile[model.CollectionProgress](filepath.Join(root, "collection-progress.json"))
	if err != nil {
		return runtimeSnapshot{}, fmt.Errorf("load collection progress: %w", err)
	}
	resolutions, err := readNDJSONFile[targetResolutionSnapshot](filepath.Join(root, "collection-target-resolution.ndjson"))
	if err != nil {
		return runtimeSnapshot{}, fmt.Errorf("load target resolutions: %w", err)
	}
	attempts, err := readNDJSONFile[channelAttemptSnapshot](filepath.Join(root, "collection-channel-attempts.ndjson"))
	if err != nil {
		return runtimeSnapshot{}, fmt.Errorf("load channel attempts: %w", err)
	}
	currentUser, err := readJSONFile[managedProfileCurrentUser](filepath.Join(root, "current-user.json"))
	if err != nil {
		currentUser = managedProfileCurrentUser{}
	}

	return runtimeSnapshot{
		Browser:     browser,
		RunSummary:  runSummary,
		Progress:    progress,
		CurrentUser: currentUser,
		Resolutions: resolutions,
		Attempts:    attempts,
	}, nil
}

func readJSONFile[T any](path string) (T, error) {
	var zero T

	data, err := os.ReadFile(path)
	if err != nil {
		return zero, fmt.Errorf("read %s: %w", path, err)
	}
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		return zero, fmt.Errorf("parse %s: %w", path, err)
	}
	return value, nil
}

func readNDJSONFile[T any](path string) ([]T, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	sanitized, validCount, _ := sanitizeNDJSON(string(data))
	if validCount == 0 {
		return nil, nil
	}

	lines := strings.Split(sanitized, "\n")
	values := make([]T, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		var value T
		if err := json.Unmarshal([]byte(trimmed), &value); err != nil {
			continue
		}
		values = append(values, value)
	}
	return values, nil
}

func deriveRunID(summary model.CollectionRunSummary, progress model.CollectionProgress, runtimeRoot string) string {
	for _, candidate := range []string{summary.StartedAt, summary.FinishedAt} {
		if id := runIDFromTimestamp(candidate); id != "" {
			return id
		}
	}
	if !summary.UpdatedAt.IsZero() {
		return "run_" + summary.UpdatedAt.UTC().Format("20060102T150405.000000000Z")
	}
	if !progress.UpdatedAt.IsZero() {
		return "run_" + progress.UpdatedAt.UTC().Format("20060102T150405.000000000Z")
	}
	return "run_" + sanitizeIdentifier(filepath.Base(runtimeRoot))
}

func runIDFromTimestamp(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}
	formats := []string{time.RFC3339Nano, time.RFC3339}
	for _, format := range formats {
		if parsed, err := time.Parse(format, trimmed); err == nil {
			return "run_" + parsed.UTC().Format("20060102T150405.000000000Z")
		}
	}
	return "run_" + sanitizeIdentifier(trimmed)
}

func sanitizeIdentifier(value string) string {
	replacer := strings.NewReplacer(
		":", "",
		" ", "_",
		"/", "_",
		"\\", "_",
		"+", "_",
		".", "_",
	)
	return replacer.Replace(strings.TrimSpace(value))
}

func boolToInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func dedupeGuildResolutionSnapshots(resolutions []targetResolutionSnapshot) []targetResolutionSnapshot {
	if len(resolutions) <= 1 {
		return resolutions
	}

	latestByGuild := make(map[string]targetResolutionSnapshot, len(resolutions))
	for _, resolution := range resolutions {
		guildID := strings.TrimSpace(resolution.GuildID)
		if guildID == "" {
			continue
		}

		current, exists := latestByGuild[guildID]
		if !exists || resolution.ObservedAt >= current.ObservedAt {
			latestByGuild[guildID] = resolution
		}
	}

	deduped := make([]targetResolutionSnapshot, 0, len(latestByGuild))
	for _, resolution := range latestByGuild {
		deduped = append(deduped, resolution)
	}

	sort.Slice(deduped, func(i, j int) bool {
		if deduped[i].ObservedAt == deduped[j].ObservedAt {
			return deduped[i].GuildID < deduped[j].GuildID
		}
		return deduped[i].ObservedAt > deduped[j].ObservedAt
	})

	return deduped
}
