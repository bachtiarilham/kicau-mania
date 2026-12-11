package usecase

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.uber.org/zap"
	"kicau.cloud/control/internal/apperror"
	core "kicau.cloud/control/internal/core/model"
	"kicau.cloud/control/internal/infra/logger"
	"kicau.cloud/control/internal/media/model"
)

const maxAds = 24

var liveArenaID = regexp.MustCompile("^[1-9][0-9]{0,18}$")

func (u *UseCase) LiveAds(ctx context.Context, engine core.Record) (model.Playlist, error) {
	row, err := u.DB.One(ctx, "LiveAdsGet", text(engine, "arena_id"))
	var playlist model.Playlist
	if err != nil {
		return playlist, err
	}
	raw, err := json.Marshal(row)
	if err == nil {
		err = json.Unmarshal(raw, &playlist)
	}
	return playlist, err
}

func (u *UseCase) UploadLiveAd(ctx context.Context, engine core.Record, token, name string, body io.Reader) (model.Playlist, error) {
	objects, ok := u.Objects.(model.AdObjects)
	if !ok {
		return model.Playlist{}, apperror.ErrUnavailable
	}
	name = strings.TrimSpace(name)
	if !utf8.ValidString(name) || len(name) > 240 || !strings.HasSuffix(strings.ToLower(name), ".mp4") ||
		strings.ContainsAny(name, "/\\") || strings.ContainsFunc(name, unicode.IsControl) {
		return model.Playlist{}, apperror.ErrInvalid
	}
	file, err := os.CreateTemp("", "live-ad-*.mp4")
	if err != nil {
		return model.Playlist{}, apperror.ErrUnavailable
	}
	defer os.Remove(file.Name())
	defer file.Close()
	size, err := io.Copy(file, io.LimitReader(body, model.MaxAdSize+1))
	if err != nil || size == 0 || size > model.MaxAdSize {
		return model.Playlist{}, apperror.ErrInvalid
	}
	duration, err := probeAdDuration(ctx, file.Name())
	if err != nil {
		return model.Playlist{}, err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return model.Playlist{}, apperror.ErrUnavailable
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return model.Playlist{}, apperror.ErrUnavailable
	}
	ad := model.Ad{ID: hex.EncodeToString(id), Name: name, DurationMS: duration}
	key := adKey(text(engine, "arena_id"), ad.ID)
	if err := objects.PutAd(ctx, key, file, size); err != nil {
		return model.Playlist{}, err
	}
	playlist, err := u.changeLiveAds(ctx, engine, token, func(playlist model.Playlist) ([]model.Ad, error) {
		if len(playlist.Ads) >= maxAds {
			return nil, apperror.ErrConflict
		}
		return append(playlist.Ads, ad), nil
	})
	if errors.Is(err, apperror.ErrConflict) || errors.Is(err, apperror.ErrForbidden) || errors.Is(err, apperror.ErrNotFound) {
		u.deleteAdObject(ctx, objects, key)
	}
	return playlist, err
}

func (u *UseCase) EditLiveAds(ctx context.Context, engine core.Record, token string, edit model.PlaylistEdit) (model.Playlist, error) {
	if edit.IDs == nil || len(edit.IDs) > maxAds {
		return model.Playlist{}, apperror.ErrInvalid
	}
	var removed map[string]model.Ad
	updated, err := u.changeLiveAds(ctx, engine, token, func(playlist model.Playlist) ([]model.Ad, error) {
		if playlist.Revision != edit.Revision {
			return nil, apperror.ErrConflict
		}
		removed = make(map[string]model.Ad, len(playlist.Ads))
		for _, ad := range playlist.Ads {
			removed[ad.ID] = ad
		}
		ads := make([]model.Ad, 0, len(edit.IDs))
		for _, id := range edit.IDs {
			ad, ok := removed[id]
			if !ok {
				return nil, apperror.ErrInvalid
			}
			ads = append(ads, ad)
			delete(removed, id)
		}
		return ads, nil
	})
	if err != nil {
		return model.Playlist{}, err
	}
	if objects, ok := u.Objects.(model.AdObjects); ok {
		for id := range removed {
			u.deleteAdObject(ctx, objects, adKey(text(engine, "arena_id"), id))
		}
	}
	return updated, nil
}

func (u *UseCase) changeLiveAds(ctx context.Context, engine core.Record, token string, edit func(model.Playlist) ([]model.Ad, error)) (model.Playlist, error) {
	var playlist model.Playlist
	arena := text(engine, "arena_id")
	err := u.DB.Do(ctx, func(tx context.Context) error {
		if _, err := u.DB.One(tx, "LiveProgramLockArena", arena); err != nil {
			return err
		}
		if _, err := u.DB.One(tx, "LiveLockEngine", text(engine, "id"), hash(token)); err != nil {
			return err
		}
		current, err := u.LiveAds(tx, engine)
		if err != nil {
			return err
		}
		ads, err := edit(current)
		if err != nil {
			return err
		}
		if len(ads) < len(current.Ads) {
			if err := u.stopPrimaryForRemovedAds(tx, arena, ads); err != nil {
				return err
			}
		}
		raw, err := json.Marshal(ads)
		if err != nil {
			return err
		}
		playlist = model.Playlist{ArenaName: current.ArenaName, Revision: current.Revision + 1, Ads: ads}
		return u.DB.Exec(tx, "LiveAdsPut", arena, playlist.Revision, string(raw))
	})
	return playlist, err
}

func (u *UseCase) PublicLiveAd(ctx context.Context, arena, id string) (string, error) {
	objects, ok := u.Objects.(model.AdObjects)
	if !ok {
		return "", apperror.ErrUnavailable
	}
	if !liveArenaID.MatchString(arena) || !programID.MatchString(id) {
		return "", apperror.ErrNotFound
	}
	if _, err := strconv.ParseInt(arena, 10, 64); err != nil {
		return "", apperror.ErrNotFound
	}
	if _, err := u.DB.One(ctx, "LiveAdPublic", arena, id); err != nil {
		return "", err
	}
	return objects.PlayAd(ctx, adKey(arena, id))
}

func adKey(arena, id string) string { return "livestream-ads/" + arena + "/" + id + ".mp4" }

func (u *UseCase) deleteAdObject(ctx context.Context, objects model.AdObjects, key string) {
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if err := objects.DeleteAd(cleanup, key); err != nil {
		logger.FromContext(ctx).Warn("livestream ad cleanup failed", zap.String("object_key", key))
	}
}

func probeAdDuration(ctx context.Context, path string) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-max_alloc", "16777216", "-protocol_whitelist", "file", "-f", "mov",
		"-show_entries", "format=duration:format_tags=major_brand:stream=codec_type,codec_name", "-of", "json", path)
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return 0, apperror.ErrUnavailable
		}
		if _, ok := err.(*exec.ExitError); !ok {
			return 0, apperror.ErrUnavailable
		}
		return 0, apperror.ErrInvalid
	}
	var probe struct {
		Format struct {
			Duration string
			Tags     struct {
				Brand string `json:"major_brand"`
			}
		}
		Streams []struct {
			Type  string `json:"codec_type"`
			Codec string `json:"codec_name"`
		}
	}
	if json.Unmarshal(out, &probe) != nil {
		return 0, apperror.ErrInvalid
	}
	brand := strings.TrimSpace(probe.Format.Tags.Brand)
	duration, err := strconv.ParseFloat(probe.Format.Duration, 64)
	if err != nil || !(duration > 0 && duration <= 3600) || brand == "" || brand == "qt" {
		return 0, apperror.ErrInvalid
	}
	video := false
	for _, stream := range probe.Streams {
		switch stream.Type {
		case "video":
			if stream.Codec != "h264" {
				return 0, apperror.ErrInvalid
			}
			video = true
		case "audio":
			if stream.Codec != "aac" {
				return 0, apperror.ErrInvalid
			}
		}
	}
	if !video {
		return 0, apperror.ErrInvalid
	}
	return max(1, int64(duration*1000+0.5)), nil
}
