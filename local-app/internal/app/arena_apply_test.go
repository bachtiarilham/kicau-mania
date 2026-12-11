package app

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"kicau.local/edge/config"
	cloudMedia "kicau.local/edge/internal/cloud/service"
	competition "kicau.local/edge/internal/competition/usecase"
	recording "kicau.local/edge/internal/recording/model"
	recordingRepo "kicau.local/edge/internal/recording/repository"
)

func TestArenaSettingsApplyWithMediaMTX(t *testing.T) {
	binary := os.Getenv("KICAU_TEST_MEDIAMTX")
	if binary == "" {
		t.Skip("Set KICAU_TEST_MEDIAMTX to a native MediaMTX binary")
	}
	dir := t.TempDir()
	port, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	rtsp := port.Addr().String()
	_ = port.Close()
	c := config.Config{
		EnvPath: filepath.Join(dir, ".env"), DataDir: dir, RuntimeDir: filepath.Join(dir, "runtime"),
		MediaConfig: filepath.Join(dir, "runtime", "mediamtx.json"), MediaMTX: binary, FFmpeg: "ffmpeg", FFprobe: "ffprobe",
		AccessMode: "lan", Listen: "127.0.0.1:8090", RTSPListen: rtsp, RTSPBase: "rtsp://" + rtsp,
		ArenaID: "test-arena", EngineID: "test-engine", Token: strings.Repeat("t", 64),
		HeartbeatInterval: time.Second, HeartbeatTimeout: 5 * time.Second, SampleRate: 16000,
		AudioHighpassFreq: 100, AudioGateRatio: 4, AudioGateAttack: 5, AudioGateRelease: 150,
		MaxRound: time.Minute, MinFreeBytes: 100 << 20,
	}
	original := fmt.Sprintf("HTTP_ADDR=%s\nRTSP_ADDR=%s\nCHANNELS_JSON='[]'\n", c.Listen, c.RTSPListen)
	if err := config.WriteArenaEnv(c.EnvPath, original); err != nil {
		t.Fatal(err)
	}

	manager, err := NewCoordinator(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { manager.Close() })
	networks := manager.Networks()
	if len(networks) == 0 {
		t.Skip("Arena settings require an attached LAN interface")
	}
	manager.Restore()
	if manager.current == nil {
		retry, err := manager.launch(manager.active)
		if retry != nil {
			retry.close()
		}
		t.Fatalf("initial runtime could not start: %v", err)
	}
	if !waitArenaMedia(t.Context(), manager.current, rtsp) {
		t.Fatal("initial MediaMTX is unavailable")
	}
	read := func() config.ArenaSettings {
		t.Helper()
		result, err := manager.arenaSettings()
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	activeEnv := func() string {
		t.Helper()
		raw, err := config.ReadArenaEnv(c)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	save := func(settings config.ArenaSettings) {
		t.Helper()
		if err := manager.SaveArena(settings); err != nil {
			t.Fatal(err)
		}
	}
	rebind := func(string) error { return errors.New("occupied HTTP listener") }
	settings := read()
	settings.ServerIP = networks[0].IP
	settings.NVRIP = "192.168.249.11"
	settings.JudgeIPs = []string{"192.168.249.12"}
	round := competition.Round{ArenaID: "test-arena", EventID: "event-1", RoundID: "round-1"}
	if _, err := manager.roundClock.Start(round); err != nil {
		t.Fatal(err)
	}
	save(settings)
	manager.ApplyArenaSettings(rebind)
	pending := read()
	if activeEnv() != original || pending.ApplyState != "PENDING" || pending.ActiveRevision != settings.Revision {
		t.Fatal("saved settings replaced the active configuration while a round was active")
	}
	pending.NVRIP = "192.168.249.13"
	save(pending)
	if _, err := manager.roundClock.Stop(round.ArenaID, round.RoundID); err != nil {
		t.Fatal(err)
	}
	manager.ApplyArenaSettings(rebind)
	if failed := read(); failed.ApplyState != "FAILED" || failed.ApplyError == "" ||
		activeEnv() != original || manager.current == nil || !waitArenaMedia(t.Context(), manager.current, rtsp) {
		t.Fatal("failed HTTP rebind did not restore the active media configuration")
	}

	revised := read()
	recordings := filepath.Join(dir, "new-recordings")
	if err := os.Mkdir(recordings, 0700); err != nil {
		t.Fatal(err)
	}
	revised.RecordingsDir = &recordings
	revised.Channels = []config.ArenaChannel{{ID: "g01", Source: "rtsp://127.0.0.1:1/camera", GantanganNumber: 6}}
	revised.PublicStreams = &[]config.ArenaPublicStream{{ChannelID: "g01", Host: "127.0.0.1:1936", Username: "publisher", Password: "local-password"}}
	save(revised)
	if manager.arenaDraftPath() == c.EnvPath || activeEnv() != original {
		t.Fatal("the saved revision must remain staged before validation")
	}
	manager.Close()
	manager, err = NewCoordinator(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	if read().ApplyState != "PENDING" {
		t.Fatal("pending configuration did not survive a new coordinator")
	}
	manager.Restore()
	if manager.current == nil || !waitArenaMedia(t.Context(), manager.current, rtsp) {
		t.Fatal("old runtime is unavailable before applying the durable draft")
	}
	if runtime.GOOS == "windows" {
		if err := manager.bridge.Configure(cloudMedia.Pairing{
			Base: "http://127.0.0.1:1", Token: strings.Repeat("b", 64), ArenaID: "test-arena", EngineID: "test-engine",
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := manager.current.program.Set(true); err != nil {
			t.Fatal(err)
		}
		manager.ApplyArenaSettings(rebind)
		if read().ApplyState != "PENDING" {
			t.Fatal("an enabled broadcast must defer the configuration swap")
		}
		if _, err := manager.current.program.Set(false); err != nil {
			t.Fatal(err)
		}
	}
	journal, err := recordingRepo.NewJournal(filepath.Join(dir, "media-sessions"))
	if err != nil {
		t.Fatal(err)
	}
	session := recording.Session{StartRequest: recording.StartRequest{ID: "existing"}, StartedAt: time.Now()}
	for _, state := range []string{"RUNNING", "FINALIZING", "STOPPED"} {
		session.State = state
		if err := journal.Save(t.Context(), session); err != nil {
			t.Fatal(err)
		}
		if state != "STOPPED" {
			manager.ApplyArenaSettings(rebind)
			if read().ApplyState != "PENDING" {
				t.Fatalf("a recording in %s must defer the configuration swap", state)
			}
		}
	}
	blocker, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	draft, err := manager.readArenaDraft()
	if err != nil {
		blocker.Close()
		t.Fatal(err)
	}
	_, rtspPort, _ := net.SplitHostPort(rtsp)
	draft.Env = strings.Replace(draft.Env, "0.0.0.0:"+rtspPort, blocker.Addr().String(), 1)
	if err := manager.writeArenaDraft(*draft); err != nil {
		blocker.Close()
		t.Fatal(err)
	}
	manager.ApplyArenaSettings(func(string) error { t.Error("HTTP must stay unchanged when MediaMTX cannot bind"); return nil })
	blocker.Close()
	if read().ApplyState != "FAILED" || activeEnv() != original || manager.current == nil || !waitArenaMedia(t.Context(), manager.current, rtsp) {
		t.Fatal("failed media bind did not restore the active runtime")
	}
	save(read())

	var bound string
	manager.ApplyArenaSettings(func(addr string) error { bound = addr; return nil })
	applied := read()
	if applied.ApplyState != "ACTIVE" || applied.ActiveRevision != applied.Revision || applied.NVRIP != pending.NVRIP ||
		applied.EffectiveRecordingsDir != recordings || bound != "0.0.0.0:8090" || applied.Channels[0].GantanganNumber != 6 ||
		applied.PublicStreams == nil || len(*applied.PublicStreams) != 1 || manager.active.JudgeReadCIDRs[0] != "192.168.249.12/32" {
		t.Fatalf("configuration was not activated: state=%s error=%q bind=%s", applied.ApplyState, applied.ApplyError, bound)
	}
	if runtime.GOOS == "windows" {
		if arena, err := manager.bridge.ProgramPairing(); err != nil || arena != "test-arena" {
			t.Fatal("cloud pairing disappeared after the runtime swap")
		}
	}
	if existing, err := manager.current.container.Sessions.Get(t.Context(), session.ID); err != nil || existing.State != "STOPPED" {
		t.Fatal("recording journal did not survive the runtime swap")
	}
	if err := manager.current.container.Streaming.StartRestream("g01", "public-g01"); err != nil {
		t.Fatal(err)
	}
	applied.NVRIP = "192.168.249.14"
	save(applied)
	manager.ApplyArenaSettings(rebind)
	if read().ApplyState != "PENDING" {
		t.Fatal("a manual relay must defer the configuration swap")
	}
	if err := manager.current.container.Streaming.StopRestream("public-g01"); err != nil {
		t.Fatal(err)
	}
	manager.ApplyArenaSettings(rebind)
	if state := read(); state.ApplyState != "ACTIVE" || state.NVRIP != applied.NVRIP {
		t.Fatalf("changes remained pending after the relay stopped: %s", state.ApplyState)
	}
	liveRound := competition.Round{ArenaID: "test-arena", EventID: "event-1", RoundID: "round-2"}
	if _, err := manager.roundClock.Start(liveRound); err != nil {
		t.Fatal(err)
	}
	before := manager.current
	zoom := read()
	zoom.Channels[0].DisplayName = "VIP 01"
	zoom.Channels[0].Calibration = &config.ArenaCalibration{WidthPercent: 70, HeightPercent: 80}
	save(zoom)
	manager.ApplyArenaSettings(rebind)
	if state := read(); state.ApplyState != "ACTIVE" || state.ActiveRevision != state.Revision || manager.current != before {
		t.Fatalf("zoom should be applied to the existing runtime during a round: %+v", state)
	}
	channel := manager.current.container.Channels.Channels()[0]
	if channel.DisplayName != "VIP 01" || channel.CropX != 0.7 || channel.CropY != 0.8 || manager.roundClock.Current().RoundID != liveRound.RoundID {
		t.Fatalf("camera playback did not pick up the zoom during the current round: %+v", channel)
	}
	moved := read()
	moved.Channels[0].GantanganNumber = 19
	save(moved)
	manager.ApplyArenaSettings(rebind)
	if read().ApplyState != "PENDING" || before.container.Channels.Channels()[0].GantanganNumber != 6 {
		t.Fatal("move took effect during a round")
	}
	if _, err := manager.roundClock.Stop(liveRound.ArenaID, liveRound.RoundID); err != nil {
		t.Fatal(err)
	}
	manager.ApplyArenaSettings(rebind)
	appliedChannel := before.container.Channels.Channels()[0]
	if manager.current != before || read().ApplyState != "ACTIVE" || appliedChannel.GantanganNumber != 19 || appliedChannel.DisplayName != "VIP 01" || appliedChannel.RTSP != channel.RTSP || appliedChannel.CropX != 0.7 {
		t.Fatalf("move did not reuse the active media runtime: %+v", appliedChannel)
	}
	cleared := read()
	cleared.Channels[0].DisplayName = ""
	save(cleared)
	manager.ApplyArenaSettings(rebind)
	if before.container.Channels.Channels()[0].DisplayName != "" || read().Channels[0].DisplayName != "" {
		t.Fatal("name did not clear")
	}
}
