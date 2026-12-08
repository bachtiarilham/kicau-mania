package config

import (
	"strconv"
	"strings"
)

type ArenaCalibration struct {
	WidthPercent  float64 `json:"width_percent"`
	HeightPercent float64 `json:"height_percent"`
}

func (c *ArenaCalibration) valid() bool {
	return c == nil || (validCropPercent(c.WidthPercent) && validCropPercent(c.HeightPercent))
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
		if n < 0 || n > 24 || (n > 0 && seen[n]) || !channel.Calibration.valid() {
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
