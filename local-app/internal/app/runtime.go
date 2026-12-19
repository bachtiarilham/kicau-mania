package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
	"kicau.local/edge/config"
	"kicau.local/edge/internal/apperror"
	cameraModel "kicau.local/edge/internal/camera/model"
	cloudMedia "kicau.local/edge/internal/cloud/service"
	competitionDelivery "kicau.local/edge/internal/competition/delivery"
	competitionUsecase "kicau.local/edge/internal/competition/usecase"
	"kicau.local/edge/internal/delivery"
	desktopDelivery "kicau.local/edge/internal/delivery/rest/desktop"
	setupDelivery "kicau.local/edge/internal/delivery/rest/setup"
	"kicau.local/edge/internal/infra/ffmpeg"
	"kicau.local/edge/internal/infra/logger"
	"kicau.local/edge/internal/infra/network"
	streamingDelivery "kicau.local/edge/internal/streaming/delivery"
	streamingModel "kicau.local/edge/internal/streaming/model"
	streamingUsecase "kicau.local/edge/internal/streaming/usecase"
	streamingWorker "kicau.local/edge/internal/streaming/worker"
)

type Coordinator struct {
	mu             sync.RWMutex
	ops            sync.Mutex
	ctx            context.Context
	base           config.Config
	active         config.Config
	activeRevision string
	applying       bool
	applyFailure   string
	shell          http.Handler
	current        *engineRuntime
	errorCode      string
	closed         bool
	setup          *setupDelivery.Handler
	arenaMu        sync.Mutex
	calibrationMu  sync.Mutex
	arenaWake      chan struct{}
	rounds         *competitionDelivery.Handler
	roundClock     *competitionUsecase.Rounds
	bridge         *cloudMedia.Bridge
}

func NewCoordinator(ctx context.Context, c config.Config) (*Coordinator, error) {
	if c.AccessMode != "lan" || len(c.Token) < 32 {
		return nil, apperror.ErrInvalid
	}
	var secret [32]byte
	if _, e := rand.Read(secret[:]); e != nil {
		return nil, e
	}
	c.LocalControlToken = hex.EncodeToString(secret[:])
	m := &Coordinator{ctx: ctx, base: c, active: c, arenaWake: make(chan struct{}, 1)}
	if raw, err := config.ReadArenaEnv(c); err == nil {
		m.activeRevision = config.ArenaRevision(raw)
	}
	m.setup = setupDelivery.New(m, c.LocalControlToken)
	m.roundClock = competitionUsecase.NewRounds(time.Now)
	m.rounds = competitionDelivery.New(m.roundClock)
	bridge, e := cloudMedia.New(filepath.Join(c.DataDir, "cloud-media"))
	if e != nil {
		return nil, e
	}
	m.bridge = bridge
	m.shell = m.shellRouter(c)
	return m, nil
}

func (m *Coordinator) shellRouter(c config.Config) http.Handler {
	return delivery.Router(c, delivery.Handlers{Setup: m.setup, Desktop: &desktopDelivery.Handler{Cloud: m.bridge, UnpairReady: m.cloudUnpairReady}, Rounds: m.rounds, Program: &streamingDelivery.ProgramHandler{Ads: m.bridge}})
}

func (m *Coordinator) Restore() {
	m.mu.RLock()
	configured := m.current != nil
	m.mu.RUnlock()
	if configured {
		return
	}
	m.ops.Lock()
	defer m.ops.Unlock()
	if m.closed {
		return
	}
	m.mu.RLock()
	alreadyConfigured := m.current != nil
	m.mu.RUnlock()
	if alreadyConfigured {
		return
	}
	runtime, e := m.launch(m.active)
	m.mu.Lock()
	if e != nil {
		m.errorCode = "ENGINE_START_FAILED"
		var d *cameraModel.Failure
		if errors.As(e, &d) {
			m.errorCode = d.Code
		}
		m.mu.Unlock()
		return
	}
	m.current = runtime
	m.errorCode = ""
	m.mu.Unlock()
}

func (m *Coordinator) launch(c config.Config) (*engineRuntime, error) {
	c.Channels = slices.Clone(c.Channels)
	r, e := startRuntime(m.ctx, c, m.bridge)
	if e != nil {
		return nil, e
	}
	r.channels = c.Channels
	r.container.Handlers.Setup = m.setup
	r.container.Handlers.Rounds = m.rounds
	r.container.Handlers.Desktop.UnpairReady = m.cloudUnpairReady
	var sources []string
	var cameras []streamingModel.ProgramAudioCamera
	var cameraNumbers []int
	var audioSource, overviewSource string
	var hasExplicitAudio bool
	gantanganPositions := config.GantanganPositions(c.Channels)
	for _, camera := range c.Channels {
		if camera.ID == config.ArenaCameraID {
			overviewSource, _ = r.container.ChannelCatalog.HubRTSP(camera.ID)
			continue
		}
		source, err := r.container.ChannelCatalog.HubRTSP(camera.ID)
		if err != nil {
			continue
		}
		sources = append(sources, source)
		cameraNumbers = append(cameraNumbers, gantanganPositions[camera.ID])
		cameras = append(cameras, streamingModel.ProgramAudioCamera{ChannelID: camera.ID, Name: camera.ID})
		if camera.HasAudio != nil && !*camera.HasAudio {
			continue
		}
		if audioSource == "" || !hasExplicitAudio && camera.HasAudio != nil {
			audioSource = source
			hasExplicitAudio = camera.HasAudio != nil
		}
	}
	runningRound := func() (arenaID, runID string) {
		if snapshot := m.roundClock.Current(); snapshot != nil && snapshot.State == "RUNNING" {
			return snapshot.ArenaID, snapshot.RunID
		}
		return "", ""
	}
	audio := &streamingUsecase.ProgramAudio{
		Cameras: cameras, Subscribe: r.container.Audio.SubscribePreviewMetrics, Send: m.bridge.SendProgramAudio,
	}
	r.program = streamingUsecase.NewProgram(m.ctx, m.bridge, runningRound, ffmpeg.Restreamer{Binary: c.FFmpeg, GridAudioSource: audioSource, GridFPS: c.GridFPS}, streamingWorker.ProgramWorker{}, sources, ffmpeg.ProgramTiles(cameras, cameraNumbers), audio)
	r.program.SetOverviewSource(overviewSource)
	r.program.SetCameraLayout(r.container.ChannelCatalog.Channels())
	r.container.Handlers.Program = &streamingDelivery.ProgramHandler{Program: r.program, Ads: m.bridge}
	r.container.Sessions.SetCompetitionCompletion(m.roundClock.Completed)
	r.handler = delivery.Router(c, r.container.Handlers)
	if c.CloudCommandsURL != "" {
		if err := r.container.Background.Loop("cloud-commands", 5*time.Second, func(ctx context.Context) error {
			if !m.ops.TryLock() {
				return nil
			}
			defer m.ops.Unlock()
			if m.current != r {
				return nil
			}
			return r.container.Commands.Poll(ctx)
		}); err != nil {
			r.close()
			return nil, err
		}
	}
	return r, nil
}

func (m *Coordinator) Networks() []network.Network {
	return network.Interfaces()
}

func (m *Coordinator) Check(ctx context.Context) []setupDelivery.Diagnostic {
	v := (ffmpeg.Inspector{Binary: m.base.FFmpeg, ProbeBinary: m.base.FFprobe, MediaBinary: m.base.MediaMTX}).Check(ctx)
	out := make([]setupDelivery.Diagnostic, len(v))
	for i, d := range v {
		out[i] = setupDelivery.Diagnostic{
			Component: d.Component,
			Code:      d.Code,
			Message:   d.Message,
			Advice:    setupDelivery.Advice(d.Code),
		}
	}
	return out
}

func (m *Coordinator) Configuration(ctx context.Context) (setupDelivery.Configuration, error) {
	m.mu.RLock()
	active := m.active
	if m.current != nil {
		active.Channels = m.current.channels
	}
	m.mu.RUnlock()
	channels := make([]setupDelivery.ViewChannel, len(active.Channels))
	for i, ch := range active.Channels {
		masked, hasCreds := setupDelivery.MaskSource(ch.Source)
		hasAudio := true
		if ch.HasAudio != nil {
			hasAudio = *ch.HasAudio
		}
		channels[i] = setupDelivery.ViewChannel{
			ID:             ch.ID,
			DisplayName:    ch.DisplayName,
			IP:             ch.IP,
			Source:         masked,
			HasAudio:       hasAudio,
			HasCredentials: hasCreds,
		}
	}
	lanIP := active.LANServerIP
	if lanIP == "" {
		nets := network.Interfaces()
		if len(nets) > 0 {
			lanIP = nets[0].IP
		}
	}
	return setupDelivery.Configuration{
		Version:  1,
		LANIP:    lanIP,
		NVRIP:    active.NVRIP,
		NVRMAC:   active.NVRMAC,
		Channels: channels,
	}, nil
}

func (m *Coordinator) Status(ctx context.Context) setupDelivery.RuntimeStatus {
	m.mu.RLock()
	r, code, active := m.current, m.errorCode, m.active
	if r != nil {
		active.Channels = r.channels
	}
	m.mu.RUnlock()

	channels := make([]setupDelivery.ViewChannel, len(active.Channels))
	for i, ch := range active.Channels {
		masked, hasCreds := setupDelivery.MaskSource(ch.Source)
		hasAudio := true
		if ch.HasAudio != nil {
			hasAudio = *ch.HasAudio
		}
		channels[i] = setupDelivery.ViewChannel{
			ID:             ch.ID,
			DisplayName:    ch.DisplayName,
			IP:             ch.IP,
			Source:         masked,
			HasAudio:       hasAudio,
			HasCredentials: hasCreds,
		}
	}

	status := setupDelivery.RuntimeStatus{
		Configured:               r != nil,
		PublicBroadcastSupported: r != nil,
		ErrorCode:                code,
		Advice:                   setupDelivery.Advice(code),
		Channels:                 channels,
		Targets:                  []string{},
		APIURLs:                  []string{apiOrigin(active)},
	}
	for target := range active.Destinations {
		status.Targets = append(status.Targets, target)
	}
	sort.Strings(status.Targets)
	if r != nil {
		status.Ready = r.container.Engine.Status().Ready
		if !status.Ready && status.ErrorCode == "" {
			status.ErrorCode = "MEDIA_UNAVAILABLE"
			status.Advice = setupDelivery.Advice(status.ErrorCode)
		}
		status.Session, _ = r.container.Sessions.Current(ctx)
	}
	return status
}

func (m *Coordinator) Guidance(code string) setupDelivery.Diagnostic {
	return setupDelivery.Diagnostic{Code: code, Advice: setupDelivery.Advice(code)}
}

func (m *Coordinator) Start(in setupDelivery.JobRequest) (setupDelivery.Job, error) {
	return setupDelivery.Job{ID: "done", State: "SUCCEEDED", Progress: "Complete"}, nil
}

func (m *Coordinator) Job(id string) (setupDelivery.Job, error) {
	return setupDelivery.Job{ID: id, State: "SUCCEEDED", Progress: "Complete"}, nil
}

func (m *Coordinator) Cancel(id string) error {
	return nil
}

func (m *Coordinator) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "HEAD" && !strings.HasPrefix(r.URL.Path, "/api/v1/setup/") &&
		r.URL.Path != "/api/v1/desktop/livestream/ads/upload" && r.URL.Path != "/api/v1/desktop/livestream/ads/edit" {
		m.ops.Lock()
		defer m.ops.Unlock()
	}
	m.mu.RLock()
	runtime := m.current
	handler := m.shell
	if runtime != nil {
		handler = runtime.handler
	}
	m.mu.RUnlock()
	handler.ServeHTTP(w, r)
}

func apiOrigin(active config.Config) string {
	if active.LocalPublicURL != "" {
		return active.LocalPublicURL
	}
	_, port, _ := net.SplitHostPort(active.Listen)
	return "http://" + net.JoinHostPort(active.LANServerIP, port)
}

func (m *Coordinator) Close() {
	m.ops.Lock()
	defer m.ops.Unlock()
	m.closed = true
	m.mu.Lock()
	r := m.current
	m.current = nil
	m.mu.Unlock()
	if r != nil {
		r.close()
	}
}

type engineRuntime struct {
	channels  []config.Channel
	container *Container
	handler   http.Handler
	cancel    context.CancelFunc
	mediaDone chan struct{}
	started   []interface{ Close() }
	program   *streamingUsecase.Program
}

func startRuntime(parent context.Context, c config.Config, bridge *cloudMedia.Bridge) (*engineRuntime, error) {
	ctx, cancel := context.WithCancel(parent)
	container, e := newContainer(ctx, c, bridge)
	if e != nil {
		cancel()
		return nil, e
	}
	r := &engineRuntime{container: container, cancel: cancel, mediaDone: make(chan struct{})}
	go func() {
		defer close(r.mediaDone)
		defer container.MediaServer.Close()
		for ctx.Err() == nil {
			if err := container.MediaServer.Start(ctx); err == nil {
				select {
				case <-ctx.Done():
				case <-container.MediaServer.Done():
				}
				if ctx.Err() == nil {
					logger.Warn("MediaMTX exited; check pinned version and listen ports")
				}
				container.MediaServer.Close()
			} else if ctx.Err() == nil {
				logger.Warn("MediaMTX unavailable; setup API remains available", zap.Error(err))
			}
			t := time.NewTimer(5 * time.Second)
			select {
			case <-ctx.Done():
				t.Stop()
				return
			case <-t.C:
			}
		}
	}()
	for _, module := range []interface {
		Start() error
		Close()
	}{container.Saving, container.Audio, container.Streaming} {
		if e = module.Start(); e != nil {
			r.close()
			return nil, e
		}
		r.started = append(r.started, module)
	}
	if e = container.Sessions.Start(); e != nil {
		r.close()
		return nil, e
	}
	if e = container.Background.Start(); e != nil {
		r.close()
		return nil, e
	}
	if c.CloudHeartbeatURL != "" {
		container.Background.Loop("heartbeat", c.HeartbeatInterval, container.Engine.Heartbeat)
	}
	if c.CloudMediaUpdatesURL != "" {
		container.Background.Loop("media-metadata", 5*time.Second, container.Engine.PublishMetadata)
	}
	return r, nil
}

func (r *engineRuntime) close() {
	if r.program != nil {
		r.program.Close()
	}
	r.container.Background.Close()
	r.container.Sessions.Close()
	r.container.Handlers.Streaming.Close()
	for i := len(r.started) - 1; i >= 0; i-- {
		r.started[i].Close()
	}
	r.cancel()
	<-r.mediaDone
}
