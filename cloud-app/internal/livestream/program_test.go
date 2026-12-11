package livestream

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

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
