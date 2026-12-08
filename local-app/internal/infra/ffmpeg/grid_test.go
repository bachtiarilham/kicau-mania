package ffmpeg

import (
	"bytes"
	"kicau.local/edge/internal/streaming/model"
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

func TestProgramTilesUseTheEncodedGridPositions(t *testing.T) {
	cameras := make([]model.ProgramAudioCamera, 9)
	cameras[8].Name = "Gantangan 9"
	tiles := ProgramTiles(cameras, []int{12})
	if len(tiles) != 9 || tiles[0].Number != 12 || tiles[8].Name != "Gantangan 9" {
		t.Fatalf("unexpected tiles: %+v", tiles)
	}
	tile := tiles[8]
	if tile.X != 0 || tile.Y != 510.0/720 || tile.Width != 0.25 || tile.Height != 180.0/720 {
		t.Fatalf("unexpected geometry of the first camera in row three: %+v", tile)
	}
}
