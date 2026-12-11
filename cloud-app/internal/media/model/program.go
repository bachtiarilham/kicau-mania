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
	ProgramFocusPrefix     = "web-focus-"
	ProgramOverviewPrefix  = "web-overview-"
)

type ProgramTile struct {
	DisplayName string  `json:"display_name,omitempty"`
	Focus       bool    `json:"focus,omitempty"`
	Number      int     `json:"number,omitempty"`
	Name        string  `json:"name"`
	X           float64 `json:"x"`
	Y           float64 `json:"y"`
	Width       float64 `json:"width"`
	Height      float64 `json:"height"`
}

type ProgramGrant struct {
	OverviewURL string           `json:"overview_url,omitempty"`
	Primary     *PrimaryPlayback `json:"primary,omitempty"`
	ChannelID   string           `json:"channel_id"`
	URL         string           `json:"url"`
	Focus       map[int]string   `json:"focus,omitempty"`
}

type ProgramRequest struct {
	PrimaryEnabled bool          `json:"primary_enabled,omitempty"`
	HasOverview    bool          `json:"has_overview,omitempty"`
	Instance       string        `json:"instance"`
	Mode           string        `json:"mode"`
	RunID          string        `json:"run_id"`
	Tiles          []ProgramTile `json:"tiles,omitempty"`
}

type PrimaryCommand struct {
	Instance   string `json:"instance,omitempty"`
	CommandID  string `json:"command_id"`
	ExpectedID string `json:"expected_id,omitempty"`
	Type       string `json:"type"`
	VideoID    string `json:"video_id,omitempty"`
}

type PrimaryPlayback struct {
	Type        string `json:"type"`
	PlaybackID  string `json:"playback_id,omitempty"`
	StartedAtMS int64  `json:"started_at_ms,omitempty"`
	Videos      []Ad   `json:"videos,omitempty"`
}

type Ad struct {
	DurationMS int64  `json:"duration_ms,omitempty"`
	ID         string `json:"id"`
	Name       string `json:"name"`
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
