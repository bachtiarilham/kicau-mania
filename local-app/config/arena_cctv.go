package config

import (
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

func SameArenaSources(active, next Config) bool {
	if active.Listen != next.Listen || active.RTSPListen != next.RTSPListen ||
		active.LANServerIP != next.LANServerIP || active.NVRIP != next.NVRIP ||
		active.RecordingsDir != next.RecordingsDir || !slices.Equal(active.JudgeReadCIDRs, next.JudgeReadCIDRs) ||
		!maps.Equal(active.Destinations, next.Destinations) || len(active.Channels) != len(next.Channels) {
		return false
	}
	byID := make(map[string]Channel, len(active.Channels))
	for _, channel := range active.Channels {
		byID[channel.ID] = channel
	}
	for _, channel := range next.Channels {
		old, found := byID[channel.ID]
		if !found || old.Source != channel.Source || arenaCameraAddress(old) != arenaCameraAddress(channel) || old.MAC != channel.MAC ||
			!sameHasAudio(old.HasAudio, channel.HasAudio) {
			return false
		}
	}
	return true
}

func arenaCameraAddress(channel Channel) string {
	if channel.IP != "" {
		return channel.IP
	}
	source, err := url.Parse(channel.Source)
	if err != nil {
		return ""
	}
	return source.Hostname()
}

func sameHasAudio(a, b *bool) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

type ArenaCalibration struct {
	PanX          float64 `json:"pan_x,omitempty"`
	PanY          float64 `json:"pan_y,omitempty"`
	WidthPercent  float64 `json:"width_percent"`
	HeightPercent float64 `json:"height_percent"`
}

func (c *ArenaCalibration) valid() bool {
	return c == nil || (c.PanX >= -1 && c.PanX <= 1 && c.PanY >= -1 && c.PanY <= 1 && validCropPercent(c.WidthPercent) && validCropPercent(c.HeightPercent))
}

func validCropPercent(value float64) bool {
	return value/100 > 0 && value <= 100
}

func (c *ArenaCalibration) Crop() (x, y float64) {
	if c == nil {
		return 1, 1
	}
	return c.WidthPercent / 100, c.HeightPercent / 100
}

func validArenaPlacement(channels []Channel) bool {
	var seen [25]bool
	for _, channel := range channels {
		n := channel.GantanganNumber
		if utf8.RuneCountInString(channel.DisplayName) > 50 || n < 0 || n > 24 || (n > 0 && seen[n]) || !channel.Calibration.valid() {
			return false
		}
		if channel.ID == ArenaCameraID && (n != 0 || channel.Calibration != nil) {
			return false
		}
		if n > 0 {
			seen[n] = true
		}
	}
	return true
}

func GantanganPositions(channels []Channel) map[string]int {
	positions := make(map[string]int, len(channels))
	var occupied [25]bool
	for _, channel := range channels {
		if n := channel.GantanganNumber; channel.ID != ArenaCameraID && n >= 1 && n <= 24 {
			positions[channel.ID] = n
			occupied[n] = true
		}
	}
	for _, channel := range channels {
		suffix, ok := strings.CutPrefix(channel.ID, "gantangan")
		if !ok || len(suffix) != 2 || positions[channel.ID] != 0 || suffix[0] < '0' || suffix[0] > '9' || suffix[1] < '0' || suffix[1] > '9' {
			continue
		}
		n, _ := strconv.Atoi(suffix)
		if n >= 1 && n <= 24 && !occupied[n] {
			positions[channel.ID] = n
			occupied[n] = true
		}
	}
	next := 1
	for _, channel := range channels {
		if channel.ID == ArenaCameraID || positions[channel.ID] != 0 {
			continue
		}
		for next <= 24 && occupied[next] {
			next++
		}
		if next > 24 {
			break
		}
		positions[channel.ID] = next
		occupied[next] = true
	}
	return positions
}
