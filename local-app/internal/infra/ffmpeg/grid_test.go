package ffmpeg

import (
	"bytes"
	"testing"
	"time"
)

func TestGridUsesPlaceholderForOfflineTile(t *testing.T) {
	layout := layoutGrid(24)
	size := layout.width * layout.height * 3
	frame := make([]byte, gridWidth*gridHeight*3)
	tile := gridTile{pending: make([]byte, 0, size), latest: make([]byte, 0, size), size: size}
	input := bytes.Repeat([]byte{127}, size)
	for _, part := range [][]byte{input[:17], input[17:]} {
		_, _ = tile.Write(part)
	}
	x, y := layout.position(23)
	offset := (y*gridWidth + x) * 3
	tile.draw(frame, x, y, layout.width, layout.height, time.Now())
	if frame[offset] != 127 {
		t.Fatal("camera frame did not reach its tile")
	}
	tile.draw(frame, x, y, layout.width, layout.height, time.Now().Add(5*time.Second))
	if frame[offset] != 30 {
		t.Fatal("offline camera did not become a placeholder")
	}
}
