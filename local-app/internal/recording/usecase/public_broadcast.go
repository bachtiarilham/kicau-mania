package usecase

import (
	"context"
	"time"
)

type PublicBroadcasts interface {
	OpenPublicBroadcast(context.Context, string, []string, time.Duration) (map[string]string, error)
	ClosePublicBroadcast(context.Context, string) error
}

type publicRestreams interface {
	StartPublicRestream(channel, target, destination string) error
}

func (u *SessionUseCase) publicBroadcast(r *run) {
	defer close(r.publicDone)
	relay, ok := u.restreams.(publicRestreams)
	if !ok || u.opts.PublicBroadcasts == nil {
		u.setPublicState(r, "FAILED")
		return
	}
	var channels []string
	for _, id := range r.session.Channels {
		if id != u.opts.OverviewChannelID {
			channels = append(channels, id)
		}
	}
	if len(channels) == 0 {
		u.setPublicState(r, "FAILED")
		return
	}
	sessionID := r.session.ID
	destinations, err := u.opts.PublicBroadcasts.OpenPublicBroadcast(r.ctx, sessionID, channels, u.opts.MaxDuration)
	var targets []string
	defer func() {
		for _, target := range targets {
			_ = u.restreams.StopRestream(target)
		}
		_ = u.opts.PublicBroadcasts.ClosePublicBroadcast(context.Background(), sessionID)
	}()
	if err != nil || len(destinations) != len(channels) {
		u.setPublicState(r, "FAILED")
		return
	}
	for _, id := range channels {
		if r.ctx.Err() != nil {
			return
		}
		target := "live-" + id
		if err := relay.StartPublicRestream(id, target, destinations[id]); err != nil {
			u.setPublicState(r, "FAILED")
			return
		}
		targets = append(targets, target)
	}
	u.setPublicState(r, "PUBLISHING")
	<-r.ctx.Done()
}

func (u *SessionUseCase) setPublicState(r *run, phase string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if r.ctx.Err() != nil {
		return
	}
	r.session.PublicBroadcastState = phase
	_ = u.journal.Save(context.Background(), r.session)
}
