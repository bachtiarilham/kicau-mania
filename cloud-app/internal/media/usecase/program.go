package usecase

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"

	"kicau.cloud/control/internal/apperror"
	core "kicau.cloud/control/internal/core/model"
	"kicau.cloud/control/internal/media/model"
)

const gridPrefix = "web-grid-"

var programID = regexp.MustCompile("^[a-f0-9]{32}$")

func (u *UseCase) SetProgram(ctx context.Context, engine core.Record, token string, in model.ProgramRequest) (model.LiveGrant, error) {
	var grant model.LiveGrant
	if !validProgramTiles(in) || !programID.MatchString(in.Instance) || (in.Mode != "OFF" && in.Mode != model.ProgramModeAds && in.Mode != model.ProgramModeRound) ||
		(in.Mode == model.ProgramModeRound && !programID.MatchString(in.RunID)) || (in.Mode != model.ProgramModeRound && in.RunID != "") {
		return grant, apperror.ErrInvalid
	}
	tiles := in.Tiles
	if len(tiles) == 0 {
		tiles = []model.ProgramTile{}
	}
	layout, err := json.Marshal(tiles)
	if err != nil {
		return grant, apperror.ErrInvalid
	}
	arena, engineID, pairing := text(engine, "arena_id"), text(engine, "id"), hash(token)
	err = u.DB.Do(ctx, func(tx context.Context) error {
		if _, err := u.DB.One(tx, "LiveProgramLockArena", arena); err != nil {
			return err
		}
		if _, err := u.DB.One(tx, "LiveLockEngine", engineID, pairing); err != nil {
			return err
		}
		prior, err := u.DB.One(tx, "LiveProgramGet", arena)
		if err != nil && !errors.Is(err, apperror.ErrNotFound) {
			return err
		}
		owns := text(prior, "instance") == in.Instance && text(prior, "engine_id") == engineID && text(prior, "pairing_hash") == pairing
		if in.Mode == "OFF" && !owns {
			return nil
		}
		if core.Flag(prior, "active") && !owns {
			return apperror.ErrConflict
		}
		if run := text(prior, "run_id"); run != "" && (run != in.RunID || !owns) {
			if err := u.DB.Exec(tx, "LiveCloseSession", text(prior, "engine_id"), run, text(prior, "pairing_hash")); err != nil {
				return err
			}
		}
		if in.Mode == "OFF" {
			return u.DB.Exec(tx, "LiveProgramDelete", arena, engineID, in.Instance)
		}
		if in.Mode == model.ProgramModeRound {
			origin, err := url.Parse(u.LiveIngestURL)
			if err != nil || origin.Scheme != "rtmps" || origin.Hostname() == "" || origin.User != nil ||
				(origin.Path != "" && origin.Path != "/") || origin.RawQuery != "" || origin.Fragment != "" || len(u.LiveKey) < 32 {
				return apperror.ErrUnavailable
			}
			channel := gridPrefix + in.RunID
			path := "a-" + arena + "-e-" + engineID + "-" + channel
			mac := hmac.New(sha256.New, []byte(u.LiveKey))
			mac.Write([]byte(strings.Join([]string{"live/program", pairing, in.Instance, path}, "\x00")))
			password := hex.EncodeToString(mac.Sum(nil))
			origin.Path = "/" + path
			origin.RawQuery = url.Values{"user": {"publisher"}, "pass": {password}}.Encode()
			if err := u.DB.Exec(tx, "LiveProgramUpsertGrant", engineID, in.RunID, channel, path, hash(password), pairing); err != nil {
				return err
			}
			grant = model.LiveGrant{ChannelID: channel, URL: origin.String()}
		}
		return u.DB.Exec(tx, "LiveProgramPut", arena, engineID, pairing, in.Instance, in.Mode, in.RunID, string(layout))
	})
	return grant, err
}

func validProgramTiles(in model.ProgramRequest) bool {
	if len(in.Tiles) > 24 || (in.Mode != model.ProgramModeRound && len(in.Tiles) != 0) {
		return false
	}
	for _, tile := range in.Tiles {
		if tile.Number < 0 || tile.Number > 24 || strings.TrimSpace(tile.Name) == "" || len(tile.Name) > 128 ||
			!(tile.X >= 0 && tile.Y >= 0 && tile.Width > 0 && tile.Height > 0 &&
				tile.X+tile.Width <= 1.000001 && tile.Y+tile.Height <= 1.000001) {
			return false
		}
	}
	return true
}

func (u *UseCase) LivePrograms(ctx context.Context) ([]core.Record, error) {
	rows, err := u.DB.Many(ctx, "LiveProgramCatalog")
	if err != nil || u.AudioMetrics == nil {
		return rows, err
	}
	check, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	defer cancel()
	for _, row := range rows {
		if check.Err() != nil {
			break
		}
		if text(row, "path") != "" && text(row, "mode") == model.ProgramModeRound &&
			u.AudioMetrics.Available(check, text(row, "arena_id"), text(row, "run_id")) {
			row["audio_metrics_available"] = true
		}
	}
	return rows, nil
}
