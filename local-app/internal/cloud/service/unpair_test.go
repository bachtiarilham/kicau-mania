package service

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"kicau.local/edge/internal/apperror"
	"kicau.local/edge/internal/recording/model"
)

func TestUnpairPreservesStateUntilCloudRevokes(t *testing.T) {
	dir := t.TempDir()
	bridge, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("a", 64)
	var revoked atomic.Bool
	var attempts atomic.Int32
	cloud := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		if r.Method != http.MethodDelete || r.URL.Path != "/api/v1/media/engine-pairing" || r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("incorrect cloud revocation request")
		}
		if !revoked.Swap(true) {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer cloud.Close()
	if err := bridge.Configure(Pairing{Base: cloud.URL, Token: token, EngineID: "engine01", ArenaID: "arena01"}); err != nil {
		t.Fatal(err)
	}
	mapping := Ingestion{ID: "ingestion01", EngineID: "engine01", SessionID: "session01", Mappings: []Mapping{{ChannelID: "g01"}}}
	if err := bridge.Bind(mapping); err != nil {
		t.Fatal(err)
	}
	recording := model.Recording{ID: "recording01", RoundID: "session01", ChannelID: "g01"}
	if err := bridge.Unpair(t.Context(), "engine01", []model.Recording{recording}); !errors.Is(err, apperror.ErrConflict) {
		t.Fatalf("expected pending upload to block unlink: %v", err)
	}
	if err := bridge.Unpair(t.Context(), "engine02", nil); !errors.Is(err, apperror.ErrConflict) || attempts.Load() != 0 {
		t.Fatalf("expected stale engine ID to block unlink: %v", err)
	}
	bridge.progress(recording.ID, Progress{State: "UPLOADED"})
	if err := bridge.Unpair(t.Context(), "engine01", []model.Recording{recording}); err == nil || bridge.Status()["paired"] != true {
		t.Fatalf("failed cloud request lost pairing: %v", err)
	}
	if err := bridge.Unpair(t.Context(), "engine01", []model.Recording{recording}); err != nil || bridge.Status()["paired"] != false {
		t.Fatalf("unlink retry failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "session-session01.json")); err != nil {
		t.Fatalf("old mapping was lost: %v", err)
	}
	if err := bridge.Configure(Pairing{Base: cloud.URL, Token: token, EngineID: "engine02", ArenaID: "arena02"}); err != nil {
		t.Fatal(err)
	}
	recording.ID = "another-recording"
	if err := bridge.PutRecording(t.Context(), recording); !errors.Is(err, model.ErrNotMapped) || attempts.Load() != 2 {
		t.Fatalf("recording from old arena reached a new pairing: %v", err)
	}
}
