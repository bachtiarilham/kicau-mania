package usecase

import (
	"context"
	"testing"

	"kicau.cloud/control/internal/competition/contract"
	"kicau.cloud/control/internal/competition/model"
	"kicau.cloud/control/internal/delivery/rest/response"
)

type eventValidationRepository struct {
	contract.EventRepository
	created int
}

func (r *eventValidationRepository) IsActiveHeadJudge(_ context.Context, id string) (bool, error) {
	return id == "42", nil
}

func (r *eventValidationRepository) Create(_ context.Context, _ string, req *model.CreateEventRequest) (*model.EventView, error) {
	r.created++
	return &model.EventView{HeadJudgeID: &req.HeadJudgeID}, nil
}

func (r *eventValidationRepository) List(_ context.Context, _ string, cursor *string, limit int) ([]model.EventView, error) {
	rows := []model.EventView{{ID: "1"}, {ID: "2"}, {ID: "3"}}
	if cursor != nil && *cursor == "2" {
		rows = rows[2:]
	}
	return rows[:min(limit, len(rows))], nil
}

func TestCreateEventRequiresActiveHeadJudge(t *testing.T) {
	repo := &eventValidationRepository{}
	uc := &CompetitionUsecase{events: repo}
	req := &model.CreateEventRequest{Title: "Piala Kemang", EventDate: "2026-12-16"}
	for _, id := range []string{"", "invalid", "43"} {
		req.HeadJudgeID = id
		if _, err := uc.CreateEvent(t.Context(), "1", req); err == nil || repo.created != 0 {
			t.Fatalf("invalid judge %q reached event creation", id)
		}
	}
	req.HeadJudgeID = "42"
	created, err := uc.CreateEvent(t.Context(), "1", req)
	if err != nil || created.HeadJudgeID == nil || *created.HeadJudgeID != "42" || repo.created != 1 {
		t.Fatalf("selected head judge was not saved: %+v, %v", created, err)
	}
}

func TestEventListExposesContinuation(t *testing.T) {
	uc := &CompetitionUsecase{events: &eventValidationRepository{}}
	rows, err := uc.ListEvents(t.Context(), "1", nil, 2)
	if err != nil {
		t.Fatal(err)
	}
	first := response.Paginate(rows, 2, func(row model.EventView) string { return row.ID })
	if !first.HasMore || first.NextCursor != "2" || len(first.Items) != 2 {
		t.Fatalf("missing continuation for remaining events: %+v", first)
	}
	rows, err = uc.ListEvents(t.Context(), "1", &first.NextCursor, 2)
	if err != nil || len(rows) != 1 || rows[0].ID != "3" {
		t.Fatalf("remaining event was not listed: %+v, %v", rows, err)
	}
}
