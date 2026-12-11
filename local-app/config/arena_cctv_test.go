package config

import (
	"encoding/json"
	"maps"
	"strings"
	"testing"
)

func TestCalibrationPanBounds(t *testing.T) {
	c := ArenaCalibration{WidthPercent: 100, HeightPercent: 100, PanX: -1, PanY: 1}
	if !c.valid() {
		t.Fatal("valid edges rejected")
	}
	c.PanX = -1.01
	if c.valid() {
		t.Fatal("accepted pan outside camera")
	}
	c.PanX = 0
	c.PanY = 1.01
	if c.valid() {
		t.Fatal("accepted pan outside camera")
	}
}

func TestGantanganPositions(t *testing.T) {
	channels := []Channel{
		{ID: "legacy"},
		{ID: "gantangan03"},
		{ID: "gantangan01", GantanganNumber: 19},
		{ID: "gantangan19", GantanganNumber: 1},
		{ID: ArenaCameraID},
	}
	want := map[string]int{"legacy": 2, "gantangan03": 3, "gantangan01": 19, "gantangan19": 1}
	if positions := GantanganPositions(channels); !maps.Equal(positions, want) {
		t.Fatalf("positions = %v, want %v", positions, want)
	}
	channels[2].GantanganNumber = 1
	if validArenaPlacement(channels) {
		t.Fatal("accepted duplicate placement")
	}
}

func TestSameArenaSources(t *testing.T) {
	active := Config{Channels: []Channel{{ID: "gantangan01", Source: "rtsp://192.168.1.20/live"}}}
	next := Config{Channels: []Channel{{
		ID: "gantangan01", Source: active.Channels[0].Source, IP: "192.168.1.20", GantanganNumber: 1,
		Calibration: &ArenaCalibration{WidthPercent: 50, HeightPercent: 75},
	}}}
	if !SameArenaSources(active, next) {
		t.Fatal("saving an existing camera's effective position and address must allow live zoom")
	}
	next.Channels[0].GantanganNumber = 2
	next.Channels[0].DisplayName = "VIP 01"
	if !SameArenaSources(active, next) {
		t.Fatal("moving or renaming a camera must reuse the media sources")
	}
	next.Channels[0].Source += "/other"
	if SameArenaSources(active, next) {
		t.Fatal("a changed RTSP source requires a new runtime")
	}
}

func TestGantanganNameLength(t *testing.T) {
	for _, n := range []int{50, 51} {
		if validArenaPlacement([]Channel{{DisplayName: strings.Repeat("\u00e9", n)}}) != (n <= 50) {
			t.Fatalf("unexpected validation at %d characters", n)
		}
	}
}

func TestPercentCalibration(t *testing.T) {
	for _, tt := range []struct {
		name, data string
		x, y       float64
	}{
		{"independent", `{"width_percent":50,"height_percent":75}`, 0.5, 0.75},
		{"decimal", `{"width_percent":42.5,"height_percent":87.25}`, 0.425, 0.8725},
		{"full frame", `{"width_percent":100,"height_percent":100}`, 1, 1},
		{"missing width", `{"height_percent":75}`, 0, 0},
		{"empty", `{}`, 0, 0},
		{"zero", `{"width_percent":0,"height_percent":75}`, 0, 0},
		{"negative", `{"width_percent":50,"height_percent":-1}`, 0, 0},
		{"over 100", `{"width_percent":100.1,"height_percent":75}`, 0, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var calibration ArenaCalibration
			if err := json.Unmarshal([]byte(tt.data), &calibration); err != nil {
				t.Fatal(err)
			}
			if calibration.valid() != (tt.x > 0) {
				t.Fatalf("unexpected validation for %s", tt.data)
			}
			if tt.x > 0 {
				if x, y := calibration.Crop(); x != tt.x || y != tt.y {
					t.Fatalf("crop = (%g, %g), want (%g, %g)", x, y, tt.x, tt.y)
				}
			}
		})
	}
}
