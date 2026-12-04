package model

import (
	"context"
	"io"
)

const MaxAdSize = 128 << 20

const (
	LivestreamProgramsPath = "/api/v1/media/livestream-programs"
	LivestreamAdUploadPath = LivestreamProgramsPath + "/current/ads"
	ProgramModeAds         = "ADS"
	ProgramModeRound       = "ROUND"
)

type ProgramRequest struct {
	Instance string `json:"instance"`
	Mode     string `json:"mode"`
	RunID    string `json:"run_id"`
}

type Ad struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Playlist struct {
	ArenaName string `json:"arena_name"`
	Revision  int64  `json:"revision"`
	Ads       []Ad   `json:"ads"`
}

type PlaylistEdit struct {
	Revision int64    `json:"revision"`
	IDs      []string `json:"ids"`
}

type AdObjects interface {
	PutAd(context.Context, string, io.ReadSeeker, int64) error
	DeleteAd(context.Context, string) error
	PlayAd(context.Context, string) (string, error)
}
