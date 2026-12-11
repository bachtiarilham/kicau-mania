package usecase

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"kicau.local/edge/internal/apperror"
	camera "kicau.local/edge/internal/camera/model"
	"kicau.local/edge/internal/infra/logger"
	"kicau.local/edge/internal/streaming/model"
)

type ProgramCloud interface {
	ProgramPairing() (string, error)
	UpdateProgram(context.Context, string, model.ProgramRequest) (model.ProgramGrant, error)
	SetPrimary(context.Context, string, model.PrimaryCommand) (model.PrimaryPlayback, error)
}

type ProgramPublisher interface {
	PublishGrid(context.Context, []model.ProgramSource, string, func()) error
	PublishFocus(context.Context, model.ProgramSource, string) error
	PublishOverview(context.Context, string, string, func()) error
}

type ProgramWorker interface{ Start(func()) <-chan struct{} }

type focusWatcher interface {
	WaitForFocus(context.Context, string, string) (bool, error)
}

type Program struct {
	mu              sync.Mutex
	status          model.ProgramStatus
	instance        string
	arena           string
	gridCancel      context.CancelFunc
	overviewCancel  context.CancelFunc
	overviewSource  string
	primaryRevision uint64
	primaryMu       sync.Mutex
	cloud           ProgramCloud
	round           func() (arenaID, runID string)
	worker          ProgramWorker
	publisher       ProgramPublisher
	sources         []model.ProgramSource
	tiles           []model.ProgramTile
	audio           *ProgramAudio
	wake            chan struct{}
	focusWake       chan string
	done            <-chan struct{}
	cancel          context.CancelFunc
}

func NewProgram(ctx context.Context, cloud ProgramCloud, round func() (arenaID, runID string), publisher ProgramPublisher, worker ProgramWorker, sources []string, tiles []model.ProgramTile, audio *ProgramAudio) *Program {
	ctx, cancel := context.WithCancel(ctx)
	p := &Program{
		status: model.ProgramStatus{State: "OFF"}, cloud: cloud, round: round, publisher: publisher, worker: worker, sources: make([]model.ProgramSource, len(sources)), tiles: tiles,
		wake: make(chan struct{}, 1), focusWake: make(chan string, 1), cancel: cancel, audio: audio,
	}
	for i, url := range sources {
		p.sources[i].URL = url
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
			if i < len(p.sources) {
				s := &p.sources[i]
				s.CropX, s.CropY, s.PanX, s.PanY = ch.CropX, ch.CropY, ch.PanX, ch.PanY
			}
			tiles[i].Number, tiles[i].DisplayName = ch.GantanganNumber, ch.DisplayName
		}
	}
	p.tiles = tiles
}

func (p *Program) SetOverviewSource(source string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.overviewSource = source
}

func (p *Program) SetPrimary(ctx context.Context, command model.PrimaryCommand) (model.ProgramStatus, error) {
	p.primaryMu.Lock()
	defer p.primaryMu.Unlock()
	p.mu.Lock()
	if !p.status.Enabled || p.status.Primary == nil {
		status := p.status
		p.mu.Unlock()
		return status, apperror.ErrConflict
	}
	command.Instance = p.instance
	arena := p.arena
	p.mu.Unlock()

	result, err := p.cloud.SetPrimary(ctx, arena, command)
	p.mu.Lock()
	defer p.mu.Unlock()
	if err != nil {
		return p.status, err
	}
	if !p.status.Enabled || command.Instance != p.instance {
		return p.status, apperror.ErrConflict
	}
	current := p.status.Primary
	if current != nil && (current.PlaybackID == command.ExpectedID || current.PlaybackID == command.CommandID) {
		p.primaryRevision++
		p.status.Primary = &result
	}
	return p.status, nil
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
		p.stopOverviewLocked()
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

func (p *Program) stopOverviewLocked() {
	if p.overviewCancel != nil {
		p.overviewCancel()
		p.overviewCancel = nil
	}
	p.status.OverviewReady = false
}

type programFocus struct {
	cancel context.CancelFunc
	done   <-chan struct{}
}

type programRun struct {
	sources                    []model.ProgramSource
	arena, instance, round, id string
	next                       time.Time
	lastSync                   time.Time
	gridDone                   <-chan struct{}
	overviewDone               <-chan struct{}
	overviewTarget             string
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
		p.stopOverviewLocked()
		p.mu.Unlock()
		if r.instance != "" {
			p.off(r)
		}
		r.waitForGrid()
		if r.overviewDone != nil {
			<-r.overviewDone
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case <-p.wake:
		case run := <-p.focusWake:
			if r.id != run || !r.synced {
				continue
			}
			r.next = time.Time{}
		case <-ticker.C:
		}
		p.step(ctx, &r)
	}
}

func (p *Program) watchFocus(ctx context.Context, watcher focusWatcher, arena, run string) {
	for ctx.Err() == nil {
		start := time.Now()
		logger.TraceMedia(ctx, "focus_wait_request", nil)
		changed, err := watcher.WaitForFocus(ctx, arena, run)
		logger.TraceMedia(ctx, "focus_wait_response", map[string]any{"ok": err == nil, "changed": changed, "us": time.Since(start).Microseconds()})
		if ctx.Err() != nil {
			return
		}
		if err == nil && changed {
			select {
			case p.focusWake <- run:
			default:
			}
		}
		delay := 250 * time.Millisecond
		if err != nil {
			delay = 10 * time.Second
		}
		if remaining := delay - time.Since(start); remaining > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(remaining):
			}
		}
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
		if _, exists := r.focus[slot]; exists || slot < 0 || slot >= len(r.sources) || target == "" {
			continue
		}
		ctx, cancel := context.WithCancel(r.gridCtx)
		ctx = logger.WithMediaScope(ctx, logger.MediaScope{Arena: r.arena, Run: r.id, Role: "focus", Slot: slot, Pipeline: time.Now().UnixMicro()})
		source := r.sources[slot]
		r.focus[slot] = programFocus{cancel: cancel, done: p.worker.Start(func() {
			defer cancel()
			for ctx.Err() == nil {
				logger.TraceMedia(ctx, "focus_start", nil)
				err := p.publisher.PublishFocus(ctx, source, target)
				logger.TraceMedia(ctx, "focus_stop", map[string]any{"failed": err != nil, "cancelled": ctx.Err() != nil})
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
		if r.overviewDone != nil {
			<-r.overviewDone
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
		r.waitForGrid()
		r.focusTargets = nil
		r.round, r.id, r.destination, r.gridDone, r.gridReady = round, "", "", nil, nil
		r.next = time.Time{}
		r.synced = false
		if round != "" {
			r.id = programID()
			p.mu.Lock()
			r.sources = append([]model.ProgramSource(nil), p.sources...)
			p.mu.Unlock()
		}
	}
	p.mu.Lock()
	overview, revision := p.overviewSource, p.primaryRevision
	p.mu.Unlock()
	update := model.ProgramRequest{Instance: instance, Mode: "ADS", RunID: r.id, PrimaryEnabled: true, HasOverview: overview != ""}
	if round != "" {
		update.Mode = "ROUND"
		p.mu.Lock()
		update.Tiles = p.tiles
		p.mu.Unlock()
	}
	if !time.Now().Before(r.next) {
		poll := logger.WithMediaScope(ctx, logger.MediaScope{Arena: arena, Run: r.id, Role: "control", Slot: -1})
		start := time.Now()
		logger.TraceMedia(poll, "poll_request", map[string]any{"mode": update.Mode})
		grant, err := p.cloud.UpdateProgram(poll, arena, update)
		logger.TraceMedia(poll, "poll_response", map[string]any{"us": time.Since(start).Microseconds(), "ok": err == nil, "focus_count": len(grant.Focus)})
		if err != nil {
			r.synced = false
			p.setState(instance, "ERROR")
			r.next = time.Now().Add(time.Second)
			if time.Since(r.lastSync) >= 12*time.Second {
				p.mu.Lock()
				p.stopGridLocked()
				p.stopOverviewLocked()
				p.mu.Unlock()
			}
			return
		}
		r.destination, r.lastSync, r.synced = grant.URL, time.Now(), true
		r.focusTargets = grant.Focus
		r.overviewTarget = grant.OverviewURL
		p.mu.Lock()
		if p.instance == instance && p.status.Enabled && revision == p.primaryRevision {
			p.status.Primary = grant.Primary
		}
		p.mu.Unlock()
		r.next = r.lastSync.Add(3 * time.Second)
	}
	if !r.synced {
		return
	}
	p.syncOverview(ctx, r, overview)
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
	if len(r.sources) == 0 {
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
	gridCtx = logger.WithMediaScope(gridCtx, logger.MediaScope{Arena: arena, Run: r.id, Role: "grid", Slot: -1, Pipeline: time.Now().UnixMicro()})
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
	run, sources := r.id, r.sources
	r.gridDone = p.worker.Start(func() {
		defer cancel()
		if watcher, ok := p.cloud.(focusWatcher); ok {
			done := p.worker.Start(func() { p.watchFocus(gridCtx, watcher, arena, run) })
			defer func() { cancel(); <-done }()
		}
		if p.audio != nil {
			audioDone := p.worker.Start(func() { p.audio.publish(gridCtx, run, p.worker) })
			defer func() {
				cancel()
				<-audioDone
			}()
		}
		logger.TraceMedia(gridCtx, "grid_create", nil)
		err := p.publisher.PublishGrid(gridCtx, sources, destination, func() { close(ready) })
		logger.TraceMedia(gridCtx, "grid_destroy", map[string]any{"failed": err != nil, "cancelled": gridCtx.Err() != nil})
	})
}

func (p *Program) syncOverview(ctx context.Context, r *programRun, source string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.status.Enabled || p.instance != r.instance || source == "" || r.overviewTarget == "" {
		p.stopOverviewLocked()
		return
	}
	if r.overviewDone != nil {
		select {
		case <-r.overviewDone:
			r.overviewDone = nil
		default:
			return
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	p.overviewCancel = cancel
	instance, target := r.instance, r.overviewTarget
	ctx = logger.WithMediaScope(ctx, logger.MediaScope{Arena: r.arena, Run: instance, Role: "overview", Slot: -1, Pipeline: time.Now().UnixMicro()})
	setReady := func(ready bool) {
		p.mu.Lock()
		defer p.mu.Unlock()
		if ctx.Err() == nil && p.status.Enabled && p.instance == instance {
			p.status.OverviewReady = ready
		}
	}
	r.overviewDone = p.worker.Start(func() {
		defer cancel()
		for ctx.Err() == nil {
			logger.TraceMedia(ctx, "overview_start", nil)
			err := p.publisher.PublishOverview(ctx, source, target, func() { setReady(true) })
			setReady(false)
			logger.TraceMedia(ctx, "overview_stop", map[string]any{"failed": err != nil, "cancelled": ctx.Err() != nil})
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		}
	})
}

func (p *Program) setState(instance, state string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.status.Enabled && p.instance == instance {
		p.status.State = state
	}
}
