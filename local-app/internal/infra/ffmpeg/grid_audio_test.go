package ffmpeg

import (
	"bytes"
	"context"
	"io"
	"net"
	"testing"
	"time"
)

type gridAudioTestListener struct {
	net.Listener
	conn net.Conn
}

func (l gridAudioTestListener) Accept() (net.Conn, error) { return l.conn, nil }
func (l gridAudioTestListener) Close() error              { return nil }

func TestGridAudioResumesAfterEncoderBackpressure(t *testing.T) {
	writer, reader := net.Pipe()
	defer reader.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	audio := &gridAudio{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		audio.serve(ctx, gridAudioTestListener{conn: writer})
	}()

	frame := make([]byte, audioFrameBytes)
	readFrame := func() {
		t.Helper()
		if err := reader.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
			t.Fatal(err)
		}
		if _, err := io.ReadFull(reader, frame); err != nil {
			t.Fatal(err)
		}
	}
	readFrame()
	if !bytes.Equal(frame, make([]byte, audioFrameBytes)) {
		t.Fatal("missing camera audio must produce a silent PCM frame")
	}

	select {
	case <-done:
		t.Fatal("grid audio connection closed while the encoder was blocked")
	case <-time.After(1250 * time.Millisecond):
	}
	want := bytes.Repeat([]byte{1}, audioFrameBytes)
	if _, err := audio.Write(want); err != nil {
		t.Fatal(err)
	}
	readFrame()
	readFrame()
	if !bytes.Equal(frame, want) {
		t.Fatal("camera audio did not resume on the original connection")
	}

	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cancelling the grid did not close the audio connection")
	}
}
