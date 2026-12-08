package usecase

import (
	"crypto/rand"
	"slices"
	"strings"
	"sync"
	"time"

	"kicau.local/edge/internal/apperror"
)

const Duration = 10 * time.Minute
const judgeReadyTTL = 5 * time.Second

type Participant struct {
	GantanganNumber int    `json:"gantanganNumber" binding:"required,min=1,max=24"`
	BirdName        string `json:"birdName" binding:"max=200"`
	OwnerName       string `json:"ownerName" binding:"max=200"`
}

type Round struct {
	ArenaID      string        `json:"arenaId" binding:"required,max=120"`
	EventID      string        `json:"eventId" binding:"required,max=120"`
	RoundID      string        `json:"roundId" binding:"required,max=120"`
	EventName    string        `json:"eventName" binding:"max=200"`
	SessionName  string        `json:"sessionName" binding:"max=200"`
	ArenaName    string        `json:"arenaName" binding:"max=200"`
	EventDate    string        `json:"eventDate" binding:"max=32"`
	RoundNumber  int           `json:"roundNumber"`
	StartTime    string        `json:"startTime" binding:"max=64"`
	EndTime      string        `json:"endTime" binding:"max=64"`
	Jurors       []string      `json:"jurors" binding:"max=4,dive,max=200"`
	JurorIDs     []string      `json:"jurorIds" binding:"max=4,dive,max=120"`
	Participants []Participant `json:"participants" binding:"max=24,dive"`
}

type Snapshot struct {
	Round
	State           string `json:"state"`
	ElapsedMS       int64  `json:"elapsedMs"`
	RunID           string `json:"runId"`
	RequiredJudges  []int  `json:"requiredJudges,omitempty"`
	ReportingJudges []int  `json:"reportingJudges"`
	ReadyJudges     []int  `json:"readyJudges,omitempty"`
}

type judgeReadiness struct {
	peer  string
	at    time.Time
	ready bool
}

type Rounds struct {
	mu        sync.Mutex
	now       func() time.Time
	snapshot  Snapshot
	startedAt time.Time
	completed map[[2]string]bool
	reports   map[int]judgeReadiness
}

func NewRounds(now func() time.Time) *Rounds {
	return &Rounds{now: now, completed: make(map[[2]string]bool)}
}

func (r *Rounds) Current() *Snapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.snapshot.RunID == "" {
		return nil
	}
	snapshot := r.current()
	return &snapshot
}

func (r *Rounds) Completed(arenaID, roundID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.completed[[2]string{arenaID, roundID}]
}

func (r *Rounds) Start(round Round) (Snapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.completed[[2]string{round.ArenaID, round.RoundID}] {
		return Snapshot{}, apperror.ErrConflict
	}
	if r.snapshot.State == "RUNNING" || r.snapshot.State == "PREPARING" {
		if r.snapshot.ArenaID == round.ArenaID && r.snapshot.RoundID == round.RoundID {
			return r.current(), nil
		}
		return Snapshot{}, apperror.ErrConflict
	}
	r.startedAt = time.Time{}
	r.reports = make(map[int]judgeReadiness)
	r.snapshot = Snapshot{Round: round, State: "PREPARING", RunID: rand.Text()}
	for slot := 0; slot < max(len(round.Jurors), len(round.JurorIDs)); slot++ {
		if (slot < len(round.JurorIDs) && strings.TrimSpace(round.JurorIDs[slot]) != "") ||
			(slot < len(round.Jurors) && strings.TrimSpace(round.Jurors[slot]) != "") {
			r.snapshot.RequiredJudges = append(r.snapshot.RequiredJudges, slot)
		}
	}
	if len(r.snapshot.RequiredJudges) == 0 {
		r.startClock(r.now())
	}
	return r.current(), nil
}

func (r *Rounds) JudgeReady(runID string, slot int, peer string, ready bool) (Snapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if runID != r.snapshot.RunID {
		return Snapshot{}, apperror.ErrConflict
	}
	if !slices.Contains(r.snapshot.RequiredJudges, slot) || peer == "" {
		return Snapshot{}, apperror.ErrForbidden
	}
	if r.snapshot.State != "PREPARING" {
		return r.current(), nil
	}
	now := r.now()
	for judge, report := range r.reports {
		if now.Sub(report.at) >= judgeReadyTTL {
			delete(r.reports, judge)
			continue
		}
		if (judge == slot && report.peer != peer) || (judge != slot && report.peer == peer) {
			return Snapshot{}, apperror.ErrConflict
		}
	}
	r.reports[slot] = judgeReadiness{peer: peer, at: now, ready: ready}
	current := r.current()
	if len(current.ReadyJudges) == len(current.RequiredJudges) {
		r.startClock(now)
		return r.current(), nil
	}
	return current, nil
}

func (r *Rounds) startClock(now time.Time) {
	r.startedAt = now
	r.snapshot.State = "RUNNING"
}

func (r *Rounds) Stop(arenaID, roundID string) (Snapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.snapshot.ArenaID != arenaID || r.snapshot.RoundID != roundID {
		return Snapshot{}, apperror.ErrNotFound
	}
	if r.snapshot.State != "RUNNING" && r.snapshot.State != "PREPARING" {
		return r.snapshot, nil
	}
	r.snapshot = r.current()
	r.snapshot.State = "INCOMPLETE"
	if r.snapshot.ElapsedMS >= Duration.Milliseconds() {
		r.snapshot.State = "FINISHED"
		r.completed[[2]string{arenaID, roundID}] = true
	}
	return r.snapshot, nil
}

func (r *Rounds) current() Snapshot {
	snapshot := r.snapshot
	if snapshot.State == "PREPARING" {
		snapshot.ReportingJudges = make([]int, 0, len(r.reports))
		now := r.now()
		for _, slot := range snapshot.RequiredJudges {
			if report, ok := r.reports[slot]; ok && now.Sub(report.at) < judgeReadyTTL {
				snapshot.ReportingJudges = append(snapshot.ReportingJudges, slot)
				if report.ready {
					snapshot.ReadyJudges = append(snapshot.ReadyJudges, slot)
				}
			}
		}
	}
	if snapshot.State == "RUNNING" {
		snapshot.ElapsedMS = min(max(0, r.now().Sub(r.startedAt)), Duration).Milliseconds()
	}
	return snapshot
}
