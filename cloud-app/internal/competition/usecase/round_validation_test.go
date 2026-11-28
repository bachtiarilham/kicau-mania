package usecase

import (
	"context"
	"testing"

	"kicau.cloud/control/internal/competition/contract"
	"kicau.cloud/control/internal/competition/model"
)

type validationRoundRepository struct {
	contract.RoundRepository
	current model.RoundView
}

func (r validationRoundRepository) Lock(context.Context, string, string) (*model.RoundView, error) {
	return &r.current, nil
}

func (r validationRoundRepository) GetByID(context.Context, string, string) (*model.RoundView, error) {
	return &r.current, nil
}

func (r validationRoundRepository) Update(context.Context, string, string, *model.CreateRoundRequest) (*model.RoundView, error) {
	return &r.current, nil
}

type validationTransaction struct{}

func (validationTransaction) Do(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func TestCreateRoundReportsMissingField(t *testing.T) {
	uc := &CompetitionUsecase{}
	for _, tc := range []struct {
		req  model.CreateRoundRequest
		want string
	}{
		{model.CreateRoundRequest{EventID: "1", RoundNumber: 1, BirdSpeciesID: "2"}, "Nama ronde wajib diisi"},
		{model.CreateRoundRequest{Title: "Final", RoundNumber: 1, BirdSpeciesID: "2"}, "Pilih event untuk ronde ini"},
		{model.CreateRoundRequest{Title: "Final", EventID: "1", RoundNumber: 1}, "Pilih jenis burung untuk ronde ini"},
		{model.CreateRoundRequest{Title: "Final", EventID: "1", BirdSpeciesID: "2"}, "Nomor ronde harus minimal 1"},
	} {
		_, err := uc.CreateRound(context.Background(), "1", &tc.req)
		if err == nil || err.Error() != tc.want {
			t.Errorf("got %v, want %q", err, tc.want)
		}
	}
}

func TestRoundRejectsDuplicateJudgesOnCreateAndPatch(t *testing.T) {
	first, duplicate, different := "Dedi Supriadi", "  dedi   SUPRIADI  ", "Rudi"
	uc := &CompetitionUsecase{
		tx:     validationTransaction{},
		rounds: validationRoundRepository{current: model.RoundView{FieldJudge1: &first}},
	}
	const want = "Juri yang sama hanya boleh dipilih sekali per ronde"
	_, err := uc.CreateRound(context.Background(), "1", &model.CreateRoundRequest{
		Title: "Final", EventID: "2", RoundNumber: 1, BirdSpeciesID: "3",
		FieldJudge1: &first, MonitorJudge1: &duplicate,
	})
	if err == nil || err.Error() != want {
		t.Fatalf("create returned %v, want %q", err, want)
	}
	_, err = uc.UpdateRound(context.Background(), "1", "4", &model.CreateRoundRequest{FieldJudge2: &duplicate})
	if err == nil || err.Error() != want {
		t.Fatalf("update returned %v, want %q", err, want)
	}
	if _, err := uc.UpdateRound(context.Background(), "1", "4", &model.CreateRoundRequest{FieldJudge2: &different}); err != nil {
		t.Fatalf("update with a different judge: %v", err)
	}
}
