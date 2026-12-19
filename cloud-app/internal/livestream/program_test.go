package livestream

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSRTAuthorizationAndPublisherRevocation(t *testing.T) {
	const path = "a-2-e-9-web-grid-0123456789abcdef0123456789abcdef"
	const stale = "a-2-e-9-web-focus-0123456789abcdef0123456789abcdef-0"
	var kick, authorized atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/internal/livestream/authorize":
			authorized.Store(true)
			w.WriteHeader(http.StatusOK)
		case "/internal/livestream/cameras":
			fmt.Fprintf(w, `{"success":true,"data":[{"id":%q,"arena_id":"2","arena_name":"Arena","publisher_id":"current"}]}`, path)
		case "/v3/paths/list":
			fmt.Fprintf(w, `{"pageCount":1,"items":[{"name":%q,"ready":true,"source":{"type":"srtConn","id":"current"}},{"name":%q,"ready":true,"source":{"type":"srtConn","id":"expired"}}]}`, path, stale)
		case "/v3/srt/conns/kick/expired":
			kick.Store(r.Method == http.MethodPost)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	catalog, err := New(nil, server.URL, "", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	catalog.UseCloud(Cloud{Base: server.URL, Key: "test-key"})
	for _, tc := range []struct {
		protocol string
		status   int
	}{{"rtmp", http.StatusUnauthorized}, {"srt", http.StatusOK}} {
		body := fmt.Sprintf(`{"action":"publish","protocol":%q,"path":%q}`, tc.protocol, path)
		response := httptest.NewRecorder()
		catalog.Authorize(response, httptest.NewRequest(http.MethodPost, "/internal/authorize", strings.NewReader(body)))
		if response.Code != tc.status {
			t.Fatalf("protocol %s: status %d", tc.protocol, response.Code)
		}
	}
	_, ready, err := catalog.cloudStatus(t.Context())
	if err != nil || !authorized.Load() || !kick.Load() || !ready[path] || ready[stale] {
		t.Fatalf("SRT publisher reconciliation failed: %v, ready=%v, authorized=%t, kick=%t", err, ready, authorized.Load(), kick.Load())
	}
}

func TestProgramsOnlyExposeHLSWhenGridIsReady(t *testing.T) {
	const grid = "a-2-e-9-web-grid-0123456789abcdef0123456789abcdef"
	const focus = "a-2-e-9-web-focus-0123456789abcdef0123456789abcdef-0"
	const overview = "a-1-e-9-web-overview-0123456789abcdef0123456789abcdef"
	const ad = "abcdef0123456789abcdef0123456789"
	cloud := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/livestream/programs" || r.Header.Get("X-Livestream-Key") != "test-key" {
			t.Error("wrong upstream request")
		}
		fmt.Fprintf(w, `{"success":true,"data":[{"arena_id":"1","arena_name":"First","mode":"ADS","overview_path":"%s","primary":{"type":"OVERVIEW"},"revision":1,"ads":[{"id":"%s","name":"Sponsor.mp4"}]},{"arena_id":"2","arena_name":"Second","mode":"ROUND","revision":0,"ads":[],"path":"%s","run_id":"0123456789abcdef0123456789abcdef","audio_metrics_available":true,"tiles":[{"name":"Gantangan 1","display_name":"VIP 01","focus":true,"x":0,"y":0,"width":0.25,"height":0.25}]}]}`, overview, ad, grid)
	}))
	defer cloud.Close()
	catalog, err := New(nil, "", "", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	catalog.UseCloud(Cloud{Base: cloud.URL, Key: "test-key"})

	waiting, err := catalog.Programs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(waiting) != 2 || waiting[0].Ads[0].URL != "/api/v1/media/livestream-programs/1/ads/"+ad ||
		waiting[0].Primary == nil || waiting[0].Primary.OverviewURL != "" || waiting[0].ServerTimeMS == 0 ||
		waiting[1].StreamURL != "" || waiting[1].AudioMetricsURL != "" || len(waiting[1].Tiles) != 1 ||
		waiting[1].Tiles[0].DisplayName != "VIP 01" ||
		waiting[1].Tiles[0].FocusURL != PublicProgramsPath+"/2/focus/0123456789abcdef0123456789abcdef/0" ||
		waiting[1].Tiles[0].StreamURL != "" {
		t.Fatalf("unexpected catalog before ready: %+v", waiting)
	}
	catalog.ready = map[string]bool{grid: true, focus: true, overview: true}
	playing, err := catalog.Programs(t.Context())
	if err != nil || playing[0].Primary.OverviewURL != PublicHLSPrefix+overview+HLSPlaylistSuffix || len(playing[1].Tiles) != 1 || playing[1].Tiles[0].Name != "Gantangan 1" || playing[1].StreamURL != "/live/"+grid+"/index.m3u8" ||
		playing[1].Tiles[0].StreamURL != "/live/"+focus+"/index.m3u8" ||
		playing[1].AudioMetricsURL != "/api/v1/media/livestream-programs/2/audio-metrics?run_id=0123456789abcdef0123456789abcdef" {
		t.Fatalf("unexpected catalog after ready: %+v, %v", playing, err)
	}
}
