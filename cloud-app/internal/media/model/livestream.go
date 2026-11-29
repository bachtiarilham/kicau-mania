package model

type LiveRequest struct {
	SessionID       string   `json:"session_id"`
	Channels        []string `json:"channels"`
	DurationSeconds int      `json:"duration_seconds"`
}

type LiveGrant struct {
	ChannelID string `json:"channel_id"`
	URL       string `json:"url"`
}
