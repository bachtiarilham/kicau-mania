package config

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joho/godotenv"
)

func TestArenaSettingsPreserveCredentialsAndUnrelatedConfiguration(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	source := "rtsp://camera:demo%24secret@192.168.1.5:554/stream"
	raw := "# keep this comment\nENGINE_ACCESS_MODE=lan\nAPI_TOKEN=" + strings.Repeat("t", 40) +
		"\nHTTP_ADDR=127.0.0.1:8090\nRTSP_ADDR=127.0.0.1:8554\nOTHER_KEY='an untouched value'\nCHANNELS_JSON='[\n  {\"id\":\"gantangan03\",\"source\":\"" + source + "\"}\n]'\n"
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	values, err := godotenv.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range values {
		t.Setenv(key, value)
	}
	t.Setenv("JUDGE_READ_CIDRS", "")
	base, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := ReadArena(base)
	if err != nil || len(settings.Channels) != 1 {
		t.Fatalf("read arena: %v", err)
	}
	current, err := url.Parse(settings.Channels[0].Source)
	if err != nil || current.User == nil || !settings.Channels[0].HasCredentials {
		t.Fatal("expected credentials in local arena settings")
	}
	if password, _ := current.User.Password(); password != "demo$secret" {
		t.Fatal("arena settings did not return the stored password")
	}
	settings.ServerIP = "192.168.1.6"
	settings.JudgeIPs = []string{"192.168.1.58"}
	calibration := ArenaCalibration{WidthPercent: 50, HeightPercent: 75}
	settings.Channels[0].DisplayName = "  VIP 01  "
	settings.Channels[0].GantanganNumber = 19
	settings.Channels[0].Calibration = &calibration
	settings.Channels = append(settings.Channels, ArenaChannel{ID: ArenaCameraID, Source: "rtsp://192.168.1.30/stream"})
	if err := SaveArena(base, settings); err != nil {
		t.Fatal(err)
	}
	bytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(bytes), "# keep this comment") || !strings.Contains(string(bytes), "OTHER_KEY='an untouched value'") {
		t.Fatal("unrelated lines changed")
	}
	saved, err := godotenv.UnmarshalBytes(bytes)
	if err != nil {
		t.Fatal(err)
	}
	if saved["JUDGE_READ_CIDRS"] != "192.168.1.58/32" || saved["RTSP_ADDR"] != "0.0.0.0:8554" || saved["HTTP_ADDR"] != "0.0.0.0:8090" {
		t.Fatal("incorrect LAN addresses after save")
	}
	retained, err := ArenaSource(base, settings.Channels[0])
	if err != nil {
		t.Fatal(err)
	}
	rtsp, err := url.Parse(retained)
	if err != nil {
		t.Fatal("saved source is invalid")
	}
	password, ok := rtsp.User.Password()
	if !ok || password != "demo$secret" || !strings.Contains(saved["CHANNELS_JSON"], ArenaCameraID) {
		t.Fatal("missing stored credential or overview camera")
	}
	t.Setenv("CHANNELS_JSON", saved["CHANNELS_JSON"])
	restarted, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := ReadArena(restarted)
	if err != nil {
		t.Fatal(err)
	}
	camera := reloaded.Channels[0]
	if camera.DisplayName != "VIP 01" || camera.ID != "gantangan03" || camera.GantanganNumber != 19 || camera.Calibration == nil || *camera.Calibration != calibration {
		t.Fatalf("position or calibration did not survive restart: id=%s number=%d calibration=%+v", camera.ID, camera.GantanganNumber, camera.Calibration)
	}
	x, y := restarted.Channels[0].Calibration.Crop()
	if x != 0.5 || y != 0.75 {
		t.Fatalf("crop = (%g, %g), want (0.5, 0.75)", x, y)
	}
	if err := SaveArena(base, settings); !errors.Is(err, ErrArenaConflict) {
		t.Fatalf("stale edit should be rejected: %v", err)
	}

}
