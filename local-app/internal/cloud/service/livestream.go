package service

import (
	"context"
	"net/http"
	"time"

	"kicau.local/edge/internal/apperror"
)

func (b *Bridge) OpenPublicBroadcast(ctx context.Context, id string, channels []string, duration time.Duration) (map[string]string, error) {
	pairing, err := b.broadcastPairing()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var grants []struct {
		ChannelID string `json:"channel_id"`
		URL       string `json:"url"`
	}
	err = b.call(ctx, pairing, http.MethodPost, "/livestream-sessions", map[string]any{
		"session_id": id, "channels": channels, "duration_seconds": int(duration / time.Second),
	}, &grants)
	if err != nil {
		return nil, err
	}
	destinations := make(map[string]string, len(grants))
	for _, grant := range grants {
		destinations[grant.ChannelID] = grant.URL
	}
	return destinations, nil
}

func (b *Bridge) ClosePublicBroadcast(ctx context.Context, id string) error {
	pairing, err := b.broadcastPairing()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var response any
	return b.call(ctx, pairing, http.MethodDelete, "/livestream-sessions/"+id, nil, &response)
}

func (b *Bridge) broadcastPairing() (Pairing, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var pairing Pairing
	if err := b.load("pairing.bin", &pairing, true); err != nil {
		return pairing, apperror.ErrUnavailable
	}
	return pairing, nil
}
