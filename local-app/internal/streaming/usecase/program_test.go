package usecase_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	camera "kicau.local/edge/internal/camera/model"
	"kicau.local/edge/internal/streaming/model"
	"kicau.local/edge/internal/streaming/usecase"
	"kicau.local/edge/internal/streaming/worker"
)

type programCloud struct {
	updates chan model.ProgramRequest
	reject  atomic.Bool
	focus   atomic.Bool
}

func (c *programCloud) ProgramPairing() (string, error) { return "42", nil }
func (c *programCloud) UpdateProgram(_ context.Context, arena string, input model.ProgramRequest) (model.ProgramGrant, error) {
	c.updates <- input
	if c.reject.Load() || arena != "42" {
		return model.ProgramGrant{}, context.DeadlineExceeded
	}
	grant := model.ProgramGrant{}
	if input.HasOverview {
		grant.OverviewURL = "rtmps://overview.test"
	}
	if input.PrimaryEnabled {
		grant.Primary = &model.PrimaryPlayback{Type: "OVERVIEW"}
	}
	if input.Mode == "ROUND" {
		grant.URL = "rtmps://grid.test"
		if c.focus.Load() {
			grant.Focus = map[int]string{0: "rtmps://focus.test"}
		}
	}
	return grant, nil
}

func (c *programCloud) SetPrimary(_ context.Context, _ string, in model.PrimaryCommand) (model.PrimaryPlayback, error) {
	return model.PrimaryPlayback{Type: in.Type, PlaybackID: in.CommandID}, nil
}

type testGrid struct {
	stopped         chan struct{}
	focusStarted    chan [2]string
	focusStopped    chan struct{}
	overviewStarted chan struct{}
	overviewStopped chan struct{}
}

func (g testGrid) PublishOverview(ctx context.Context, _, _ string, ready func()) error {
	ready()
	if g.overviewStarted != nil {
		g.overviewStarted <- struct{}{}
	}
	<-ctx.Done()
	if g.overviewStopped != nil {
		g.overviewStopped <- struct{}{}
	}
	return ctx.Err()
}

func (g testGrid) PublishFocus(ctx context.Context, source model.ProgramSource, target string) error {
	g.focusStarted <- [2]string{source.URL, target}
	<-ctx.Done()
	g.focusStopped <- struct{}{}
	return ctx.Err()
}

func (g testGrid) PublishGrid(ctx context.Context, _ []model.ProgramSource, _ string, ready func()) error {
	ready()
	<-ctx.Done()
	g.stopped <- struct{}{}
	return ctx.Err()
}

func TestOverviewPublisherSurvivesRoundAndPrimaryChanges(t *testing.T) {
	cloud := &programCloud{updates: make(chan model.ProgramRequest, 30)}
	grid := testGrid{stopped: make(chan struct{}, 1), overviewStarted: make(chan struct{}, 2), overviewStopped: make(chan struct{}, 2)}
	var round atomic.Value
	round.Store("")
	p := usecase.NewProgram(t.Context(), cloud, func() (string, string) { return "42", round.Load().(string) },
		grid, worker.ProgramWorker{}, []string{"rtsp://camera"}, []model.ProgramTile{{Name: "a", Width: 1, Height: 1}}, nil)
	defer p.Close()
	p.SetOverviewSource("rtsp://overview")
	if _, err := p.Set(true); err != nil {
		t.Fatal(err)
	}
	select {
	case <-grid.overviewStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("overview did not start outside a round")
	}
	if !p.Status().OverviewReady {
		t.Fatal("overview did not report ready")
	}
	round.Store("first")
	awaitProgramState(t, p, "LIVE")
	if _, err := p.SetPrimary(t.Context(), model.PrimaryCommand{Type: "VIDEO", CommandID: "video"}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.SetPrimary(t.Context(), model.PrimaryCommand{Type: "OVERVIEW", CommandID: "stop", ExpectedID: "video"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-grid.stopped:
		t.Fatal("primary command interrupted grid")
	default:
	}
	round.Store("")
	awaitGridStop(t, grid)
	if !p.Status().OverviewReady {
		t.Fatal("round end interrupted overview")
	}
	select {
	case <-grid.overviewStarted:
		t.Fatal("overview restarted")
	case <-grid.overviewStopped:
		t.Fatal("overview stopped with grid")
	default:
	}
	if _, err := p.Set(false); err != nil {
		t.Fatal(err)
	}
	select {
	case <-grid.overviewStopped:
	case <-time.After(3 * time.Second):
		t.Fatal("overview did not stop")
	}
}

func TestProgramFollowsRoundsAndCanBeTurnedOffMidRound(t *testing.T) {
	cloud := &programCloud{updates: make(chan model.ProgramRequest, 30)}
	grid := testGrid{stopped: make(chan struct{}, 5), focusStarted: make(chan [2]string, 1), focusStopped: make(chan struct{}, 1)}
	var round atomic.Value
	round.Store("")
	p := usecase.NewProgram(t.Context(), cloud, func() (string, string) { return "42", round.Load().(string) },
		grid, worker.ProgramWorker{}, []string{"rtsp://camera"}, []model.ProgramTile{{Name: "Gantangan 1", Width: 1, Height: 1}}, nil)
	defer p.Close()

	if p.Status().Enabled {
		t.Fatal("program must start OFF")
	}
	if _, err := p.Set(true); err != nil {
		t.Fatal(err)
	}
	ads := awaitMode(t, cloud.updates, "ADS")
	awaitProgramState(t, p, "ADS")
	round.Store("first")
	first := awaitMode(t, cloud.updates, "ROUND")
	awaitProgramState(t, p, "LIVE")
	select {
	case <-grid.focusStarted:
		t.Fatal("published a camera before it was requested")
	default:
	}
	p.SetCameraLayout([]camera.Channel{{ID: "Gantangan 1", DisplayName: "VIP 01", GantanganNumber: 8}})
	cloud.focus.Store(true)
	refresh := awaitMode(t, cloud.updates, "ROUND")
	select {
	case got := <-grid.focusStarted:
		if got != [2]string{"rtsp://camera", "rtmps://focus.test"} {
			t.Fatalf("incorrect focus relay: %v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("focus relay was not started")
	}
	if len(ads.Tiles) != 0 || len(first.Tiles) != 1 || first.Tiles[0].Name != "Gantangan 1" {
		t.Fatalf("unexpected public tiles: ads=%+v round=%+v", ads.Tiles, first.Tiles)
	}
	if len(refresh.Tiles) != 1 || refresh.Tiles[0].DisplayName != "VIP 01" || refresh.Tiles[0].Number != 8 || refresh.Tiles[0].Name != first.Tiles[0].Name || first.Tiles[0].DisplayName != "" {
		t.Fatalf("live layout update lost source identity or mutated prior tiles: %+v", refresh.Tiles)
	}
	if refresh.RunID != first.RunID {
		t.Fatal("heartbeat changed grid path")
	}
	round.Store("")
	awaitMode(t, cloud.updates, "ADS")
	awaitGridStop(t, grid)
	select {
	case <-grid.focusStopped:
	case <-time.After(2 * time.Second):
		t.Fatal("focus relay was not stopped with the round")
	}
	cloud.focus.Store(false)
	round.Store("second")
	second := awaitMode(t, cloud.updates, "ROUND")
	if first.RunID == "" || first.RunID == second.RunID || second.Instance != ads.Instance {
		t.Fatalf("unexpected round program identities: %+v, %+v", first, second)
	}
	awaitProgramState(t, p, "LIVE")
	if _, err := p.Set(false); err != nil {
		t.Fatal(err)
	}
	awaitGridStop(t, grid)
	awaitMode(t, cloud.updates, "OFF")
	awaitProgramState(t, p, "OFF")
	if round.Load() != "second" {
		t.Fatal("turning off changed the running round")
	}

	if _, err := p.Set(true); err != nil {
		t.Fatal(err)
	}
	onDuringRound := awaitMode(t, cloud.updates, "ROUND")
	if onDuringRound.Instance == ads.Instance || onDuringRound.RunID == second.RunID {
		t.Fatal("re-enabled stream must have fresh identities")
	}
}

func TestProgramReportsCloudFailureUntilItCanSync(t *testing.T) {
	cloud := &programCloud{updates: make(chan model.ProgramRequest, 10)}
	cloud.reject.Store(true)
	p := usecase.NewProgram(t.Context(), cloud, func() (string, string) { return "", "" },
		testGrid{}, worker.ProgramWorker{}, nil, nil, nil)
	defer p.Close()
	if _, err := p.Set(true); err != nil {
		t.Fatal(err)
	}
	awaitProgramState(t, p, "ERROR")
	time.Sleep(600 * time.Millisecond)
	if p.Status().State != "ERROR" {
		t.Fatal("reported ads while cloud was unavailable")
	}
	cloud.reject.Store(false)
	awaitProgramState(t, p, "ADS")
}

func awaitMode(t *testing.T, updates <-chan model.ProgramRequest, mode string) model.ProgramRequest {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case next := <-updates:
			if next.Mode == mode {
				return next
			}
		case <-timeout:
			t.Fatalf("timed out waiting for cloud mode %s", mode)
		}
	}
}

func awaitProgramState(t *testing.T, p *usecase.Program, state string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if p.Status().State == state {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("wanted program state %s, got %+v", state, p.Status())
}

func awaitGridStop(t *testing.T, g testGrid) {
	t.Helper()
	select {
	case <-g.stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("grid was not stopped")
	}
}

type wakingCloud struct {
	*programCloud
	wake    chan struct{}
	stopped chan struct{}
	waiting chan struct{}
}

func (c *wakingCloud) WaitForFocus(ctx context.Context, arena, run string) (bool, error) {
	c.waiting <- struct{}{}
	select {
	case <-ctx.Done():
		close(c.stopped)
		return false, ctx.Err()
	case <-c.wake:
		return true, nil
	}
}
func TestFocusWakeRefreshesGrantWithoutStoppingGrid(t *testing.T) {
	cloud := &wakingCloud{&programCloud{updates: make(chan model.ProgramRequest, 20)}, make(chan struct{}, 2), make(chan struct{}), make(chan struct{}, 4)}
	grid := testGrid{stopped: make(chan struct{}, 4), focusStarted: make(chan [2]string, 4), focusStopped: make(chan struct{}, 4)}
	p := usecase.NewProgram(t.Context(), cloud, func() (string, string) { return "42", "round" }, grid, worker.ProgramWorker{}, []string{"rtsp://camera"}, []model.ProgramTile{{Name: "1", Width: 1, Height: 1}}, nil)
	defer p.Close()
	if _, err := p.Set(true); err != nil {
		t.Fatal(err)
	}
	first := awaitMode(t, cloud.updates, "ROUND")
	awaitProgramState(t, p, "LIVE")
	cloud.focus.Store(true)
	cloud.wake <- struct{}{}
	select {
	case <-grid.focusStarted:
	case <-time.After(time.Second):
		t.Fatal("activation waited for periodic heartbeat")
	}
	cloud.wake <- struct{}{}
	for range 2 {
		if update := awaitMode(t, cloud.updates, "ROUND"); update.RunID != first.RunID {
			t.Fatal("run replaced")
		}
	}
	for range 3 {
		select {
		case <-cloud.waiting:
		case <-time.After(time.Second):
			t.Fatal("watcher did not resume")
		}
	}
	if _, err := p.Set(false); err != nil {
		t.Fatal(err)
	}
	awaitGridStop(t, grid)
	select {
	case <-cloud.stopped:
	case <-time.After(time.Second):
		t.Fatal("watcher leaked")
	}
	if len(grid.focusStarted) != 0 || len(grid.stopped) != 0 {
		t.Fatal("duplicate publisher")
	}
}
