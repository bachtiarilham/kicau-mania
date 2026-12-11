package model

const MaxAdSize = 128 << 20

type ProgramStatus struct {
	Enabled bool   `json:"enabled"`
	State   string `json:"state"`
}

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
	URL   string         `json:"url"`
	Focus map[int]string `json:"focus,omitempty"`
}

type ProgramRequest struct {
	Instance string        `json:"instance"`
	Mode     string        `json:"mode"`
	RunID    string        `json:"run_id"`
	Tiles    []ProgramTile `json:"tiles,omitempty"`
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
