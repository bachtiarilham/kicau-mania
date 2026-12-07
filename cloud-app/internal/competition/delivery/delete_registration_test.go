package delivery

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"kicau.cloud/control/internal/apperror"
)

type registrationDeleteFixture struct {
	CompetitionBusiness
	arenaID string
	id      string
}

func (f *registrationDeleteFixture) DeleteRegistration(_ context.Context, arenaID, id string) error {
	f.arenaID, f.id = arenaID, id
	return nil
}

type registrationDeleteACL struct {
	arenaID string
}

func (a registrationDeleteACL) Require(_ context.Context, _, arenaID string, roles ...string) error {
	if arenaID == a.arenaID && len(roles) == 2 && roles[0] == "ADMINISTRATOR_MEGA_APPS" && roles[1] == "OPERATOR_MEGA_APPS" {
		return nil
	}
	return apperror.ErrForbidden
}

func TestDeleteRegistrationUsesArenaScope(t *testing.T) {
	for _, tc := range []struct {
		name, query string
		status      int
	}{
		{"missing arena", "", http.StatusBadRequest},
		{"wrong arena", "?arena_id=99", http.StatusForbidden},
		{"allowed arena", "?arena_id=21", http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := &registrationDeleteFixture{}
			h := Handler{Comp: fixture, ACL: registrationDeleteACL{arenaID: "21"}}
			r := gin.New()
			h.Routes(r.Group("/api/v1"))
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/v1/registrations/31"+tc.query, nil))
			if w.Code != tc.status {
				t.Fatalf("status = %d, want %d (%s)", w.Code, tc.status, w.Body.String())
			}
			if tc.status == http.StatusOK {
				if fixture.arenaID != "21" || fixture.id != "31" {
					t.Fatalf("deleted scope = %s/%s", fixture.arenaID, fixture.id)
				}
			} else if fixture.id != "" {
				t.Fatal("delete executed for a rejected request")
			}
		})
	}
}
