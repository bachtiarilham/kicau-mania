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
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kicau.cloud/control/internal/apperror"
	core "kicau.cloud/control/internal/core/model"
	"kicau.cloud/control/internal/media/model"
)

const gridPrefix = "web-grid-"

var programID = regexp.MustCompile("^[a-f0-9]{32}$")

func (u *UseCase) SetProgram(ctx context.Context, engine core.Record, token string, in model.ProgramRequest) (model.ProgramGrant, error) {
	var grant model.ProgramGrant
	if (in.HasOverview && (!in.PrimaryEnabled || in.Mode == "OFF")) || !validProgramTiles(in) || !programID.MatchString(in.Instance) || (in.Mode != "OFF" && in.Mode != model.ProgramModeAds && in.Mode != model.ProgramModeRound) ||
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
		if previous := text(prior, "instance"); previous != "" && (!owns || in.Mode == "OFF" || (!in.HasOverview && core.Flag(prior, "has_overview"))) {
			if err := u.DB.Exec(tx, "LiveCloseSession", text(prior, "engine_id"), previous, text(prior, "pairing_hash")); err != nil {
				return err
			}
		}
		if in.Mode == "OFF" {
			return u.DB.Exec(tx, "LiveProgramDelete", arena, engineID, in.Instance)
		}
		if in.PrimaryEnabled {
			primary, err := readPrimary(prior)
			if err != nil {
				return err
			}
			if !owns {
				primary = model.PrimaryPlayback{Type: "OVERVIEW"}
			}
			grant.Primary = &primary
		}
		if in.HasOverview {
			destination, err := u.programDestination(arena, engineID, pairing, in.Instance, model.ProgramOverviewPrefix+in.Instance)
			if err != nil {
				return err
			}
			if err := u.upsertProgramGrant(tx, engineID, pairing, in.Instance, destination); err != nil {
				return err
			}
			grant.OverviewURL = destination.url
		}
		if in.Mode == model.ProgramModeRound {
			destination, err := u.programDestination(arena, engineID, pairing, in.Instance, gridPrefix+in.RunID)
			if err != nil {
				return err
			}
			if err := u.upsertProgramGrant(tx, engineID, pairing, in.RunID, destination); err != nil {
				return err
			}
			grant.ChannelID, grant.URL = destination.channel, destination.url
			grant.Focus, err = u.focusDestinations(tx, arena, engineID, pairing, in)
			if err != nil {
				return err
			}
		}
		return u.DB.Exec(tx, "LiveProgramPut", arena, engineID, pairing, in.Instance, in.Mode, in.RunID, string(layout), in.PrimaryEnabled)
	})
	return grant, err
}

type programDestination struct {
	channel, path, password, url string
}

func (u *UseCase) programDestination(arena, engine, pairing, instance, channel string) (programDestination, error) {
	origin, err := url.Parse(u.LiveIngestURL)
	if err != nil || origin.Scheme != "rtmps" || origin.Hostname() == "" || origin.User != nil ||
		(origin.Path != "" && origin.Path != "/") || origin.RawQuery != "" || origin.Fragment != "" || len(u.LiveKey) < 32 {
		return programDestination{}, apperror.ErrUnavailable
	}
	path := "a-" + arena + "-e-" + engine + "-" + channel
	mac := hmac.New(sha256.New, []byte(u.LiveKey))
	mac.Write([]byte(strings.Join([]string{"live/program", pairing, instance, path}, "\x00")))
	password := hex.EncodeToString(mac.Sum(nil))
	origin.Path = "/" + path
	origin.RawQuery = url.Values{"user": {"publisher"}, "pass": {password}}.Encode()
	return programDestination{channel: channel, path: path, password: password, url: origin.String()}, nil
}

func (u *UseCase) upsertProgramGrant(ctx context.Context, engine, pairing, run string, dest programDestination) error {
	return u.DB.Exec(ctx, "LiveProgramUpsertGrant", engine, run, dest.channel, dest.path, hash(dest.password), pairing)
}

func (u *UseCase) focusDestinations(ctx context.Context, arena, engine, pairing string, in model.ProgramRequest) (map[int]string, error) {
	rows, err := u.DB.Many(ctx, "LiveProgramFocusGrants", engine, in.RunID, pairing)
	if err != nil {
		return nil, err
	}
	targets := make(map[int]string, len(rows))
	for _, row := range rows {
		channel := text(row, "channel_id")
		slot, ok := strings.CutPrefix(channel, model.ProgramFocusPrefix+in.RunID+"-")
		index, err := strconv.Atoi(slot)
		if !ok || err != nil || index < 0 || index >= len(in.Tiles) || !in.Tiles[index].Focus {
			continue
		}
		dest, err := u.programDestination(arena, engine, pairing, in.Instance, channel)
		if err != nil {
			return nil, err
		}
		targets[index] = dest.url
	}
	return targets, nil
}

func (u *UseCase) RequestProgramFocus(ctx context.Context, arena, run, slot string) (string, error) {
	arenaID, arenaErr := strconv.ParseInt(arena, 10, 64)
	index, err := strconv.Atoi(slot)
	if arenaErr != nil || arenaID <= 0 || strconv.FormatInt(arenaID, 10) != arena ||
		!programID.MatchString(run) || err != nil || index < 0 || index >= 24 || strconv.Itoa(index) != slot {
		return "", apperror.ErrInvalid
	}
	var path string
	err = u.DB.Do(ctx, func(tx context.Context) error {
		if _, err := u.DB.One(tx, "LiveProgramLockArena", arena); err != nil {
			return err
		}
		prior, err := u.DB.One(tx, "LiveProgramGet", arena)
		if err != nil {
			return err
		}
		if !core.Flag(prior, "active") || text(prior, "mode") != model.ProgramModeRound || text(prior, "run_id") != run {
			return apperror.ErrNotFound
		}
		layout, err := json.Marshal(prior["tiles"])
		if err != nil {
			return err
		}
		var tiles []model.ProgramTile
		if err := json.Unmarshal(layout, &tiles); err != nil {
			return err
		}
		if index >= len(tiles) || !tiles[index].Focus {
			return apperror.ErrNotFound
		}
		engine, pairing := text(prior, "engine_id"), text(prior, "pairing_hash")
		dest, err := u.programDestination(arena, engine, pairing, text(prior, "instance"), model.ProgramFocusPrefix+run+"-"+slot)
		if err != nil {
			return err
		}
		path = dest.path
		return u.upsertProgramGrant(tx, engine, pairing, run, dest)
	})
	if err != nil {
		return "", err
	}
	return path, nil
}

func validProgramTiles(in model.ProgramRequest) bool {
	if len(in.Tiles) > 24 || (in.Mode != model.ProgramModeRound && len(in.Tiles) != 0) {
		return false
	}
	for _, tile := range in.Tiles {
		if utf8.RuneCountInString(tile.DisplayName) > 50 || tile.Number < 0 || tile.Number > 24 || strings.TrimSpace(tile.Name) == "" || len(tile.Name) > 128 ||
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
