package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"time"

	"kicau.cloud/control/internal/apperror"
	core "kicau.cloud/control/internal/core/model"
	"kicau.cloud/control/internal/media/model"
)

func readPrimary(row core.Record) (model.PrimaryPlayback, error) {
	out := model.PrimaryPlayback{Type: "OVERVIEW"}
	if row["primary"] == nil {
		return out, nil
	}
	raw, err := json.Marshal(row["primary"])
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	return out, err
}

func activePrimary(row core.Record, engine, pairing, instance string) (model.PrimaryPlayback, error) {
	if !core.Flag(row, "active") || !core.Flag(row, "primary_enabled") ||
		text(row, "instance") != instance || text(row, "engine_id") != engine || text(row, "pairing_hash") != pairing {
		return model.PrimaryPlayback{}, apperror.ErrConflict
	}
	return readPrimary(row)
}

func (u *UseCase) SetProgramPrimary(ctx context.Context, engine core.Record, token string, in model.PrimaryCommand) (model.PrimaryPlayback, error) {
	var out model.PrimaryPlayback
	if !programID.MatchString(in.Instance) || !programID.MatchString(in.CommandID) ||
		(in.ExpectedID != "" && !programID.MatchString(in.ExpectedID)) {
		return out, apperror.ErrInvalid
	}
	switch in.Type {
	case "OVERVIEW", "PLAYLIST":
		if in.VideoID != "" {
			return out, apperror.ErrInvalid
		}
	case "VIDEO":
		if !programID.MatchString(in.VideoID) {
			return out, apperror.ErrInvalid
		}
	default:
		return out, apperror.ErrInvalid
	}
	arena, engineID, pairing := text(engine, "arena_id"), text(engine, "id"), hash(token)
	row, err := u.DB.One(ctx, "LiveProgramGet", arena)
	if err != nil {
		return out, err
	}
	prior, err := activePrimary(row, engineID, pairing, in.Instance)
	if err != nil || prior.PlaybackID == in.CommandID {
		return prior, err
	}
	if prior.PlaybackID != in.ExpectedID {
		return out, apperror.ErrConflict
	}

	var playlist model.Playlist
	var selected []model.Ad
	backfilled := false
	if in.Type != "OVERVIEW" {
		playlist, err = u.LiveAds(ctx, engine)
		if err != nil {
			return out, err
		}
		for i, ad := range playlist.Ads {
			if in.Type == "VIDEO" && ad.ID != in.VideoID {
				continue
			}
			if ad.DurationMS == 0 {
				ad.DurationMS, err = u.existingAdDuration(ctx, arena, ad.ID)
				if err != nil {
					return out, err
				}
				playlist.Ads[i] = ad
				backfilled = true
			}
			selected = append(selected, ad)
		}
		if len(selected) == 0 {
			return out, apperror.ErrNotFound
		}
	}
	err = u.DB.Do(ctx, func(tx context.Context) error {
		if _, err := u.DB.One(tx, "LiveProgramLockArena", arena); err != nil {
			return err
		}
		if _, err := u.DB.One(tx, "LiveLockEngine", engineID, pairing); err != nil {
			return err
		}
		row, err := u.DB.One(tx, "LiveProgramGet", arena)
		if err != nil {
			return err
		}
		prior, err := activePrimary(row, engineID, pairing, in.Instance)
		if err != nil {
			return err
		}
		if prior.PlaybackID == in.CommandID {
			out = prior
			return nil
		}
		if prior.PlaybackID != in.ExpectedID {
			return apperror.ErrConflict
		}
		if len(selected) > 0 {
			current, err := u.LiveAds(tx, engine)
			if err != nil {
				return err
			}
			if current.Revision != playlist.Revision {
				return apperror.ErrConflict
			}
			if backfilled {
				raw, err := json.Marshal(playlist.Ads)
				if err != nil {
					return err
				}
				if err := u.DB.Exec(tx, "LiveAdsPut", arena, playlist.Revision+1, string(raw)); err != nil {
					return err
				}
			}
		}
		out = model.PrimaryPlayback{Type: in.Type, PlaybackID: in.CommandID, Videos: selected}
		if len(selected) > 0 {
			out.StartedAtMS = time.Now().UnixMilli()
		}
		return u.saveProgramPrimary(tx, arena, in.Instance, out)
	})
	return out, err
}

func (u *UseCase) saveProgramPrimary(ctx context.Context, arena, instance string, value model.PrimaryPlayback) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return u.DB.Exec(ctx, "LiveProgramSetPrimary", arena, instance, string(raw))
}

func (u *UseCase) stopPrimaryForRemovedAds(ctx context.Context, arena string, ads []model.Ad) error {
	row, err := u.DB.One(ctx, "LiveProgramGet", arena)
	if err != nil {
		if errors.Is(err, apperror.ErrNotFound) {
			return nil
		}
		return err
	}
	primary, err := readPrimary(row)
	if err != nil {
		return err
	}
	for _, active := range primary.Videos {
		if !slices.ContainsFunc(ads, func(ad model.Ad) bool { return ad.ID == active.ID }) {
			return u.saveProgramPrimary(ctx, arena, text(row, "instance"), model.PrimaryPlayback{Type: "OVERVIEW", PlaybackID: primary.PlaybackID})
		}
	}
	return nil
}

func (u *UseCase) existingAdDuration(ctx context.Context, arena, id string) (int64, error) {
	storage, ok := u.Objects.(interface {
		OpenAd(context.Context, string) (io.ReadCloser, error)
	})
	if !ok || !programID.MatchString(id) {
		return 0, apperror.ErrUnavailable
	}
	video, err := storage.OpenAd(ctx, adKey(arena, id))
	if err != nil {
		return 0, err
	}
	defer video.Close()
	file, err := os.CreateTemp("", "live-ad-probe-*.mp4")
	if err != nil {
		return 0, apperror.ErrUnavailable
	}
	defer os.Remove(file.Name())
	size, err := io.Copy(file, io.LimitReader(video, model.MaxAdSize+1))
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		return 0, apperror.ErrUnavailable
	}
	if size == 0 || size > model.MaxAdSize {
		return 0, apperror.ErrInvalid
	}
	return probeAdDuration(ctx, file.Name())
}
