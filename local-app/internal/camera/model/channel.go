package model

type Channel struct {
	PanX            float64 `json:"pan_x,omitempty"`
	PanY            float64 `json:"pan_y,omitempty"`
	ID              string  `json:"id"`
	DisplayName     string  `json:"display_name,omitempty"`
	GantanganNumber int     `json:"gantangan_number,omitempty"`
	CropX           float64 `json:"crop_x,omitempty"`
	CropY           float64 `json:"crop_y,omitempty"`
}

// PlaybackChannel adds public playback information without exposing source credentials.
type PlaybackChannel struct {
	Channel
	RTSP string
}
