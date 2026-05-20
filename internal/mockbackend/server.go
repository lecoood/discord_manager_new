package mockbackend

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"discord_manager/internal/logging"
	"discord_manager/internal/model"
)

type Server struct {
	cfg    *Config
	logger *logging.Logger

	httpServer *http.Server

	mu            sync.RWMutex
	sessions      map[string]sessionRecord
	latestUploads latestUploads
}

type sessionRecord struct {
	AccessToken string    `json:"accessToken"`
	MemberID    string    `json:"memberId"`
	Username    string    `json:"username"`
	DeviceCode  string    `json:"deviceCode,omitempty"`
	IssuedAt    time.Time `json:"issuedAt"`
	ExpiresAt   time.Time `json:"expiresAt"`
}

type latestUploads struct {
	LastAnchor      *uploadMeta `json:"lastAnchor,omitempty"`
	LastMemberBatch *uploadMeta `json:"lastMemberBatch,omitempty"`
}

type uploadMeta struct {
	ID         string    `json:"id"`
	MemberID   string    `json:"memberId"`
	Count      int       `json:"count,omitempty"`
	Path       string    `json:"path"`
	ReceivedAt time.Time `json:"receivedAt"`
}

type loginRequest struct {
	Username   string `json:"username"`
	Password   string `json:"password"`
	DeviceCode string `json:"deviceCode"`
}

type anchorUploadRequest struct {
	MemberID string             `json:"memberId"`
	Record   model.AnchorRecord `json:"record"`
}

type memberBatchUploadRequest struct {
	MemberID string                  `json:"memberId"`
	Items    []model.CollectedMember `json:"items"`
}

type responseEnvelope struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

type persistedAnchorUpload struct {
	ID         string             `json:"id"`
	MemberID   string             `json:"memberId"`
	ReceivedAt time.Time          `json:"receivedAt"`
	RemoteAddr string             `json:"remoteAddr"`
	Record     model.AnchorRecord `json:"record"`
	Header     http.Header        `json:"header,omitempty"`
}

type persistedMemberBatch struct {
	ID         string                  `json:"id"`
	MemberID   string                  `json:"memberId"`
	Count      int                     `json:"count"`
	ReceivedAt time.Time               `json:"receivedAt"`
	RemoteAddr string                  `json:"remoteAddr"`
	Items      []model.CollectedMember `json:"items"`
	Header     http.Header             `json:"header,omitempty"`
}

type auditRecord struct {
	Time       time.Time `json:"time"`
	Method     string    `json:"method"`
	Path       string    `json:"path"`
	RemoteAddr string    `json:"remoteAddr"`
	RequestID  string    `json:"requestId,omitempty"`
	Username   string    `json:"username,omitempty"`
	MemberID   string    `json:"memberId,omitempty"`
	StatusCode int       `json:"statusCode"`
	Count      int       `json:"count,omitempty"`
	Message    string    `json:"message,omitempty"`
}

func NewServer(cfg *Config, logger *logging.Logger) *Server {
	return &Server{
		cfg:      cfg,
		logger:   logger,
		sessions: make(map[string]sessionRecord),
	}
}

func (s *Server) Run(ctx context.Context) error {
	if err := s.prepareStorage(); err != nil {
		return err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/health", s.handleHealth)
	mux.HandleFunc("/api/v1/auth/login", s.handleLogin)
	mux.HandleFunc("/api/v1/anchors", s.handleAnchors)
	mux.HandleFunc("/api/v1/members/batches", s.handleMemberBatches)
	mux.HandleFunc("/api/v1/debug/sessions", s.handleDebugSessions)
	mux.HandleFunc("/api/v1/debug/uploads/latest", s.handleDebugLatestUploads)

	s.httpServer = &http.Server{
		Addr:    s.cfg.Listen,
		Handler: mux,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), s.cfg.ShutdownTimeout())
		defer cancel()
		if err := s.httpServer.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.logger.Warn("mock_backend", "graceful shutdown failed", "error", err.Error())
		}
	}()

	s.logger.Info("mock_backend", "mock backend started", "listen", s.cfg.Listen, "storage_root", s.cfg.Storage.Root)
	err := s.httpServer.ListenAndServe()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	s.logger.Info("mock_backend", "mock backend stopped")
	return nil
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.writeMethodNotAllowed(w)
		return
	}

	s.mu.RLock()
	sessionCount := len(s.sessions)
	s.mu.RUnlock()

	s.writeJSON(w, http.StatusOK, responseEnvelope{
		Code:    200,
		Message: "ok",
		Data: map[string]any{
			"status":       "ok",
			"sessionCount": sessionCount,
			"time":         time.Now().Format(time.RFC3339),
		},
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeMethodNotAllowed(w)
		return
	}

	var req loginRequest
	if err := decodeJSON(r.Body, &req); err != nil {
		s.writeError(w, http.StatusBadRequest, "invalid JSON body")
		_ = s.appendAudit(auditRecord{
			Time:       time.Now(),
			Method:     r.Method,
			Path:       r.URL.Path,
			RemoteAddr: r.RemoteAddr,
			StatusCode: http.StatusBadRequest,
			Message:    err.Error(),
		})
		return
	}

	if req.Username != s.cfg.Auth.Username || req.Password != s.cfg.Auth.Password {
		s.writeError(w, http.StatusUnauthorized, "invalid credentials")
		_ = s.appendAudit(auditRecord{
			Time:       time.Now(),
			Method:     r.Method,
			Path:       r.URL.Path,
			RemoteAddr: r.RemoteAddr,
			Username:   req.Username,
			StatusCode: http.StatusUnauthorized,
			Message:    "invalid credentials",
		})
		s.logger.Warn("mock_backend", "login rejected", "username", req.Username, "remote_addr", r.RemoteAddr)
		return
	}

	now := time.Now()
	session := sessionRecord{
		AccessToken: "bk_" + randomHex(20),
		MemberID:    memberIDFromUsername(req.Username),
		Username:    req.Username,
		DeviceCode:  req.DeviceCode,
		IssuedAt:    now,
		ExpiresAt:   now.Add(s.cfg.TokenTTL()),
	}

	s.mu.Lock()
	s.sessions[session.AccessToken] = session
	s.mu.Unlock()

	if err := s.persistSessions(); err != nil {
		s.writeError(w, http.StatusInternalServerError, "failed to persist session")
		s.logger.Error("mock_backend", "persist session failed", "error", err.Error())
		return
	}

	_ = s.appendAudit(auditRecord{
		Time:       now,
		Method:     r.Method,
		Path:       r.URL.Path,
		RemoteAddr: r.RemoteAddr,
		Username:   req.Username,
		MemberID:   session.MemberID,
		StatusCode: http.StatusOK,
		Message:    "login accepted",
	})

	s.writeJSON(w, http.StatusOK, responseEnvelope{
		Code:    200,
		Message: "ok",
		Data: map[string]any{
			"accessToken": session.AccessToken,
			"memberId":    session.MemberID,
			"expiresAt":   session.ExpiresAt.Format(time.RFC3339),
		},
	})
	s.logger.Info("mock_backend", "login accepted", "username", req.Username, "member_id", session.MemberID)
}

func (s *Server) handleAnchors(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeMethodNotAllowed(w)
		return
	}

	session, ok := s.authorize(w, r)
	if !ok {
		return
	}

	var req anchorUploadRequest
	if err := decodeJSON(r.Body, &req); err != nil {
		s.writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if strings.TrimSpace(req.MemberID) == "" || req.MemberID != session.MemberID {
		s.writeError(w, http.StatusForbidden, "memberId does not match session")
		return
	}

	now := time.Now()
	recordID := "anchor_" + randomHex(8)
	targetPath := filepath.Join(s.cfg.Storage.Root, "anchors", fmt.Sprintf("%s-%s.json", now.Format("20060102-150405.000000000"), recordID))
	payload := persistedAnchorUpload{
		ID:         recordID,
		MemberID:   req.MemberID,
		ReceivedAt: now,
		RemoteAddr: r.RemoteAddr,
		Record:     req.Record,
		Header:     r.Header.Clone(),
	}
	if err := writeJSONFile(targetPath, payload); err != nil {
		s.writeError(w, http.StatusInternalServerError, "failed to persist anchor upload")
		s.logger.Error("mock_backend", "persist anchor upload failed", "error", err.Error(), "path", targetPath)
		return
	}

	s.mu.Lock()
	s.latestUploads.LastAnchor = &uploadMeta{
		ID:         recordID,
		MemberID:   req.MemberID,
		Path:       targetPath,
		ReceivedAt: now,
	}
	s.mu.Unlock()

	_ = s.appendAudit(auditRecord{
		Time:       now,
		Method:     r.Method,
		Path:       r.URL.Path,
		RemoteAddr: r.RemoteAddr,
		RequestID:  recordID,
		MemberID:   req.MemberID,
		StatusCode: http.StatusOK,
		Message:    "anchor upload accepted",
	})

	s.writeJSON(w, http.StatusOK, responseEnvelope{
		Code:    200,
		Message: "ok",
		Data: map[string]any{
			"accepted": true,
			"recordId": recordID,
		},
	})
	s.logger.Info("mock_backend", "anchor upload accepted", "member_id", req.MemberID, "record_id", recordID)
}

func (s *Server) handleMemberBatches(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.writeMethodNotAllowed(w)
		return
	}

	session, ok := s.authorize(w, r)
	if !ok {
		return
	}

	var req memberBatchUploadRequest
	if err := decodeJSON(r.Body, &req); err != nil {
		s.writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if strings.TrimSpace(req.MemberID) == "" || req.MemberID != session.MemberID {
		s.writeError(w, http.StatusForbidden, "memberId does not match session")
		return
	}

	now := time.Now()
	batchID := "members_" + randomHex(8)
	targetPath := filepath.Join(s.cfg.Storage.Root, "member_batches", fmt.Sprintf("%s-%s.json", now.Format("20060102-150405.000000000"), batchID))
	payload := persistedMemberBatch{
		ID:         batchID,
		MemberID:   req.MemberID,
		Count:      len(req.Items),
		ReceivedAt: now,
		RemoteAddr: r.RemoteAddr,
		Items:      req.Items,
		Header:     r.Header.Clone(),
	}
	if err := writeJSONFile(targetPath, payload); err != nil {
		s.writeError(w, http.StatusInternalServerError, "failed to persist member batch")
		s.logger.Error("mock_backend", "persist member batch failed", "error", err.Error(), "path", targetPath)
		return
	}

	s.mu.Lock()
	s.latestUploads.LastMemberBatch = &uploadMeta{
		ID:         batchID,
		MemberID:   req.MemberID,
		Count:      len(req.Items),
		Path:       targetPath,
		ReceivedAt: now,
	}
	s.mu.Unlock()

	_ = s.appendAudit(auditRecord{
		Time:       now,
		Method:     r.Method,
		Path:       r.URL.Path,
		RemoteAddr: r.RemoteAddr,
		RequestID:  batchID,
		MemberID:   req.MemberID,
		StatusCode: http.StatusOK,
		Count:      len(req.Items),
		Message:    "member batch accepted",
	})

	s.writeJSON(w, http.StatusOK, responseEnvelope{
		Code:    200,
		Message: "ok",
		Data: map[string]any{
			"accepted": true,
			"batchId":  batchID,
			"count":    len(req.Items),
		},
	})
	s.logger.Info("mock_backend", "member batch accepted", "member_id", req.MemberID, "batch_id", batchID, "count", len(req.Items))
}

func (s *Server) handleDebugSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.writeMethodNotAllowed(w)
		return
	}

	s.writeJSON(w, http.StatusOK, responseEnvelope{
		Code:    200,
		Message: "ok",
		Data:    s.snapshotSessions(),
	})
}

func (s *Server) handleDebugLatestUploads(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.writeMethodNotAllowed(w)
		return
	}

	s.mu.RLock()
	debugState := s.latestUploads
	s.mu.RUnlock()

	s.writeJSON(w, http.StatusOK, responseEnvelope{
		Code:    200,
		Message: "ok",
		Data:    debugState,
	})
}

func (s *Server) authorize(w http.ResponseWriter, r *http.Request) (sessionRecord, bool) {
	authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
		s.writeError(w, http.StatusUnauthorized, "missing bearer token")
		return sessionRecord{}, false
	}
	accessToken := strings.TrimSpace(authHeader[len("Bearer "):])
	if accessToken == "" {
		s.writeError(w, http.StatusUnauthorized, "missing bearer token")
		return sessionRecord{}, false
	}

	s.mu.RLock()
	session, ok := s.sessions[accessToken]
	s.mu.RUnlock()
	if !ok {
		s.writeError(w, http.StatusUnauthorized, "invalid access token")
		return sessionRecord{}, false
	}
	if time.Now().After(session.ExpiresAt) {
		s.writeError(w, http.StatusUnauthorized, "access token expired")
		return sessionRecord{}, false
	}
	return session, true
}

func (s *Server) prepareStorage() error {
	for _, dir := range []string{
		s.cfg.Storage.Root,
		filepath.Join(s.cfg.Storage.Root, "anchors"),
		filepath.Join(s.cfg.Storage.Root, "member_batches"),
		filepath.Join(s.cfg.Storage.Root, "audit"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create storage dir %s: %w", dir, err)
		}
	}
	return nil
}

func (s *Server) persistSessions() error {
	return writeJSONFile(filepath.Join(s.cfg.Storage.Root, "sessions.json"), s.snapshotSessions())
}

func (s *Server) snapshotSessions() []sessionRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()

	items := make([]sessionRecord, 0, len(s.sessions))
	for _, session := range s.sessions {
		items = append(items, session)
	}
	return items
}

func (s *Server) appendAudit(record auditRecord) error {
	return appendJSONLine(filepath.Join(s.cfg.Storage.Root, "audit", "requests.ndjson"), record)
}

func (s *Server) writeJSON(w http.ResponseWriter, statusCode int, value any) {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		http.Error(w, "failed to marshal response", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_, _ = w.Write(append(data, '\n'))
}

func (s *Server) writeError(w http.ResponseWriter, statusCode int, message string) {
	s.writeJSON(w, statusCode, responseEnvelope{
		Code:    statusCode,
		Message: message,
	})
}

func (s *Server) writeMethodNotAllowed(w http.ResponseWriter) {
	s.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
}

func decodeJSON(body io.ReadCloser, out any) error {
	defer body.Close()
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return err
	}
	return nil
}

func writeJSONFile(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create parent dir for %s: %w", path, err)
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", path, err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

func appendJSONLine(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create parent dir for %s: %w", path, err)
	}
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", path, err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer file.Close()
	if _, err := file.Write(append(data, '\n')); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

func randomHex(byteCount int) string {
	buf := make([]byte, byteCount)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return hex.EncodeToString(buf)
}

func memberIDFromUsername(username string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(strings.ToLower(username))))
	return "member_" + hex.EncodeToString(sum[:6])
}
