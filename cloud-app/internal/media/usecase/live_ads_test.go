package usecase_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"kicau.cloud/control/internal/apperror"
	core "kicau.cloud/control/internal/core/model"
	"kicau.cloud/control/internal/media/model"
	"kicau.cloud/control/internal/media/usecase"
)

func TestLivePlaylistUsesArenaAndRejectsStaleRevision(t *testing.T) {
	const arena = "76"
	engine := core.Record{"arena_id": arena, "id": "12"}
	db := &mockData{
		oneFn: func(_ context.Context, query string, args ...any) (core.Record, error) {
			switch query {
			case "LiveLockEngine":
				if args[0] != "12" {
					t.Errorf("unexpected engine: %v", args)
				}
			case "LiveProgramLockArena", "LiveAdsGet":
				if args[0] != arena {
					t.Errorf("unexpected arena: %v", args)
				}
			}
			return core.Record{"arena_name": "Arena 76", "revision": 7, "ads": []model.Ad{{ID: "a", Name: "A.mp4"}, {ID: "b", Name: "B.mp4"}}}, nil
		},
		execFn: func(_ context.Context, query string, args ...any) error {
			if query != "LiveAdsPut" || args[0] != arena || args[1] != int64(8) {
				t.Errorf("unexpected write: %s %v", query, args)
			}
			var ads []model.Ad
			if err := json.Unmarshal([]byte(args[2].(string)), &ads); err != nil || len(ads) != 1 || ads[0].ID != "b" {
				t.Errorf("unexpected playlist: %s", args[2])
			}
			return nil
		},
	}
	u := usecase.UseCase{DB: db}
	if _, err := u.EditLiveAds(t.Context(), engine, "token", model.PlaylistEdit{Revision: 6, IDs: []string{"b"}}); !errors.Is(err, apperror.ErrConflict) {
		t.Fatalf("stale update returned %v", err)
	}
	if _, err := u.EditLiveAds(t.Context(), engine, "token", model.PlaylistEdit{Revision: 7, IDs: []string{"foreign"}}); !errors.Is(err, apperror.ErrInvalid) {
		t.Fatalf("foreign ad returned %v", err)
	}
	playlist, err := u.EditLiveAds(t.Context(), engine, "token", model.PlaylistEdit{Revision: 7, IDs: []string{"b"}})
	if err != nil || playlist.Revision != 8 || len(playlist.Ads) != 1 || playlist.Ads[0].ID != "b" {
		t.Fatalf("unexpected update: %+v, %v", playlist, err)
	}
}

type testAdObjects struct {
	model.Objects
	fail     func()
	putError error
	puts     int
}

func (o *testAdObjects) PutAd(_ context.Context, _ string, _ io.ReadSeeker, _ int64) error {
	o.puts++
	if o.fail != nil {
		o.fail()
	}
	return o.putError
}
func (*testAdObjects) DeleteAd(context.Context, string) error { return nil }
func (*testAdObjects) PlayAd(context.Context, string) (string, error) {
	return "https://storage.test/ad.mp4", nil
}

func TestUploadPublishesOnlyAfterObjectStorageSucceeds(t *testing.T) {
	for _, tool := range []string{"ffprobe", "ffmpeg"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is unavailable")
		}
	}
	fixture := filepath.Join(t.TempDir(), "video.mp4")
	cmd := exec.CommandContext(t.Context(), "ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=size=160x90:rate=10",
		"-t", "1", "-c:v", "libx264", "-pix_fmt", "yuv420p", fixture)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("create sample: %v %s", err, out)
	}
	file, err := os.Open(fixture)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	objects := &testAdObjects{putError: apperror.ErrUnavailable}
	writes := 0
	u := usecase.UseCase{Objects: objects, DB: &mockData{execFn: func(context.Context, string, ...any) error {
		writes++
		return nil
	}}}
	engine := core.Record{"arena_id": "1", "id": "2"}
	if _, err := u.UploadLiveAd(t.Context(), engine, "token", "ad.mp4", file); !errors.Is(err, apperror.ErrUnavailable) || writes != 0 || objects.puts != 1 {
		t.Fatalf("storage failure changed playlist: err=%v writes=%d puts=%d", err, writes, objects.puts)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	objects.putError = nil
	playlist, err := u.UploadLiveAd(t.Context(), engine, "token", "ad.mp4", file)
	if err != nil || writes != 1 || len(playlist.Ads) != 1 || playlist.Ads[0].Name != "ad.mp4" {
		t.Fatalf("upload not published: %+v %v %d", playlist, err, writes)
	}
}

func TestCorruptMP4DoesNotReachStorageOrPlaylist(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe is unavailable")
	}
	objects := &testAdObjects{fail: func() { t.Error("invalid MP4 reached object storage") }}
	u := usecase.UseCase{Objects: objects, DB: &mockData{execFn: func(context.Context, string, ...any) error {
		t.Error("invalid MP4 reached the playlist")
		return nil
	}}}
	_, err := u.UploadLiveAd(t.Context(), core.Record{"arena_id": "1"}, "token", "broken.mp4", strings.NewReader("broken"))
	if !errors.Is(err, apperror.ErrInvalid) {
		t.Fatalf("corrupt MP4 returned %v", err)
	}
}
