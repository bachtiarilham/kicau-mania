package delivery

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kicau.local/edge/config"
	cameraDelivery "kicau.local/edge/internal/camera/delivery"
	cameraRepo "kicau.local/edge/internal/camera/repository"
	cameraUC "kicau.local/edge/internal/camera/usecase"
	"kicau.local/edge/internal/delivery/rest/setup"
)

func TestLANChannelsExposePlacementAndCropWithoutSource(t *testing.T) {
	catalog, err := cameraRepo.New([]cameraRepo.Input{{
		ID: "gantangan01", Source: "rtsp://demo:secret@192.0.2.1/stream",
		DisplayName: "VIP 01", GantanganNumber: 19, CropX: 0.5, CropY: 0.75, PanX: -0.5, PanY: 0.7,
	}}, "rtsp://192.0.2.20:8554")
	if err != nil {
		t.Fatal(err)
	}
	router := Router(config.Config{AccessMode: "lan", JudgeReadCIDRs: []string{"192.0.2.50/32"}}, Handlers{
		Camera: cameraDelivery.NewHandler(cameraUC.NewCameraUseCase(catalog, catalog), nil),
	})
	request := httptest.NewRequest(http.MethodGet, "/api/v1/channels", nil)
	request.RemoteAddr = "192.0.2.50:30123"
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	var body struct {
		Data []cameraDelivery.ChannelResponse `json:"data"`
	}
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &body) != nil || len(body.Data) != 1 {
		t.Fatalf("channel list for judge: HTTP %d", response.Code)
	}
	channel := body.Data[0]
	if channel.DisplayName != "VIP 01" || channel.ID != "gantangan01" || channel.GantanganNumber != 19 || channel.CropX != 0.5 || channel.CropY != 0.75 || channel.PanX != -0.5 || channel.PanY != 0.7 {
		t.Fatalf("unexpected channel placement: %+v", channel)
	}
	if channel.RTSP != "rtsp://192.0.2.20:8554/gantangan01" || strings.Contains(response.Body.String(), "secret") {
		t.Fatal("channel list must expose only the relay URL")
	}
}

type arenaSettingsFixture struct {
	setup.SystemInfo
}

func (arenaSettingsFixture) Arena(context.Context) (config.ArenaSettings, error) {
	return config.ArenaSettings{Channels: []config.ArenaChannel{
		{ID: "gantangan01", Source: "rtsp://demo:fixture@192.0.2.1/stream"},
	}}, nil
}

func (arenaSettingsFixture) CalibrationFrame(context.Context, string) ([]byte, error) {
	return []byte("test-image"), nil
}

func TestArenaCredentialsRequireLoopbackAndNonce(t *testing.T) {
	nonce := strings.Repeat("a", 64)
	router := Router(config.Config{AccessMode: "lan", LocalControlToken: nonce}, Handlers{
		Setup: setup.New(arenaSettingsFixture{}, nonce),
	})
	for _, tc := range []struct {
		name, peer, token string
		code              int
	}{
		{"missing nonce", "127.0.0.1:30123", "", http.StatusForbidden},
		{"incorrect nonce", "127.0.0.1:30123", "incorrect", http.StatusForbidden},
		{"LAN peer", "192.0.2.1:30123", nonce, http.StatusForbidden},
		{"local control", "127.0.0.1:30123", nonce, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			frame := httptest.NewRequest(http.MethodPost, "http://localhost/api/v1/setup/arena/calibration-frame", strings.NewReader(`{"id":"gantangan01"}`))
			frame.RemoteAddr = tc.peer
			frame.Header.Set("X-Local-Control", tc.token)
			frame.Header.Set("Content-Type", "application/json")
			frameResult := httptest.NewRecorder()
			router.ServeHTTP(frameResult, frame)
			if frameResult.Code != tc.code || (tc.code == 200 && (frameResult.Header().Get("Cache-Control") != "no-store" || !strings.Contains(frameResult.Body.String(), "dGVzdC1pbWFnZQ=="))) {
				t.Fatalf("frame access: %d %s", frameResult.Code, frameResult.Body.String())
			}
			req := httptest.NewRequest(http.MethodGet, "http://localhost/api/v1/setup/arena", nil)
			req.RemoteAddr = tc.peer
			req.Header.Set("X-Local-Control", tc.token)
			got := httptest.NewRecorder()
			router.ServeHTTP(got, req)
			if got.Code != tc.code || strings.Contains(got.Body.String(), "demo:fixture@") != (tc.code == http.StatusOK) {
				t.Fatalf("unexpected settings access with HTTP %d", got.Code)
			}
			if tc.code == http.StatusOK && got.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("arena settings response could be cached")
			}
		})
	}
}
