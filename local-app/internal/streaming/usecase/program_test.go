package usecase_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"kicau.local/edge/internal/streaming/model"
	"kicau.local/edge/internal/streaming/usecase"
	"kicau.local/edge/internal/streaming/worker"
)

type programCloud struct {
	updates chan model.ProgramRequest
	reject  atomic.Bool
}

func (c *programCloud) ProgramPairing() (string, error) { return "42", nil }
func (c *programCloud) UpdateProgram(_ context.Context, arena string, input model.ProgramRequest) (string, error) {
	c.updates <- input
	if c.reject.Load() || arena != "42" {
		return "", context.DeadlineExceeded
	}
	if input.Mode == "ROUND" {
		return "rtmps://grid.test", nil
	}
	return "", nil
}

type testGrid struct{ stopped chan struct{} }

func (g testGrid) PublishGrid(ctx context.Context, _ []string, _ string, ready func()) error {
	ready()
	<-ctx.Done()
	g.stopped <- struct{}{}
	return ctx.Err()
}

func TestProgramFollowsRoundsAndCanBeTurnedOffMidRound(t *testing.T) {
	cloud := &programCloud{updates: make(chan model.ProgramRequest, 30)}
	grid := testGrid{stopped: make(chan struct{}, 5)}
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
	refresh := awaitMode(t, cloud.updates, "ROUND")
	if len(ads.Tiles) != 0 || len(first.Tiles) != 1 || first.Tiles[0].Name != "Gantangan 1" {
		t.Fatalf("unexpected public tiles: ads=%+v round=%+v", ads.Tiles, first.Tiles)
	}
	if refresh.RunID != first.RunID {
		t.Fatal("heartbeat changed grid path")
	}
	round.Store("")
	awaitMode(t, cloud.updates, "ADS")
	awaitGridStop(t, grid)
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
