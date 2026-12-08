package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"kicau.cloud/control/internal/apperror"
	"kicau.cloud/control/internal/delivery"
	"kicau.cloud/control/internal/identity/model"
)

func TestJuriMonitorRoundStaff(t *testing.T) {
	ctx, db, cloud := newIntegrationCloud(t)
	password := "test-monitor-password"
	adminEmail := "round-admin@example.test"
	if _, err := cloud.User.Create(ctx, "1", &model.CreateUserRequest{
		Name: "Admin", Email: &adminEmail, Password: &password, IsActive: true,
		Roles: []string{model.RoleAdministratorMegaApps},
	}); err != nil {
		t.Fatal(err)
	}

	login := func(email, device string) *model.AuthTokens {
		t.Helper()
		auth := cloud.Auth
		pre, err := auth.Login(ctx, model.LoginRequest{Email: email, Password: password, DeviceID: device})
		if err != nil || len(pre.AccessibleScopes) != 1 {
			t.Fatalf("login %s: %#v, %v", email, pre, err)
		}
		tokens, err := auth.SelectScope(ctx, model.SelectScopeRequest{
			PreAuthToken: pre.PreAuthToken, ScopeID: pre.AccessibleScopes[0].ScopeID, DeviceID: device,
		})
		if err != nil {
			t.Fatal(err)
		}
		return tokens
	}
	token := login(adminEmail, "round-admin-device").AccessToken
	router := delivery.Router(delivery.Options{RequestTimeout: 15 * time.Second}, cloud.Handlers)
	call := func(method, path string, body any, target any) {
		t.Helper()
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body)
		}
		if target != nil {
			if err := json.Unmarshal(rec.Body.Bytes(), &struct {
				Data any `json:"data"`
			}{Data: target}); err != nil {
				t.Fatal(err)
			}
		}
	}

	type idResult struct{ ID string }
	var arena, owner, species, event, globalMonitor, arenaMonitor idResult
	call("POST", "/arenas", map[string]any{"name": "Arena", "is_active": true}, &arena)
	call("POST", "/users", map[string]any{
		"name": "EO", "is_active": true, "roles": []string{model.RolePemilikEO},
	}, &owner)
	call("POST", "/bird-species", map[string]any{"name": "Murai"}, &species)
	arenaPath := "/arenas/" + arena.ID
	call("POST", arenaPath+"/events", map[string]any{
		"owner_id": owner.ID, "title": "Event", "event_date": "2026-11-16",
	}, &event)

	monitorEmail := "monitor@example.test"
	call("POST", "/users", map[string]any{
		"name": "Juri Monitor Global", "is_active": true, "roles": []string{model.RoleJuriMonitor},
	}, &globalMonitor)
	call("POST", "/users", map[string]any{
		"name": "Rudi", "is_active": true, "email": monitorEmail, "password": password,
	}, &arenaMonitor)

	if _, err := db.Exec(ctx, `INSERT INTO iam.arena_user_roles (arena_id, user_id, role_id)
		SELECT $1::bigint, $2::bigint, id FROM iam.roles WHERE name=$3`, arena.ID, arenaMonitor.ID, model.RoleJuriMonitor); err != nil {
		t.Fatal(err)
	}
	monitorRoleQuery := `SELECT r.id::text FROM iam.roles r
		JOIN iam.arena_user_roles g ON g.role_id=r.id AND g.user_id=$1::bigint AND g.arena_id IS NULL
		JOIN iam.arena_user_roles a ON a.role_id=r.id AND a.user_id=$2::bigint AND a.arena_id=$3::bigint`
	var monitorRoleID string
	if err := db.QueryRow(ctx, monitorRoleQuery+" WHERE r.name=$4", globalMonitor.ID, arenaMonitor.ID, arena.ID, model.RoleJuriMonitor).Scan(&monitorRoleID); err != nil {
		t.Fatal("monitor role assignments:", err)
	}
	var previousRefresh string
	for _, direction := range []string{"down", "up"} {
		sql, err := os.ReadFile("../../db/migrations/023_rename_juri_monitor." + direction + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("monitor role migration %s: %v", direction, err)
		}
		var roleID string
		var canonical bool
		if err := db.QueryRow(ctx, `SELECT id::text, name=$1 FROM iam.roles WHERE id::text=$2`, model.RoleJuriMonitor, monitorRoleID).Scan(&roleID, &canonical); err != nil || canonical != (direction == "up") {
			t.Fatalf("unexpected monitor role after migration %s: %q, %v, %v", direction, roleID, canonical, err)
		}
		if err := db.QueryRow(ctx, monitorRoleQuery, globalMonitor.ID, arenaMonitor.ID, arena.ID).Scan(&roleID); err != nil || roleID != monitorRoleID {
			t.Fatalf("monitor role assignments changed after migration %s: %q, %v", direction, roleID, err)
		}
		if direction == "down" {
			previousRefresh = login(monitorEmail, "round-previous-device").RefreshToken
		}
	}
	if _, err := cloud.Auth.Refresh(ctx, previousRefresh); !errors.Is(err, apperror.ErrUnauthorized) {
		t.Fatalf("expected the retired scope to require signing in again: %v", err)
	}

	type userPage struct {
		Items      []idResult
		HasMore    bool   `json:"has_more"`
		NextCursor string `json:"next_cursor"`
	}
	query := "/users?role=JURI_MONITOR&limit=1"
	var first, second userPage
	call("GET", query, nil, &first)
	if !first.HasMore || len(first.Items) != 1 || first.Items[0].ID != globalMonitor.ID {
		t.Fatalf("expected global monitor on the first page: %#v", first)
	}
	call("GET", query+"&cursor="+first.NextCursor, nil, &second)
	if second.HasMore || len(second.Items) != 1 || second.Items[0].ID != arenaMonitor.ID {
		t.Fatalf("expected arena monitor on the last page: %#v", second)
	}

	batchPath := arenaPath + "/events/" + event.ID + "/rounds/batch"
	call("POST", batchPath, map[string]any{
		"start_time": "08:00",
		"staff": map[string]any{
			"coordinator_name": "Hendra", "head_judge_name": "Eko",
			"field_judges": []string{"Dedi"}, "monitor_judges": []string{"Rudi"},
		},
		"rounds": []map[string]any{{"title": "Ronde pertama", "bird_species_id": species.ID}},
	}, nil)
	call("POST", batchPath, map[string]any{
		"start_time": "08:30",
		"rounds":     []map[string]any{{"title": "Ronde lanjutan", "bird_species_id": species.ID}},
	}, nil)
	var rounds struct{ Items []map[string]any }
	call("GET", arenaPath+"/rounds?event_id="+event.ID, nil, &rounds)
	if len(rounds.Items) != 2 {
		t.Fatalf("expected two rounds, got %d", len(rounds.Items))
	}
	for index, round := range rounds.Items {
		if round["round_number"] != float64(index+1) || round["coordinator_name"] != "Hendra" ||
			round["head_judge_name"] != "Eko" || round["field_judge_1"] != "Dedi" || round["monitor_judge_1"] != "Rudi" {
			t.Fatalf("unexpected staff in saved round: %#v", round)
		}
	}

	roundPath := arenaPath + "/rounds/" + rounds.Items[0]["id"].(string)
	call("POST", roundPath+"/judges/"+arenaMonitor.ID, nil, nil)
	judge := login(monitorEmail, "round-monitor-device")
	if judge.ActiveScope == nil || judge.ActiveScope.Role != model.RoleJuriMonitor {
		t.Fatal("expected monitor login scope")
	}
	refreshed, err := cloud.Auth.Refresh(ctx, judge.RefreshToken)
	if err != nil || refreshed.ActiveScope == nil || refreshed.ActiveScope.Role != model.RoleJuriMonitor {
		t.Fatalf("expected monitor refresh scope: %#v, %v", refreshed, err)
	}
	token = refreshed.AccessToken
	call("GET", roundPath+"/participants", nil, nil)
}
