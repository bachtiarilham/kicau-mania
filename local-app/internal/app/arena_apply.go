package app

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"kicau.local/edge/config"
	"kicau.local/edge/internal/infra/storage/credentials"
	recording "kicau.local/edge/internal/recording/model"
)

type arenaDraft struct {
	BaseRevision string `json:"base_revision"`
	Env          string `json:"env"`
	Failure      string `json:"failure,omitempty"`
}

func (m *Coordinator) arenaDraftPath() string {
	return filepath.Join(m.base.DataDir, "arena-settings.pending")
}

func (m *Coordinator) readArenaDraft() (*arenaDraft, error) {
	data, err := os.ReadFile(m.arenaDraftPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, config.ErrArenaUnavailable
	}
	if runtime.GOOS == "windows" {
		data, err = (credentials.Protector{}).Unprotect(data)
		if err != nil {
			return nil, config.ErrArenaUnavailable
		}
	}
	var draft arenaDraft
	if json.Unmarshal(data, &draft) != nil || draft.BaseRevision == "" || draft.Env == "" {
		return nil, config.ErrArenaInvalid
	}
	return &draft, nil
}

func (m *Coordinator) writeArenaDraft(draft arenaDraft) error {
	data, err := json.Marshal(draft)
	if err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		data, err = (credentials.Protector{}).Protect(data)
		if err != nil {
			return config.ErrArenaUnavailable
		}
	}
	if err := config.WriteArenaEnv(m.arenaDraftPath(), string(data)); err != nil {
		return config.ErrArenaUnavailable
	}
	return nil
}

func (m *Coordinator) removeArenaDraft() error {
	if err := os.Remove(m.arenaDraftPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return config.ErrArenaUnavailable
	}
	return nil
}

func (m *Coordinator) arenaEnv() (string, *arenaDraft, error) {
	live, err := config.ReadArenaEnv(m.base)
	if err != nil {
		return "", nil, err
	}
	draft, err := m.readArenaDraft()
	if err != nil || draft == nil || draft.Env == live {
		return live, nil, err
	}
	if draft.BaseRevision != config.ArenaRevision(live) {
		draft.Failure = "File pengaturan berubah sejak disimpan. Muat ulang dan simpan kembali."
		return live, draft, nil
	}
	return draft.Env, draft, nil
}

func (m *Coordinator) arenaSettings() (config.ArenaSettings, error) {
	m.arenaMu.Lock()
	defer m.arenaMu.Unlock()
	raw, draft, err := m.arenaEnv()
	if err != nil {
		return config.ArenaSettings{}, err
	}
	m.mu.RLock()
	active, revision := m.active, m.activeRevision
	m.mu.RUnlock()
	settings, err := config.ArenaView(active, raw)
	if err != nil {
		return settings, err
	}
	settings.ActiveRevision = revision
	settings.ApplyState = "ACTIVE"
	if draft != nil {
		settings.ApplyState = "PENDING"
		settings.ApplyError = draft.Failure
		if m.applyFailure != "" {
			settings.ApplyError = m.applyFailure
		}
		if settings.ApplyError != "" {
			settings.ApplyState = "FAILED"
		}
		if m.applying {
			settings.ApplyState = "APPLYING"
		}
	}
	return settings, nil
}

func (m *Coordinator) ArenaUpdates() <-chan struct{} { return m.arenaWake }

func (m *Coordinator) ApplyArenaSettings(rebind func(string) error) {
	m.ops.Lock()
	defer m.ops.Unlock()
	if m.closed || m.ctx.Err() != nil {
		return
	}
	m.arenaMu.Lock()
	raw, draft, err := m.arenaEnv()
	m.arenaMu.Unlock()
	if err != nil || draft == nil || draft.Failure != "" || m.applyFailure != "" {
		return
	}
	prior := m.active
	next, err := config.ArenaRuntime(prior, raw)
	if err != nil {
		m.failArenaApply(draft, "Pengaturan yang tersimpan tidak valid.")
		return
	}
	if m.current != nil && config.SameArenaSources(prior, next) {
		if round := m.roundClock.Current(); round != nil && (round.State == "RUNNING" || round.State == "PREPARING") && !maps.Equal(calibrations(prior), calibrations(next)) {
			return
		}
		if !maps.Equal(config.GantanganPositions(prior.Channels), config.GantanganPositions(next.Channels)) && m.arenaBusy() {
			return
		}
		if failure := m.applyCameraLayout(next, raw, draft); failure != "" {
			m.failArenaApply(draft, failure)
		}
		return
	}
	if m.arenaBusy() {
		return
	}
	if next.RecordingsDir != prior.RecordingsDir && validateRecordingDir(next) != nil {
		m.failArenaApply(draft, "Folder rekaman baru tidak bisa dipakai. Periksa drive dan ruang kosong.")
		return
	}
	m.arenaMu.Lock()
	m.applying = true
	m.arenaMu.Unlock()

	m.mu.Lock()
	old := m.current
	m.current = nil
	m.mu.Unlock()
	if old != nil {
		old.close()
	}

	candidate, failure := m.startArenaCandidate(next)
	listenerChanged := false
	if failure == "" && next.Listen != prior.Listen {
		if err := rebind(next.Listen); err != nil {
			failure = "Alamat server tidak bisa dibuka. Periksa IP dan port Local App."
		} else {
			listenerChanged = true
		}
	}

	if failure == "" {
		m.arenaMu.Lock()
		failure = commitArenaEnv(prior, raw, draft.BaseRevision)
		if failure == "" {
			m.mu.Lock()
			m.active, m.activeRevision, m.current, m.errorCode = next, config.ArenaRevision(raw), candidate, ""
			m.shell = m.shellRouter(next)
			m.mu.Unlock()
			_ = m.removeArenaDraft()
			m.applying = false
		}
		m.arenaMu.Unlock()
		if failure == "" {
			return
		}
	}

	if candidate != nil {
		candidate.close()
	}
	if listenerChanged && rebind(prior.Listen) != nil {
		failure += " Alamat server lama belum bisa dipulihkan."
	}
	restored, err := m.launch(prior)
	m.mu.Lock()
	m.current = restored
	if err != nil {
		m.errorCode = "ENGINE_START_FAILED"
		failure += " Engine sedang mencoba memuat pengaturan sebelumnya."
	}
	m.mu.Unlock()
	m.failArenaApply(draft, failure)
}

func calibrations(c config.Config) map[string]config.ArenaCalibration {
	out := make(map[string]config.ArenaCalibration)
	for _, ch := range c.Channels {
		if ch.Calibration != nil {
			out[ch.ID] = *ch.Calibration
		}
	}
	return out
}

func (m *Coordinator) applyCameraLayout(next config.Config, raw string, draft *arenaDraft) string {
	m.arenaMu.Lock()
	defer m.arenaMu.Unlock()
	if failure := commitArenaEnv(m.active, raw, draft.BaseRevision); failure != "" {
		return failure
	}
	m.mu.Lock()
	m.current.channels = next.Channels
	catalog := m.current.container.ChannelCatalog
	catalog.SetLayout(cameraInputs(next))
	m.current.program.SetCameraLayout(catalog.Channels())
	m.active, m.activeRevision = next, config.ArenaRevision(raw)
	m.mu.Unlock()
	_ = m.removeArenaDraft()
	return ""
}

func commitArenaEnv(active config.Config, raw, baseRevision string) string {
	live, err := config.ReadArenaEnv(active)
	if err != nil || config.ArenaRevision(live) != baseRevision {
		return "File pengaturan berubah saat diterapkan. Muat ulang dan simpan kembali."
	}
	if config.WriteArenaEnv(active.EnvPath, raw) != nil {
		return "Konfigurasi aktif tidak bisa disimpan."
	}
	return ""
}

func (m *Coordinator) arenaBusy() bool {
	if round := m.roundClock.Current(); round != nil && (round.State == "PREPARING" || round.State == "RUNNING") {
		return true
	}
	r := m.current
	if r == nil {
		return false
	}
	if r.program.Status().Enabled || r.container.Sessions.Busy() || len(r.container.Streaming.Restreams()) != 0 {
		return true
	}
	session, err := r.container.Sessions.Current(m.ctx)
	return err != nil || (session != nil && !recording.Terminal(session.State))
}

func (m *Coordinator) failArenaApply(draft *arenaDraft, reason string) {
	m.arenaMu.Lock()
	defer m.arenaMu.Unlock()
	m.applying, m.applyFailure = false, reason
	draft.Failure = reason
	_ = m.writeArenaDraft(*draft)
}

func (m *Coordinator) startArenaCandidate(next config.Config) (*engineRuntime, string) {
	port, err := net.Listen("tcp", next.RTSPListen)
	if err != nil {
		return nil, "Port RTSP tidak bisa dibuka. Periksa alamat dan port MediaMTX."
	}
	port.Close()
	r, err := m.launch(next)
	if err != nil {
		return nil, "Engine media gagal memuat pengaturan baru."
	}
	if !waitArenaMedia(m.ctx, r, next.RTSPListen) {
		return r, "MediaMTX tidak siap dengan pengaturan baru."
	}
	return r, ""
}

func waitArenaMedia(parent context.Context, r *engineRuntime, address string) bool {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return false
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	dialer := net.Dialer{Timeout: 150 * time.Millisecond}
	for {
		if r.container.MediaServer.MediaStatus().State == "RUNNING" {
			conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
			if err == nil {
				conn.Close()
				return true
			}
		}
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
		}
	}
}
