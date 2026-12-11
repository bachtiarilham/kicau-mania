package app

import (
	"context"
	"errors"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"kicau.local/edge/config"
	"kicau.local/edge/internal/apperror"
	cameraModel "kicau.local/edge/internal/camera/model"
	cameraRepo "kicau.local/edge/internal/camera/repository"
	"kicau.local/edge/internal/infra/ffmpeg"
	"kicau.local/edge/internal/infra/storage/filesystem"
)

func (m *Coordinator) Arena(ctx context.Context) (config.ArenaSettings, error) {
	settings, err := m.arenaSettings()
	if err != nil {
		return settings, arenaConfigError(err)
	}
	if settings.ServerIP == "" {
		if interfaces := m.Networks(); len(interfaces) > 0 {
			settings.ServerIP = interfaces[0].IP
		}
	}
	settings.Gateway = defaultGateway(ctx, settings.ServerIP)
	return settings, nil
}

func (m *Coordinator) SaveArena(settings config.ArenaSettings) error {
	valid := false
	for _, network := range m.Networks() {
		if network.IP == settings.ServerIP {
			valid = true
			break
		}
	}
	if !valid {
		return apperror.Public(apperror.ErrInvalid, "Pilih IP yang terpasang pada PC operator.")
	}
	m.ops.Lock()
	defer m.ops.Unlock()
	m.arenaMu.Lock()
	defer m.arenaMu.Unlock()

	live, err := config.ReadArenaEnv(m.base)
	if err != nil {
		return arenaConfigError(err)
	}
	draft, err := m.readArenaDraft()
	if err != nil {
		return arenaConfigError(err)
	}
	current := live
	revision := config.ArenaRevision(live)
	if draft != nil && draft.BaseRevision == revision {
		current = draft.Env
	}
	updated, err := config.PrepareArena(m.active, current, settings)
	if err != nil {
		return arenaConfigError(err)
	}
	next, err := config.ArenaRuntime(m.active, updated)
	if err != nil {
		return arenaConfigError(err)
	}
	if next.RecordingsDir != m.active.RecordingsDir {
		if err := validateRecordingDir(next); err != nil {
			return err
		}
	}
	if updated == live {
		if err := m.removeArenaDraft(); err != nil {
			return arenaConfigError(err)
		}
	} else if err := m.writeArenaDraft(arenaDraft{BaseRevision: revision, Env: updated}); err != nil {
		return arenaConfigError(err)
	}
	m.applyFailure = ""
	select {
	case m.arenaWake <- struct{}{}:
	default:
	}
	return nil
}

func validateRecordingDir(c config.Config) error {
	target := c.RecordingsDir
	if target == "" {
		target = filepath.Join(c.DataDir, "recordings")
		if err := os.MkdirAll(target, 0700); err != nil {
			return apperror.Public(apperror.ErrInvalid, "Folder rekaman bawaan tidak dapat dibuat.")
		}
	}
	probe, err := os.CreateTemp(target, ".recording-test-*")
	if err != nil {
		return apperror.Public(apperror.ErrInvalid, "Folder tidak tersedia atau Local App tidak dapat menulis ke folder itu.")
	}
	probe.Close()
	os.Remove(probe.Name())
	free, err := (filesystem.Disk{}).Free(target)
	if err != nil || free < c.MinFreeBytes {
		return apperror.Public(apperror.ErrInvalid, "Ruang kosong di drive rekaman tidak mencukupi.")
	}
	return nil
}

func (m *Coordinator) CalibrationFrame(ctx context.Context, id string) ([]byte, error) {
	if id == "" || id == config.ArenaCameraID {
		return nil, apperror.ErrInvalid
	}
	if !m.calibrationMu.TryLock() {
		return nil, apperror.ErrConflict
	}
	defer m.calibrationMu.Unlock()
	m.mu.RLock()
	active := m.current
	m.mu.RUnlock()
	if active == nil {
		return nil, apperror.ErrUnavailable
	}
	source, err := active.container.ChannelCatalog.HubRTSP(id)
	if err != nil {
		return nil, err
	}
	frame, err := ffmpeg.CalibrationFrame(ctx, m.base.FFmpeg, source)
	if err != nil {
		return nil, apperror.Public(apperror.ErrUnavailable, "Gambar kamera belum tersedia. Coba ambil ulang.")
	}
	return frame, nil
}

func (m *Coordinator) TestArenaCamera(ctx context.Context, camera config.ArenaChannel) (any, error) {
	m.arenaMu.Lock()
	raw, _, err := m.arenaEnv()
	m.arenaMu.Unlock()
	if err != nil {
		return nil, arenaConfigError(err)
	}
	source, err := config.ArenaSourceFromEnv(m.base, raw, camera)
	if err != nil {
		return nil, arenaConfigError(err)
	}
	m.mu.RLock()
	var catalog *cameraRepo.Catalog
	if m.current != nil {
		catalog = m.current.container.ChannelCatalog
	}
	m.mu.RUnlock()
	target, via := arenaProbeTarget(catalog, camera.ID, source)
	probe, err := (ffmpeg.Inspector{ProbeBinary: m.base.FFprobe}).Probe(ctx, target)
	if err != nil {
		label := "Sumber RTSP"
		if via == "mediamtx" {
			label = "Livestream MediaMTX"
		}
		var failure *cameraModel.Failure
		if errors.As(err, &failure) {
			return nil, &apperror.Message{Kind: apperror.ErrUnavailable, Code: failure.Code, Text: label + " · " + failure.Message}
		}
		return nil, &apperror.Message{Kind: apperror.ErrUnavailable, Text: label + " · Tes video tidak selesai."}
	}
	return struct {
		cameraModel.Probe
		Via string `json:"via"`
	}{Probe: probe, Via: via}, nil
}

func arenaProbeTarget(catalog *cameraRepo.Catalog, id, source string) (string, string) {
	if catalog != nil {
		running, err := catalog.Source(id)
		if err == nil {
			active, parseErr := url.Parse(running)
			if parseErr == nil && active.String() == source {
				if relay, err := catalog.HubRTSP(id); err == nil {
					return relay, "mediamtx"
				}
			}
		}
	}
	return source, "direct"
}

func arenaConfigError(err error) error {
	switch {
	case errors.Is(err, config.ErrArenaInvalid):
		return apperror.Public(apperror.ErrInvalid, "Pengaturan arena tidak valid. Periksa IP, duplikat alamat juri, dan URL RTSP.")
	case errors.Is(err, config.ErrArenaConflict):
		return apperror.Public(apperror.ErrConflict, "Konfigurasi sudah berubah. Muat ulang sebelum menyimpan.")
	case errors.Is(err, config.ErrArenaUnavailable):
		return apperror.Public(apperror.ErrUnavailable, "File .env Local App tidak bisa dibaca.")
	default:
		return err
	}
}

func (m *Coordinator) TestArenaNVR(ctx context.Context, ip string) error {
	conn, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(ip, "554"))
	if err != nil {
		return &apperror.Message{Kind: apperror.ErrUnavailable, Text: "Port RTSP 554 pada NVR tidak dapat dijangkau."}
	}
	return conn.Close()
}

func defaultGateway(ctx context.Context, interfaceIP string) string {
	if runtime.GOOS != "windows" {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "route.exe", "PRINT", "-4").Output()
	if err != nil {
		return ""
	}
	gateway := ""
	var bestMetric int
	for _, line := range strings.Split(string(output), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 5 || fields[0] != "0.0.0.0" || fields[1] != "0.0.0.0" || fields[3] != interfaceIP {
			continue
		}
		metric, err := strconv.Atoi(fields[4])
		if err == nil && net.ParseIP(fields[2]).To4() != nil && (gateway == "" || metric < bestMetric) {
			gateway, bestMetric = fields[2], metric
		}
	}
	return gateway
}
