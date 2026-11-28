package usecase

import (
	"context"
	"errors"
	"testing"

	"kicau.cloud/control/internal/competition/contract"
	"kicau.cloud/control/internal/competition/model"
)

type batchEventRepository struct {
	contract.EventRepository
}

func (batchEventRepository) Lock(context.Context, string, string) error { return nil }

type batchRoundRepository struct {
	contract.RoundRepository
	last    *model.RoundView
	created []model.CreateRoundRequest
	failAt  int
}

func (r *batchRoundRepository) LastForEvent(context.Context, string, string) (*model.RoundView, error) {
	return r.last, nil
}

func (r *batchRoundRepository) Create(_ context.Context, _ string, req *model.CreateRoundRequest) (*model.RoundView, error) {
	if r.failAt == len(r.created)+1 {
		return nil, errors.New("write failed")
	}
	r.created = append(r.created, *req)
	return &model.RoundView{RoundNumber: req.RoundNumber}, nil
}

func TestCreateRoundBatchSchedulesAndReusesStaff(t *testing.T) {
	judge := "Dedi Supriadi"
	repo := &batchRoundRepository{}
	uc := &CompetitionUsecase{tx: validationTransaction{}, events: batchEventRepository{}, rounds: repo}
	input := model.RoundBatchRequest{
		StartTime: "08:00",
		Staff:     model.RoundBatchStaff{Field: []*string{&judge}},
		Rounds: []model.RoundBatchItem{
			{Title: "Penyisihan", BirdSpeciesID: "3"}, {Title: "Final", BirdSpeciesID: "4"},
		},
	}
	if _, err := uc.CreateRoundBatch(context.Background(), "1", "2", input); err != nil {
		t.Fatal(err)
	}
	for i, start := range []string{"08:00", "08:30"} {
		row := repo.created[i]
		if *row.StartTime != start || *row.EndTime != []string{"08:10", "08:40"}[i] ||
			row.RoundNumber != i+1 || *row.FieldJudge1 != judge || row.CategoryID != nil {
			t.Fatalf("unexpected round: %+v", row)
		}
	}
	last := repo.created[1]
	repo.last = &model.RoundView{RoundNumber: last.RoundNumber, StartTime: last.StartTime, EndTime: last.EndTime, FieldJudge1: last.FieldJudge1}
	input.StartTime = "08:59"
	if _, err := uc.CreateRoundBatch(context.Background(), "1", "2", input); err == nil {
		t.Fatal("expected a full break before the next round")
	}
	input.StartTime = "09:00"
	input.Staff = model.RoundBatchStaff{}
	if _, err := uc.CreateRoundBatch(context.Background(), "1", "2", input); err != nil {
		t.Fatal(err)
	}
	if next := repo.created[2]; next.RoundNumber != 3 || *next.FieldJudge1 != judge {
		t.Fatalf("did not continue the previous schedule and roster: %+v", next)
	}
}

func TestCreateRoundBatchReturnsNoPartialSuccess(t *testing.T) {
	repo := &batchRoundRepository{failAt: 2}
	uc := &CompetitionUsecase{tx: validationTransaction{}, events: batchEventRepository{}, rounds: repo}
	rows, err := uc.CreateRoundBatch(context.Background(), "1", "2", model.RoundBatchRequest{
		StartTime: "08:00",
		Rounds:    []model.RoundBatchItem{{Title: "Satu", BirdSpeciesID: "3"}, {Title: "Dua", BirdSpeciesID: "3"}},
	})
	if err == nil || rows != nil {
		t.Fatalf("expected error and no success payload, got %v, %v", rows, err)
	}
}
