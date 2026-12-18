// Package mediamtx configures and manages the local MediaMTX server.
package mediamtx

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"kicau.local/edge/internal/infra/logger"
	"kicau.local/edge/internal/infra/media"
	"kicau.local/edge/internal/infra/runtime/subprocess"
)

var credsRegex = regexp.MustCompile(`://([^:]+):([^@]+)@`)

type mediaMTXLogger struct {
	partial  string
	recovery decodeRecovery
	restart  func(time.Time, string, string)
}

func (m *mediaMTXLogger) Write(p []byte) (n int, err error) {
	m.partial += string(p)
	for {
		line, remaining, found := strings.Cut(m.partial, "\n")
		if !found {
			break
		}
		m.partial = remaining
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		sanitized := credsRegex.ReplaceAllString(line, "://$1:***@")
		if strings.Contains(line, "ERR") || strings.Contains(line, "WAR") {
			logger.Warn("mediamtx", zap.String("log", sanitized))
		} else {
			logger.Info("mediamtx", zap.String("log", sanitized))
		}
		now := time.Now()
		if first, second := m.recovery.observe(now, line); second != "" {
			m.restart(now, first, second)
		}
	}
	return len(p), nil
}

type Source struct {
	ID, URL  string
	OnDemand []string
}

type Options struct {
	Sources                        []Source
	Binary, ConfigFile, RTSPListen string
	JudgeReadCIDRs                 []string
	OperatorCamera                 string
}
type Server struct {
	opts         Options
	mu           sync.Mutex
	p            media.Process
	cancel       context.CancelFunc
	lastRecovery time.Time
	launch       func(context.Context, string, []string, io.Writer) (media.Process, error)
}

func New(opts Options) *Server {
	opts.Sources = append([]Source(nil), opts.Sources...)
	for i := range opts.Sources {
		opts.Sources[i].OnDemand = append([]string(nil), opts.Sources[i].OnDemand...)
	}
	return &Server{opts: opts, launch: subprocess.StartMediaServer}
}
func (s *Server) MediaStatus() media.Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.p == nil {
		return media.Status{State: "UNAVAILABLE"}
	}
	select {
	case <-s.p.Done():
		return media.Status{State: "UNAVAILABLE"}
	default:
		return media.Status{State: "RUNNING"}
	}
}

// Render keeps the existing JSON-compatible YAML schema and filesystem location.
func (s *Server) Render() error {
	paths := map[string]any{}
	permissions := []any{map[string]any{"action": "read", "path": ""}}
	for _, in := range s.opts.Sources {
		if len(in.OnDemand) > 0 {
			command := make([]string, len(in.OnDemand))
			for i, arg := range in.OnDemand {
				command[i] = strconv.Quote(arg)
			}
			paths[in.ID] = map[string]any{
				"source": "publisher", "overridePublisher": false,
				"runOnDemand":             strings.Join(command, " "),
				"runOnDemandStartTimeout": "20s",
			}
			permissions = append(permissions, map[string]any{"action": "publish", "path": in.ID})
			continue
		}
		if in.URL == "" {
			paths[in.ID] = map[string]any{"source": "publisher", "overridePublisher": false}
			continue
		}
		paths[in.ID] = map[string]any{
			"source":                   in.URL,
			"rtspTransport":            "udp",
			"sourceOnDemand":           true,
			"sourceOnDemandCloseAfter": "10s",
		}
	}
	authUsers := []any{
		map[string]any{
			"user":        "any",
			"ips":         []string{"127.0.0.1/32", "::1/128"},
			"permissions": permissions},
	}
	if len(s.opts.JudgeReadCIDRs) > 0 {
		judgePermissions := make([]any, 0, len(s.opts.Sources))
		for _, source := range s.opts.Sources {
			if source.ID != s.opts.OperatorCamera {
				judgePermissions = append(judgePermissions, map[string]any{"action": "read", "path": source.ID})
			}
		}
		authUsers = append(authUsers, map[string]any{
			"user":        "any",
			"ips":         s.opts.JudgeReadCIDRs,
			"permissions": judgePermissions,
		})
	}
	host, _, _ := net.SplitHostPort(s.opts.RTSPListen)
	if host == "" {
		host = "127.0.0.1"
	}
	cfg := map[string]any{
		"logLevel":          "info",
		"rtsp":              true,
		"rtspAddress":       s.opts.RTSPListen,
		"rtspTransports":    []string{"udp", "tcp"},
		"rtpAddress":        net.JoinHostPort(host, "8000"),
		"rtcpAddress":       net.JoinHostPort(host, "8001"),
		"rtmp":              false,
		"hls":               false,
		"srt":               false,
		"api":               false,
		"playback":          false,
		"webrtc":            false,
		"authMethod":        "internal",
		"authInternalUsers": authUsers,
		"paths":             paths,
	}
	b, e := json.MarshalIndent(cfg, "", "  ")
	if e != nil {
		return fmt.Errorf("marshal MediaMTX config: %w", e)
	}
	if e = os.MkdirAll(filepath.Dir(s.opts.ConfigFile), 0700); e != nil {
		return fmt.Errorf("create MediaMTX config directory: %w", e)
	}
	if e = os.WriteFile(s.opts.ConfigFile, b, 0600); e != nil {
		return fmt.Errorf("write MediaMTX config: %w", e)
	}
	return nil
}

func (s *Server) Start(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.p != nil {
		return fmt.Errorf("MediaMTX already started")
	}
	if e := s.Render(); e != nil {
		return e
	}
	child, cancel := context.WithCancel(ctx)
	logWriter := &mediaMTXLogger{
		recovery: decodeRecovery{bursts: make(map[string]decodeBurst)},
		restart: func(now time.Time, first, second string) {
			if child.Err() != nil || now.Sub(s.lastRecovery) < decodeRecoveryCooldown {
				return
			}
			s.lastRecovery = now
			logger.Warn("restarting MediaMTX after sustained RTSP source decode errors",
				zap.Strings("paths", []string{first, second}))
			cancel()
		},
	}
	p, e := s.launch(child, s.opts.Binary, []string{s.opts.ConfigFile}, logWriter)
	if e != nil {
		cancel()
		return fmt.Errorf("cannot start MediaMTX: %w", e)
	}
	s.p = p
	s.cancel = cancel
	return nil
}
func (s *Server) Done() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.p == nil {
		return nil
	}
	return s.p.Done()
}
func (s *Server) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Serialize shutdown and Start so the old process releases its ports first.
	if s.p != nil {
		s.cancel()
		<-s.p.Done()
		s.p = nil
		s.cancel = nil
	}
}

// Restart closes existing connections; the supervisor starts a fresh process.
func (s *Server) Restart() error { s.Close(); return nil }
