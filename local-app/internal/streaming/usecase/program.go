package usecase

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"kicau.local/edge/internal/streaming/model"
)

type ProgramCloud interface {
	ProgramPairing() (string, error)
	UpdateProgram(context.Context, string, model.ProgramRequest) (string, error)
}

type GridPublisher interface {
	PublishGrid(context.Context, []string, string, func()) error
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
	publisher  GridPublisher
	sources    []string
	tiles      []model.ProgramTile
	audio      *ProgramAudio
	wake       chan struct{}
	done       <-chan struct{}
	cancel     context.CancelFunc
}

func NewProgram(ctx context.Context, cloud ProgramCloud, round func() (arenaID, runID string), publisher GridPublisher, worker ProgramWorker, sources []string, tiles []model.ProgramTile, audio *ProgramAudio) *Program {
	ctx, cancel := context.WithCancel(ctx)
	p := &Program{
		status: model.ProgramStatus{State: "OFF"}, cloud: cloud, round: round, publisher: publisher, worker: worker, sources: sources, tiles: tiles,
		wake: make(chan struct{}, 1), cancel: cancel, audio: audio,
	}
	p.done = worker.Start(func() { p.run(ctx) })
	return p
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

type programRun struct {
	arena, instance, round, id string
	next                       time.Time
	lastSync                   time.Time
	gridDone                   <-chan struct{}
	gridReady                  <-chan struct{}
	destination                string
	synced                     bool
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
		if r.gridDone != nil {
			<-r.gridDone
		}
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
		if r.gridDone != nil {
			<-r.gridDone
		}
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
		if r.gridDone != nil {
			<-r.gridDone
		}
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
		update.Tiles = p.tiles
	}
	if !time.Now().Before(r.next) {
		target, err := p.cloud.UpdateProgram(ctx, arena, update)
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
		r.destination, r.lastSync, r.synced = target, time.Now(), true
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
			r.gridDone, r.gridReady = nil, nil
			p.setState(instance, "ERROR")
			return
		default:
			select {
			case <-r.gridReady:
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
