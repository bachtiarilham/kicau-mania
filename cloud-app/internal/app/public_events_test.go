package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"kicau.cloud/control/config"
	"kicau.cloud/control/internal/delivery"
)

func TestPublicEventSchedule(t *testing.T) {
	ctx, db, databaseURL := newIntegrationDatabase(t, "")
	seed, err := os.ReadFile("../../db/seeds/mock_data.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "BEGIN;\n"+string(seed)+"\nCOMMIT;"); err != nil {
		t.Fatal(err)
	}
	var arena, otherArena, organizer string
	if err := db.QueryRow(ctx, `SELECT e.arena_id::text, e.owner_id::text,
		(SELECT id::text FROM asset.arenas WHERE id<>e.arena_id ORDER BY id LIMIT 1)
		FROM competition.events e ORDER BY e.id LIMIT 1`).Scan(&arena, &organizer, &otherArena); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "UPDATE competition.events SET is_deleted=true"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "UPDATE asset.arenas SET is_active=(id<>$1::text::bigint)", otherArena); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `
		INSERT INTO competition.events(arena_id,owner_id,title,event_date,status,is_deleted,event_time_start,event_time_end)
		VALUES ($1,$3,'Jadwal berikutnya','2030-05-02','SCHEDULED',false,'10:00','12:00'),
		       ($1,$3,'Lomba berlangsung','2030-05-01','ACTIVE',false,NULL,NULL),
		       ($1,$3,'Lomba dibatalkan','2030-04-01','CANCELLED',false,NULL,NULL),
		       ($1,$3,'Lomba dihapus','2030-04-02','SCHEDULED',true,NULL,NULL),
		       ($2,$3,'Arena nonaktif','2030-04-03','SCHEDULED',false,NULL,NULL)
	`, arena, otherArena, organizer); err != nil {
		t.Fatal(err)
	}
	cloud, err := New(ctx, config.Config{DatabaseURL: databaseURL, DBMaxConns: 4, DBConnectTimeout: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cloud.Close)
	router := delivery.Router(delivery.Options{RequestTimeout: 5 * time.Second}, cloud.Handlers)
	type eventPage struct {
		Items      []map[string]any `json:"items"`
		NextCursor string           `json:"next_cursor"`
		HasMore    bool             `json:"has_more"`
	}
	get := func(path string, status int) eventPage {
		t.Helper()
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, path, nil))
		if res.Code != status {
			t.Fatalf("GET %s = %d, want %d (%s)", path, res.Code, status, res.Body.String())
		}
		var body struct {
			Data eventPage `json:"data"`
		}
		if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body.Data
	}

	first := get("/api/v1/events?limit=1", http.StatusOK)
	if len(first.Items) != 1 || first.Items[0]["title"] != "Lomba berlangsung" || !first.HasMore || first.NextCursor == "" {
		t.Fatalf("first page = %+v", first)
	}
	second := get("/api/v1/events?arena_id="+arena+"&limit=1&cursor="+first.NextCursor, http.StatusOK)
	if len(second.Items) != 1 || second.Items[0]["title"] != "Jadwal berikutnya" || second.Items[0]["event_time_start"] != "10:00" || second.HasMore {
		t.Fatalf("second page = %+v", second)
	}
	for _, field := range []string{"owner_id", "organizer_name"} {
		if _, present := second.Items[0][field]; present {
			t.Fatalf("public schedule exposed %s", field)
		}
	}
	empty := get("/api/v1/events?arena_id="+otherArena, http.StatusOK)
	if empty.Items == nil || len(empty.Items) != 0 {
		t.Fatalf("inactive arena returned %+v", empty)
	}
	get("/api/v1/events?cursor=invalid", http.StatusBadRequest)
	get("/api/v1/events?limit=101", http.StatusBadRequest)
	get("/api/v1/arenas/"+arena+"/events", http.StatusUnauthorized)
}

func TestPublicRoundsIncludeOnlyConfirmedParticipants(t *testing.T) {
	ctx, db, databaseURL := newIntegrationDatabase(t, "")
	seed, err := os.ReadFile("../../db/seeds/mock_data.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "BEGIN;\n"+string(seed)+"\nCOMMIT;"); err != nil {
		t.Fatal(err)
	}
	var arena, event, round, number string
	if err := db.QueryRow(ctx, `SELECT t.arena_id::text,r.event_id::text,t.round_id::text,t.registration_number
   FROM competition.registrations t JOIN competition.rounds r ON r.id=t.round_id
   WHERE t.status='CONFIRMED' AND NOT t.is_deleted AND NOT r.is_deleted ORDER BY t.id LIMIT 1`).Scan(&arena, &event, &round, &number); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `UPDATE competition.events SET status='ACTIVE' WHERE id=$1::text::bigint`, event); err != nil {
		t.Fatal(err)
	}
	cloud, err := New(ctx, config.Config{DatabaseURL: databaseURL, DBMaxConns: 4, DBConnectTimeout: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cloud.Close)
	router := delivery.Router(delivery.Options{RequestTimeout: 5 * time.Second}, cloud.Handlers)
	read := func() []struct {
		ID           string
		Participants []map[string]any
	} {
		t.Helper()
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/arenas/"+arena+"/rounds?event_id="+event, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET rounds = %d: %s", rec.Code, rec.Body.String())
		}
		var envelope struct {
			Data struct {
				Items []struct {
					ID           string
					Participants []map[string]any
				}
			}
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
			t.Fatal(err)
		}
		return envelope.Data.Items
	}
	found := false
	for _, row := range read() {
		if row.ID != round {
			continue
		}
		for _, person := range row.Participants {
			if person["registration_number"] == number {
				found = true
			}
			if _, exists := person["registrant_phone"]; exists {
				t.Fatal("public round exposed a phone number")
			}
		}
	}
	if !found {
		t.Fatalf("missing confirmed participant for round %s", round)
	}
	if _, err := db.Exec(ctx, `UPDATE competition.events SET status='CANCELLED' WHERE id=$1::text::bigint`, event); err != nil {
		t.Fatal(err)
	}
	if rows := read(); len(rows) != 0 {
		t.Fatalf("public rounds exposed cancelled event: %+v", rows)
	}
}
