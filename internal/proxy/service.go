package proxy

import (
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"discord_manager/internal/logging"
	"discord_manager/internal/model"
	SunnyNet "github.com/qtgolang/SunnyNet/SunnyNet"
	sunnyhttp "github.com/qtgolang/SunnyNet/src/http"
)

type Service struct {
	cfg           model.ProxyConfig
	failoverLimit int
	logger        *logging.Logger
	sunny         *SunnyNet.Sunny
	httpEvents    chan model.ProxyHTTPEvent
	wsEvents      chan model.ProxyWSEvent

	wsMu          sync.RWMutex
	wsConnections map[int]SunnyNet.ConnWebSocket
	listenPort    int
	failoverCount int
}

func NewService(cfg model.ProxyConfig, failoverLimit int, queueSize int, logger *logging.Logger) *Service {
	return &Service{
		cfg:           cfg,
		failoverLimit: failoverLimit,
		logger:        logger,
		sunny:         SunnyNet.NewSunny(),
		httpEvents:    make(chan model.ProxyHTTPEvent, queueSize),
		wsEvents:      make(chan model.ProxyWSEvent, queueSize),
		wsConnections: make(map[int]SunnyNet.ConnWebSocket),
		listenPort:    cfg.ListenPort,
	}
}

func (s *Service) Sunny() *SunnyNet.Sunny {
	return s.sunny
}

func (s *Service) HTTPEvents() <-chan model.ProxyHTTPEvent {
	return s.httpEvents
}

func (s *Service) WSEvents() <-chan model.ProxyWSEvent {
	return s.wsEvents
}

func (s *Service) ListenPort() int {
	if s.listenPort > 0 {
		return s.listenPort
	}
	return s.cfg.ListenPort
}

func (s *Service) RequestedListenPort() int {
	return s.cfg.ListenPort
}

func (s *Service) PortFailoverCount() int {
	return s.failoverCount
}

func (s *Service) Start() error {
	if s.cfg.UpstreamProxy != "" {
		if !s.sunny.SetGlobalProxy(s.cfg.UpstreamProxy, s.cfg.UpstreamTimeoutMS) {
			return s.errorf("set global proxy failed")
		}
	}

	if strings.TrimSpace(s.cfg.BypassRules) != "" {
		if err := s.sunny.CompileProxyRegexp(s.cfg.BypassRules); err != nil {
			return s.errorf("compile proxy bypass rules: %v", err)
		}
	}

	listenPort, failoverCount, err := s.allocateListenPort()
	if err != nil {
		return s.errorf("allocate listen port: %v", err)
	}
	s.listenPort = listenPort
	s.failoverCount = failoverCount

	s.sunny.SetGoCallback(s.httpCallback, nil, s.wsCallback, nil)
	s.sunny.SetPort(s.listenPort).Start()
	if s.sunny.Error != nil {
		return s.errorf("start sunny proxy: %v", s.sunny.Error)
	}

	s.logger.Info("proxy", "SunnyNet proxy started",
		"requested_listen_port", s.cfg.ListenPort,
		"listen_port", s.listenPort,
		"port_failover_count", s.failoverCount,
		"upstream_proxy", strings.TrimSpace(s.cfg.UpstreamProxy),
	)
	return nil
}

func (s *Service) Stop() {
	if s.sunny != nil {
		_ = s.sunny.Close()
		s.wsMu.Lock()
		s.wsConnections = make(map[int]SunnyNet.ConnWebSocket)
		s.wsMu.Unlock()
		s.logger.Info("proxy", "SunnyNet proxy stopped", "listen_port", s.listenPort, "upstream_proxy", strings.TrimSpace(s.cfg.UpstreamProxy))
	}
}

func (s *Service) SendWebSocketToServer(theology int, messageType int, data []byte) error {
	s.wsMu.RLock()
	conn, ok := s.wsConnections[theology]
	s.wsMu.RUnlock()
	if !ok || conn == nil {
		return s.errorf("websocket theology %d is not available", theology)
	}
	if !conn.SendToServer(messageType, data) {
		return s.errorf("send websocket message failed for theology %d", theology)
	}
	s.logger.Info("proxy", "websocket message sent to server", "theology", theology, "message_type", messageType, "bytes", len(data), "url", conn.URL())
	return nil
}

func (s *Service) httpCallback(conn SunnyNet.ConnHTTP) {
	event := model.ProxyHTTPEvent{
		Time:         time.Now(),
		Type:         conn.Type(),
		URL:          conn.URL(),
		Method:       conn.Method(),
		RequestHead:  cloneHeader(conn.GetRequestHeader()),
		ResponseHead: cloneHeader(conn.GetResponseHeader()),
		ResponseCode: conn.GetResponseCode(),
		Proto:        conn.Proto(),
		ClientIP:     conn.ClientIP(),
		ProcessName:  conn.GetProcessName(),
		Error:        conn.Error(),
	}

	select {
	case s.httpEvents <- event:
	default:
		s.logger.Warn("proxy", "dropping HTTP event because queue is full", "url", event.URL, "type", event.Type)
	}
}

func (s *Service) wsCallback(conn SunnyNet.ConnWebSocket) {
	theology := conn.Theology()
	switch conn.Type() {
	case 1:
		if theology != 0 {
			s.wsMu.Lock()
			s.wsConnections[theology] = conn
			s.wsMu.Unlock()
		}
	case 4:
		if theology != 0 {
			s.wsMu.Lock()
			delete(s.wsConnections, theology)
			s.wsMu.Unlock()
		}
	default:
		if theology != 0 {
			s.wsMu.Lock()
			s.wsConnections[theology] = conn
			s.wsMu.Unlock()
		}
	}

	body := append([]byte(nil), conn.Body()...)
	event := model.ProxyWSEvent{
		Time:        time.Now(),
		Type:        conn.Type(),
		URL:         conn.URL(),
		Method:      conn.Method(),
		MessageType: conn.MessageType(),
		Body:        body,
		Theology:    theology,
		PID:         conn.PID(),
		ProcessName: conn.GetProcessName(),
		ClientIP:    conn.ClientIP(),
	}

	select {
	case s.wsEvents <- event:
	default:
		s.logger.Warn("proxy", "dropping websocket event because queue is full", "url", event.URL, "type", event.Type)
	}
}

func (s *Service) errorf(format string, args ...any) error {
	err := fmt.Errorf(format, args...)
	s.logger.Error("proxy", "proxy operation failed", "error", err.Error())
	return err
}

func (s *Service) allocateListenPort() (int, int, error) {
	limit := s.failoverLimit
	if limit < 1 {
		limit = 1
	}

	for offset := 0; offset < limit; offset++ {
		port := s.cfg.ListenPort + offset
		if !tcpPortAvailable(port) {
			s.logger.Debug("proxy", "proxy listen port is occupied; scanning next port", "listen_port", port)
			continue
		}
		return port, offset, nil
	}

	return 0, 0, fmt.Errorf("no available proxy listen port found starting from %d", s.cfg.ListenPort)
}

func tcpPortAvailable(port int) bool {
	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return false
	}
	_ = listener.Close()
	return true
}

func cloneHeader(h sunnyhttp.Header) http.Header {
	if h == nil {
		return http.Header{}
	}
	dst := make(http.Header, len(h))
	for key, values := range h {
		copied := make([]string, len(values))
		copy(copied, values)
		dst[key] = copied
	}
	return dst
}
