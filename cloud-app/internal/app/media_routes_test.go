package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kicau.cloud/control/config"
	"kicau.cloud/control/internal/apperror"
	auth "kicau.cloud/control/internal/auth/model"
	core "kicau.cloud/control/internal/core/model"
	"kicau.cloud/control/internal/delivery"
	media "kicau.cloud/control/internal/media/model"
	"kicau.cloud/control/internal/media/usecase"
)

type routeMedia struct {
	*usecase.UseCase
}

func (routeMedia) Authenticate(_ context.Context, token string) (core.Record, error) {
	if token == "paired-engine" {
		return core.Record{"id": "1", "arena_id": "1"}, nil
	}
	return nil, apperror.ErrUnauthorized
}

func (routeMedia) RevokeToken(_ context.Context, token string) error {
	if token == "paired-engine" {
		return nil
	}
	return apperror.ErrUnauthorized
}

func (routeMedia) PublicWatch(context.Context, string) (*media.PublicVideoWatch, error) {
	return &media.PublicVideoWatch{RecordingID: "1"}, nil
}

func (routeMedia) PublicLiveAd(context.Context, string, string) (string, error) {
	return "https://storage.example.test/ad.mp4", nil
}

func (routeMedia) ReadAudioMetrics(_ context.Context, arena, run string, from, to int64) (media.AudioMetricHistory, error) {
	if arena != "1" || run != "0123456789abcdef0123456789abcdef" || from != 1000 || to != 2000 {
		return media.AudioMetricHistory{}, apperror.ErrNotFound
	}
	return media.AudioMetricHistory{RunID: run, Cameras: []media.AudioMetricSeries{}}, nil
}

func (routeMedia) UploadLiveAd(_ context.Context, _ core.Record, _, name string, body io.Reader) (media.Playlist, error) {
	size, err := io.Copy(io.Discard, body)
	if err != nil {
		return media.Playlist{}, err
	}
	if name != "fixture.mp4" || size != 3<<20 {
		return media.Playlist{}, apperror.ErrInvalid
	}
	return media.Playlist{Ads: []media.Ad{{ID: "fixture", Name: name}}}, nil
}

type routeUserVerifier struct{}

func (routeUserVerifier) AuthenticateUser(context.Context, string) (auth.UserIdentity, error) {
	return auth.UserIdentity{}, apperror.ErrUnauthorized
}

func TestMediaResourceRoutes(t *testing.T) {
	app, err := New(t.Context(), config.Config{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	app.Handlers.Media.UC = routeMedia{}
	app.Handlers.Verifier = routeUserVerifier{}
	router := delivery.Router(delivery.Options{RequestTimeout: 5 * time.Second}, app.Handlers)

	for _, test := range []struct {
		method, path, token string
		want                int
	}{
		{"GET", "/api/v1/media/shared-recordings/00000000-0000-4000-8000-000000000000", "", http.StatusOK},
		{"GET", "/api/v1/media/livestream-programs/1/ads/1234567890abcdef1234567890abcdef", "", http.StatusTemporaryRedirect},
		{"GET", "/api/v1/media/livestream-programs/1/audio-metrics?run_id=0123456789abcdef0123456789abcdef&from_ms=1000&to_ms=2000", "", http.StatusOK},
		{"GET", "/api/v1/media/livestream-programs/1/audio-metrics?run_id=0123456789abcdef0123456789abcdef", "", http.StatusBadRequest},
		{"POST", "/api/v1/media/livestream-programs/current/audio-metrics", "user-token", http.StatusUnauthorized},
		{"PUT", "/api/v1/media/livestream-programs/current", "user-token", http.StatusUnauthorized},
		{"POST", "/api/v1/media/livestream-sessions", "user-token", http.StatusUnauthorized},
		{"PUT", "/api/v1/media/recording-uploads/1/completion", "user-token", http.StatusUnauthorized},
		{"POST", "/api/v1/media/engine-pairings/1", "paired-engine", http.StatusUnauthorized},
		{"DELETE", "/api/v1/media/engine-pairing", "paired-engine", http.StatusOK},
		{"DELETE", "/api/v1/media/engine-pairing", "", http.StatusUnauthorized},
		{"POST", "/api/v1/media/recording-ingestions", "paired-engine", http.StatusUnauthorized},
		{"POST", "/api/v1/engine/media/uploads", "", http.StatusNotFound},
		{"POST", "/api/v1/engine/media/uploads/named", "", http.StatusNotFound},
		{"PUT", "/api/v1/engine/media/livestream/program", "", http.StatusNotFound},
		{"GET", "/api/v1/public/livestreams", "", http.StatusNotFound},
		{"GET", "/api/v1/public/livestream-programs", "", http.StatusNotFound},
		{"GET", "/api/v1/public/watch/1", "", http.StatusNotFound},
		{"POST", "/api/v1/media/engines/1", "", http.StatusNotFound},
		{"POST", "/api/v1/media/ingestions", "", http.StatusNotFound},
		{"POST", "/api/v1/media/recordings/1/deliver/whatsapp", "", http.StatusNotFound},
	} {
		t.Run(test.method+" "+test.path, func(t *testing.T) {
			request := httptest.NewRequest(test.method, test.path, nil)
			if test.token != "" {
				request.Header.Set("Authorization", "Bearer "+test.token)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.want {
				t.Fatalf("HTTP %d, want %d: %s", response.Code, test.want, response.Body)
			}
			if test.want == http.StatusTemporaryRedirect && response.Header().Get("Location") != "https://storage.example.test/ad.mp4" {
				t.Fatal("missing ad location")
			}
		})
	}
	request := httptest.NewRequest("POST", media.LivestreamAdUploadPath+"?name=fixture.mp4", strings.NewReader(strings.Repeat("x", 3<<20)))
	request.Header.Set("Authorization", "Bearer paired-engine")
	request.Header.Set("Content-Type", "video/mp4")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("upload with MP4 body over the default request limit: HTTP %d: %s", response.Code, response.Body)
	}
}
