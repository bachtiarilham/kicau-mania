package usecase

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	camera "kicau.local/edge/internal/camera/model"
	"kicau.local/edge/internal/streaming/model"
)

type ProgramCloud interface {
	ProgramPairing() (string, error)
	UpdateProgram(context.Context, string, model.ProgramRequest) (model.ProgramGrant, error)
}

type ProgramPublisher interface {
	PublishGrid(context.Context, []string, string, func()) error
	PublishFocus(context.Context, string, string) error
}

type ProgramWorker interface{ Start(func()) <-chan struct{} }

type Program struct {
	mu         sync.Mutex
	status     model.ProgramStatus
	instance   string
	arena      string
	gridCancel context.CancelFunc
	cloud      ProgramCloud
	round      func() (arenaID, runID string)
	worker     ProgramWorker
	publisher  ProgramPublisher
	sources    []string
	tiles      []model.ProgramTile
	audio      *ProgramAudio
	wake       chan struct{}
	done       <-chan struct{}
	cancel     context.CancelFunc
}

func NewProgram(ctx context.Context, cloud ProgramCloud, round func() (arenaID, runID string), publisher ProgramPublisher, worker ProgramWorker, sources []string, tiles []model.ProgramTile, audio *ProgramAudio) *Program {
	ctx, cancel := context.WithCancel(ctx)
	p := &Program{
		status: model.ProgramStatus{State: "OFF"}, cloud: cloud, round: round, publisher: publisher, worker: worker, sources: sources, tiles: tiles,
		wake: make(chan struct{}, 1), cancel: cancel, audio: audio,
	}
	p.done = worker.Start(func() { p.run(ctx) })
	return p
}

func (p *Program) SetCameraLayout(channels []camera.Channel) {
	byID := make(map[string]camera.Channel, len(channels))
	for _, ch := range channels {
		byID[ch.ID] = ch
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	tiles := append([]model.ProgramTile(nil), p.tiles...)
	for i := range tiles {
		if ch, ok := byID[tiles[i].Name]; ok {
			tiles[i].Number, tiles[i].DisplayName = ch.GantanganNumber, ch.DisplayName
		}
	}
	p.tiles = tiles
}

func (p *Program) Status() model.ProgramStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

func (p *Program) Set(enabled bool) (model.ProgramStatus, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.status.Enabled == enabled {
		return p.status, nil
	}
	if enabled {
		arena, err := p.cloud.ProgramPairing()
		if err != nil {
			return p.status, err
		}
		p.arena = arena
		p.instance = programID()
		p.status = model.ProgramStatus{Enabled: true, State: "CONNECTING"}
	} else {
		p.stopGridLocked()
		p.status = model.ProgramStatus{State: "OFF"}
	}
	select {
	case p.wake <- struct{}{}:
	default:
	}
	return p.status, nil
}

func (p *Program) Close() {
	p.cancel()
	<-p.done
}

func programID() string {
	var id [16]byte
	_, _ = rand.Read(id[:])
	return hex.EncodeToString(id[:])
}

func (p *Program) stopGridLocked() {
	if p.gridCancel != nil {
		p.gridCancel()
		p.gridCancel = nil
	}
}

type programFocus struct {
	cancel context.CancelFunc
	done   <-chan struct{}
}

type programRun struct {
	arena, instance, round, id string
	next                       time.Time
	lastSync                   time.Time
	gridDone                   <-chan struct{}
	gridReady                  <-chan struct{}
	destination                string
	synced                     bool
	gridCtx                    context.Context
	focusTargets               map[int]string
	focus                      map[int]programFocus
}

func (p *Program) run(ctx context.Context) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	var r programRun
	defer func() {
		p.mu.Lock()
		p.stopGridLocked()
		p.mu.Unlock()
		if r.instance != "" {
			p.off(r)
		}
		r.waitForGrid()
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case <-p.wake:
		case <-ticker.C:
		}
		p.step(ctx, &r)
	}
}

func (r *programRun) waitForGrid() {
	if r.gridDone != nil {
		<-r.gridDone
	}
	for _, relay := range r.focus {
		<-relay.done
	}
	r.focus, r.gridCtx = nil, nil
}

func (p *Program) syncFocus(r *programRun) {
	for slot, relay := range r.focus {
		if r.focusTargets[slot] == "" {
			relay.cancel()
		}
		select {
		case <-relay.done:
			delete(r.focus, slot)
		default:
		}
	}
	for slot, target := range r.focusTargets {
		if _, exists := r.focus[slot]; exists || slot < 0 || slot >= len(p.sources) || target == "" {
			continue
		}
		ctx, cancel := context.WithCancel(r.gridCtx)
		source := p.sources[slot]
		r.focus[slot] = programFocus{cancel: cancel, done: p.worker.Start(func() {
			defer cancel()
			for ctx.Err() == nil {
				_ = p.publisher.PublishFocus(ctx, source, target)
				select {
				case <-ctx.Done():
					return
				case <-time.After(2 * time.Second):
				}
			}
		})}
	}
}

func (p *Program) off(r programRun) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, _ = p.cloud.UpdateProgram(ctx, r.arena, model.ProgramRequest{Instance: r.instance, Mode: "OFF"})
}

func (p *Program) step(ctx context.Context, r *programRun) {
	p.mu.Lock()
	enabled, arena, instance := p.status.Enabled, p.arena, p.instance
	p.mu.Unlock()
	if r.instance != "" && (!enabled || r.instance != instance) {
		p.off(*r)
		r.waitForGrid()
		*r = programRun{}
	}
	if !enabled {
		return
	}
	if r.instance == "" {
		r.arena, r.instance = arena, instance
	}

	roundArena, round := p.round()
	wrongArena := round != "" && roundArena != arena
	if wrongArena {
		round = ""
	}
	if r.round != round {
		p.mu.Lock()
		p.stopGridLocked()
		p.mu.Unlock()
		r.waitForGrid()
		r.focusTargets = nil
		r.round, r.id, r.destination, r.gridDone, r.gridReady = round, "", "", nil, nil
		r.next = time.Time{}
		r.synced = false
		if round != "" {
			r.id = programID()
		}
	}
	update := model.ProgramRequest{Instance: instance, Mode: "ADS", RunID: r.id}
	if round != "" {
		update.Mode = "ROUND"
		p.mu.Lock()
		update.Tiles = p.tiles
		p.mu.Unlock()
	}
	if !time.Now().Before(r.next) {
		grant, err := p.cloud.UpdateProgram(ctx, arena, update)
		if err != nil {
			r.synced = false
			p.setState(instance, "ERROR")
			r.next = time.Now().Add(time.Second)
			if time.Since(r.lastSync) >= 12*time.Second {
				p.mu.Lock()
				p.stopGridLocked()
				p.mu.Unlock()
			}
			return
		}
		r.destination, r.lastSync, r.synced = grant.URL, time.Now(), true
		r.focusTargets = grant.Focus
		r.next = r.lastSync.Add(3 * time.Second)
	}
	if !r.synced {
		return
	}
	if wrongArena {
		p.setState(instance, "ERROR")
		return
	}
	if round == "" {
		p.setState(instance, "ADS")
		return
	}
	if r.destination == "" {
		return
	}
	if len(p.sources) == 0 {
		p.setState(instance, "ERROR")
		return
	}
	if r.gridDone != nil {
		select {
		case <-r.gridDone:
			r.waitForGrid()
			r.gridDone, r.gridReady = nil, nil
			p.setState(instance, "ERROR")
			return
		default:
			select {
			case <-r.gridReady:
				p.syncFocus(r)
				p.setState(instance, "LIVE")
			default:
				p.setState(instance, "CONNECTING")
			}
			return
		}
	}
	gridCtx, cancel := context.WithCancel(ctx)
	p.mu.Lock()
	if !p.status.Enabled || p.instance != instance {
		p.mu.Unlock()
		cancel()
		return
	}
	p.stopGridLocked()
	p.gridCancel = cancel
	p.status.State = "CONNECTING"
	p.mu.Unlock()
	ready := make(chan struct{})
	r.gridReady = ready
	r.gridCtx, r.focus = gridCtx, make(map[int]programFocus)
	destination := r.destination
	run := r.id
	r.gridDone = p.worker.Start(func() {
		defer cancel()
		if p.audio != nil {
			audioDone := p.worker.Start(func() { p.audio.publish(gridCtx, run, p.worker) })
			defer func() {
				cancel()
				<-audioDone
			}()
		}
		_ = p.publisher.PublishGrid(gridCtx, p.sources, destination, func() { close(ready) })
	})
}

func (p *Program) setState(instance, state string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.status.Enabled && p.instance == instance {
		p.status.State = state
	}
}
