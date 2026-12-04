package model

const MaxAdSize = 128 << 20

type ProgramStatus struct {
	Enabled bool   `json:"enabled"`
	State   string `json:"state"`
}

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
