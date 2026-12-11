package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"time"

	"kicau.local/edge/internal/apperror"
	"kicau.local/edge/internal/streaming/model"
)

const (
	currentProgramPath = "/livestream-programs/current"
	adPlaylistPath     = currentProgramPath + "/ad-playlist"
	adUploadPath       = currentProgramPath + "/ads"
)

func (b *Bridge) ProgramPairing() (string, error) {
	p, err := b.broadcastPairing()
	return p.ArenaID, err
}

func (b *Bridge) WaitForFocus(ctx context.Context, arena, run string) (bool, error) {
	p, err := b.broadcastPairing()
	if err != nil {
		return false, err
	}
	if p.ArenaID != arena {
		return false, apperror.ErrConflict
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var result struct {
		Changed bool `json:"changed"`
	}
	err = b.call(ctx, p, http.MethodGet, currentProgramPath+"/focus-events?run_id="+url.QueryEscape(run), nil, &result)
	return result.Changed, err
}

func (b *Bridge) SendProgramAudio(ctx context.Context, batch model.ProgramAudioBatch) error {
	p, err := b.broadcastPairing()
	if err != nil {
		return err
	}
	return b.call(ctx, p, http.MethodPost, currentProgramPath+"/audio-metrics", batch, nil)
}

func (b *Bridge) UpdateProgram(ctx context.Context, arena string, input model.ProgramRequest) (model.ProgramGrant, error) {
	p, err := b.broadcastPairing()
	if err != nil {
		return model.ProgramGrant{}, err
	}
	if p.ArenaID != arena {
		return model.ProgramGrant{}, apperror.ErrConflict
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var grant model.ProgramGrant
	err = b.call(ctx, p, http.MethodPut, currentProgramPath, input, &grant)
	return grant, err
}

func (b *Bridge) SetPrimary(ctx context.Context, arena string, input model.PrimaryCommand) (model.PrimaryPlayback, error) {
	var result model.PrimaryPlayback
	pairing, err := b.broadcastPairing()
	if err != nil {
		return result, err
	}
	if pairing.ArenaID != arena {
		return result, apperror.ErrConflict
	}
	err = b.call(ctx, pairing, http.MethodPut, currentProgramPath+"/primary", input, &result)
	return result, err
}

func (b *Bridge) LiveAds(ctx context.Context) (model.Playlist, error) {
	var out model.Playlist
	p, err := b.broadcastPairing()
	if err != nil {
		return out, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	err = b.call(ctx, p, http.MethodGet, adPlaylistPath, nil, &out)
	return out, err
}

func (b *Bridge) EditLiveAds(ctx context.Context, edit model.PlaylistEdit) (model.Playlist, error) {
	var out model.Playlist
	p, err := b.broadcastPairing()
	if err != nil {
		return out, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	err = b.call(ctx, p, http.MethodPut, adPlaylistPath, edit, &out)
	return out, err
}

func (b *Bridge) UploadLiveAd(ctx context.Context, name string, body io.Reader, size int64) (model.Playlist, error) {
	var out model.Playlist
	p, err := b.broadcastPairing()
	if err != nil {
		return out, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.Base+"/media"+adUploadPath+"?"+url.Values{"name": {name}}.Encode(), body)
	if err != nil {
		return out, apperror.ErrInvalid
	}
	req.ContentLength = size
	req.Header.Set("Content-Type", "video/mp4")
	req.Header.Set("Authorization", "Bearer "+p.Token)
	resp, err := b.client.Do(req)
	if err != nil {
		return out, apperror.ErrUnavailable
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return out, apperror.ErrForbidden
	case http.StatusBadRequest, http.StatusRequestEntityTooLarge:
		return out, apperror.ErrInvalid
	case http.StatusConflict:
		return out, apperror.ErrConflict
	case http.StatusOK:
		var env struct {
			Success bool           `json:"success"`
			Data    model.Playlist `json:"data"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&env) == nil && env.Success {
			return env.Data, nil
		}
	}
	return out, apperror.ErrUnavailable
}
