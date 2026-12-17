package delivery

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"kicau.cloud/control/internal/apperror"
	auth "kicau.cloud/control/internal/auth/model"
	"kicau.cloud/control/internal/competition/model"
	"kicau.cloud/control/internal/delivery/middleware"
)

type roundListFixture struct{ CompetitionBusiness }

func (roundListFixture) ListPublicRounds(_ context.Context, arenaID string, eventID, cursor *string, limit int) ([]model.PublicRound, error) {
	if arenaID != "7" || eventID == nil || *eventID != "4" || cursor == nil || *cursor != "9" || limit != 1 {
		return nil, apperror.ErrInvalid
	}
	return []model.PublicRound{
		{ID: "10", Participants: []model.PublicRoundParticipant{{RoundID: "10", BirdName: "Kenari", BirdCode: "B17"}}},
		{ID: "11", Participants: []model.PublicRoundParticipant{}},
	}, nil
}

func (roundListFixture) ListRounds(_ context.Context, _ string, _, _ *string, _ int) ([]model.RoundWithParticipants, error) {
	return []model.RoundWithParticipants{{RoundView: model.RoundView{ID: "10", OwnerID: "21"}, Participants: []model.PublicRoundParticipant{}}}, nil
}

type roundListVerifier struct{}

func (roundListVerifier) AuthenticateUser(_ context.Context, token string) (auth.UserIdentity, error) {
	if token != "valid" {
		return auth.UserIdentity{}, apperror.ErrUnauthorized
	}
	return auth.UserIdentity{UserID: "21"}, nil
}

func TestArenaRoundsSupportsPublicAndAuthenticatedLists(t *testing.T) {
	h := Handler{Comp: roundListFixture{}}
	r := gin.New()
	h.PublicRoutes(r.Group("/api/v1"), middleware.RequireUser(roundListVerifier{}))

	path := "/api/v1/arenas/7/rounds?event_id=4&cursor=9&limit=1"
	for _, tt := range []struct {
		name, url, header string
		status            int
		present, absent   []string
	}{
		{name: "public page", url: path, status: http.StatusOK, present: []string{`"bird_name":"Kenari"`, `"next_cursor":"10"`, `"participants":[`}, absent: []string{`"owner_id"`, `"head_judge_name"`, `"round_id"`, `"registrant_phone"`}},
		{name: "authenticated page", url: path, header: "Bearer valid", status: http.StatusOK, present: []string{`"owner_id":"21"`, `"participants":[]`}},
		{name: "invalid bearer", url: path, header: "Bearer invalid", status: http.StatusUnauthorized},
		{name: "invalid arena", url: "/api/v1/arenas/invalid/rounds", status: http.StatusBadRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.url, nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.status, rec.Body)
			}
			body := rec.Body.String()
			for _, value := range tt.present {
				if !strings.Contains(body, value) {
					t.Errorf("missing %s in %s", value, body)
				}
			}
			for _, value := range tt.absent {
				if strings.Contains(body, value) {
					t.Errorf("unexpected %s in %s", value, body)
				}
			}
		})
	}
}
