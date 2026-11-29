package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"kicau.local/edge/internal/recording/model"
)

type testBroadcast struct {
	fail        bool
	open, close chan string
}

func (b testBroadcast) OpenPublicBroadcast(_ context.Context, id string, _ []string, _ time.Duration) (map[string]string, error) {
	b.open <- id
	if b.fail {
		return nil, errors.New("cloud unavailable")
	}
	return map[string]string{"one": "rtmps://ingest.example.test/one?user=publisher&pass=private-fixture"}, nil
}

func (b testBroadcast) ClosePublicBroadcast(_ context.Context, id string) error {
	b.close <- id
	return nil
}

type testPublicRelay struct {
	fixtureRestream
	started, stopped chan string
}

func (r testPublicRelay) StartPublicRestream(channel, target, url string) error {
	if channel != "one" || !strings.Contains(url, "private-fixture") {
		return errors.New("invalid grant")
	}
	r.started <- target
	return nil
}

func (r testPublicRelay) StopRestream(target string) error {
	r.stopped <- target
	return nil
}

func expectBroadcastEvent(t *testing.T, ch <-chan string, value string) {
	t.Helper()
	select {
	case got := <-ch:
		if got != value {
			t.Fatalf("event = %q, want %q", got, value)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("missing event %q", value)
	}
}

func TestPublicBroadcastFollowsRecordingSession(t *testing.T) {
	for _, tc := range []struct {
		name          string
		enabled, fail bool
	}{
		{"private", false, false}, {"public", true, false}, {"cloud unavailable", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u, _, _, _ := sessionFixture(t)
			b := testBroadcast{fail: tc.fail, open: make(chan string, 1), close: make(chan string, 1)}
			r := testPublicRelay{started: make(chan string, 1), stopped: make(chan string, 1)}
			u.opts.PublicBroadcasts, u.restreams = b, r
			if err := u.Start(); err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			const id = "round-test"
			if _, err := u.StartSession(ctx, model.StartRequest{ID: id, Channels: []string{"one"}, PublicBroadcast: tc.enabled}); err != nil {
				t.Fatal(err)
			}
			s := awaitState(t, u, id, "RUNNING")
			if tc.enabled {
				expectBroadcastEvent(t, b.open, id)
			}
			if tc.enabled && !tc.fail {
				expectBroadcastEvent(t, r.started, "live-one")
			}
			if tc.fail {
				expectBroadcastEvent(t, b.close, id)
				s = awaitState(t, u, id, "RUNNING")
				if s.PublicBroadcastState != "FAILED" {
					t.Fatalf("broadcast phase = %q", s.PublicBroadcastState)
				}
			}
			data, err := json.Marshal(s)
			if err != nil || strings.Contains(string(data), "private-fixture") {
				t.Fatal("session contains publisher credential")
			}
			if _, err := u.StopSession(ctx, id); err != nil {
				t.Fatal(err)
			}
			awaitState(t, u, id, "STOPPED")
			if tc.enabled && !tc.fail {
				expectBroadcastEvent(t, r.stopped, "live-one")
				expectBroadcastEvent(t, b.close, id)
			}
			if !tc.enabled && (len(b.open) != 0 || len(r.started) != 0) {
				t.Fatal("private session started public broadcast")
			}
		})
	}
}
