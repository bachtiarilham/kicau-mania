package model

const (
	AudioMetricsSuffix    = "/audio-metrics"
	AudioMetricIntervalMS = 200
	AudioMetricMaxCameras = 24
)

type AudioMetricCamera struct {
	ChannelID string `json:"channel_id"`
	Name      string `json:"name"`
}

type AudioMetricPoint struct {
	AtMS     int64   `json:"at_ms"`
	PeakDBFS float64 `json:"peak_dbfs"`
	RMSDBFS  float64 `json:"rms_dbfs"`
}

type AudioMetricSample struct {
	ChannelID string `json:"channel_id"`
	AudioMetricPoint
}

type AudioMetricBatch struct {
	RunID   string              `json:"run_id"`
	Cameras []AudioMetricCamera `json:"cameras"`
	Samples []AudioMetricSample `json:"samples"`
}

type AudioMetricSeries struct {
	AudioMetricCamera
	Samples []AudioMetricPoint `json:"samples"`
}

type AudioMetricHistory struct {
	RunID   string              `json:"run_id"`
	Cameras []AudioMetricSeries `json:"cameras"`
}
