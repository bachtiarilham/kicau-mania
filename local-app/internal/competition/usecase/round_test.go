package usecase

import (
	"errors"
	"testing"
	"time"

	"kicau.local/edge/internal/apperror"
)

func TestRoundClockAndTransitions(t *testing.T) {
	now := time.Now()
	rounds := NewRounds(func() time.Time { return now })
	if rounds.Current() != nil {
		t.Fatal("unexpected round")
	}
	round := Round{ArenaID: "arena", RoundID: "round"}
	if state, err := rounds.Start(round); err != nil || state.State != "RUNNING" || state.ElapsedMS != 0 {
		t.Fatalf("start: %+v, %v", state, err)
	}
	now = now.Add(2*time.Minute + 300*time.Millisecond)
	if current := rounds.Current(); current.ElapsedMS != 120300 {
		t.Fatalf("current: %+v", current)
	}
	if again, err := rounds.Start(round); err != nil || again.ElapsedMS != 120300 {
		t.Fatalf("start retry reset the clock: %+v, %v", again, err)
	}
	if _, err := rounds.Start(Round{ArenaID: "arena", RoundID: "other"}); !errors.Is(err, apperror.ErrConflict) {
		t.Fatalf("start replaced active round: %v", err)
	}
	if _, err := rounds.Stop("other", round.RoundID); !errors.Is(err, apperror.ErrNotFound) {
		t.Fatalf("stop of wrong arena: %v", err)
	}
	if state, err := rounds.Stop(round.ArenaID, round.RoundID); err != nil || state.State != "INCOMPLETE" || state.ElapsedMS != 120300 {
		t.Fatalf("stop: %+v, %v", state, err)
	}
	now = now.Add(time.Minute)
	if state := rounds.Current(); state.ElapsedMS != 120300 {
		t.Fatalf("finished clock progressed: %+v", state)
	}
	if _, err := rounds.Start(round); err != nil {
		t.Fatal(err)
	}
	now = now.Add(11 * time.Minute)
	if state := rounds.Current(); state.State != "RUNNING" || state.ElapsedMS != 600000 {
		t.Fatalf("time up must wait for stop: %+v", state)
	}
	if state, err := rounds.Stop(round.ArenaID, round.RoundID); err != nil || state.State != "FINISHED" {
		t.Fatalf("finished stop: %+v, %v", state, err)
	}
	if _, err := rounds.Start(round); !errors.Is(err, apperror.ErrConflict) {
		t.Fatalf("finished round reopened: %v", err)
	}
}

func TestRoundWaitsForFreshVideoFromEachJudgePC(t *testing.T) {
	now := time.Now()
	rounds := NewRounds(func() time.Time { return now })
	round := Round{ArenaID: "arena", RoundID: "round", Jurors: []string{"Juri 1", "", "Juri 3"}}
	preparing, err := rounds.Start(round)
	if err != nil || preparing.State != "PREPARING" || len(preparing.RequiredJudges) != 2 {
		t.Fatalf("prepare: %+v %v", preparing, err)
	}
	now = now.Add(30 * time.Second)
	if state := rounds.Current(); state.ElapsedMS != 0 {
		t.Fatalf("clock ran during preparation: %+v", state)
	}
	if _, err := rounds.JudgeReady(preparing.RunID, 1, "192.0.2.1", true); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatalf("unassigned judge accepted: %v", err)
	}
	if _, err := rounds.JudgeReady(preparing.RunID, 0, "192.0.2.1", true); err != nil {
		t.Fatal(err)
	}
	if _, err := rounds.JudgeReady(preparing.RunID, 2, "192.0.2.1", true); !errors.Is(err, apperror.ErrConflict) {
		t.Fatalf("same PC counted twice: %v", err)
	}
	now = now.Add(judgeReadyTTL)
	if state := rounds.Current(); len(state.ReadyJudges) != 0 || len(state.ReportingJudges) != 0 {
		t.Fatalf("expired confirmation still displayed: %+v", state)
	}
	if state, err := rounds.JudgeReady(preparing.RunID, 2, "192.0.2.2", true); err != nil || state.State != "PREPARING" {
		t.Fatalf("expired confirmation started the clock: %+v %v", state, err)
	}
	if state, err := rounds.JudgeReady(preparing.RunID, 2, "192.0.2.2", false); err != nil ||
		len(state.ReportingJudges) != 1 || state.ReportingJudges[0] != 2 || len(state.ReadyJudges) != 0 {
		t.Fatalf("connected judge still waiting for video: %+v %v", state, err)
	}
	if state, err := rounds.JudgeReady(preparing.RunID, 0, "192.0.2.1", true); err != nil || state.State != "PREPARING" {
		t.Fatalf("revoked confirmation started the clock: %+v %v", state, err)
	}
	if state, err := rounds.JudgeReady(preparing.RunID, 2, "192.0.2.2", true); err != nil || state.State != "RUNNING" || state.ElapsedMS != 0 {
		t.Fatalf("clock failed to start at zero: %+v %v", state, err)
	}
	now = now.Add(2 * time.Second)
	if state := rounds.Current(); state.ElapsedMS != 2000 {
		t.Fatalf("clock included preparation: %+v", state)
	}
}

func TestCancelPreparationInvalidatesOldJudgeReports(t *testing.T) {
	rounds := NewRounds(time.Now)
	round := Round{ArenaID: "arena", RoundID: "round", JurorIDs: []string{"12"}}
	first, err := rounds.Start(round)
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := rounds.Stop(round.ArenaID, round.RoundID)
	if err != nil || cancelled.State != "INCOMPLETE" || cancelled.ElapsedMS != 0 {
		t.Fatalf("cancel: %+v %v", cancelled, err)
	}
	second, err := rounds.Start(round)
	if err != nil || second.RunID == first.RunID || second.State != "PREPARING" {
		t.Fatalf("restart: %+v %v", second, err)
	}
	if _, err := rounds.JudgeReady(first.RunID, 0, "192.0.2.1", true); !errors.Is(err, apperror.ErrConflict) {
		t.Fatalf("stale report accepted: %v", err)
	}
}
