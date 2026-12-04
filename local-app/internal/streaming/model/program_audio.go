package model

type ProgramAudioCamera struct {
	ChannelID string `json:"channel_id"`
	Name      string `json:"name"`
}

type ProgramAudioSample struct {
	ChannelID string  `json:"channel_id"`
	AtMS      int64   `json:"at_ms"`
	PeakDBFS  float64 `json:"peak_dbfs"`
	RMSDBFS   float64 `json:"rms_dbfs"`
}

type ProgramAudioBatch struct {
	RunID   string               `json:"run_id"`
	Cameras []ProgramAudioCamera `json:"cameras"`
	Samples []ProgramAudioSample `json:"samples"`
}
