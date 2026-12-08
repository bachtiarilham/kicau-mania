package app

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"kicau.cloud/control/db/queries"
	"kicau.cloud/control/internal/delivery"
	identity "kicau.cloud/control/internal/identity/model"
)

func TestNormalizedCompetition(t *testing.T) {
	ctx, db, cloud := newIntegrationCloud(t)
	read := func(path string) string {
		t.Helper()
		sql, err := os.ReadFile("../../db/" + path)
		if err != nil {
			t.Fatal(err)
		}
		return string(sql)
	}
	exec := func(sql string, params ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, params...); err != nil {
			t.Fatal(err)
		}
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, read("seeds/mock_data.sql")); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	var arena, category, foreignCategory, event, otherEvent, owner, round, ticket, bird, participant, gantangan string
	if err := db.QueryRow(ctx, `SELECT e.arena_id::text, e.category_id::text, e.id::text, e.owner_id::text,
		r.id::text, t.id::text, t.bird_id::text, t.user_id::text, t.gantangan_id::text
		FROM competition.events e
		JOIN competition.rounds r ON r.event_id=e.id
		JOIN competition.registrations t ON t.round_id=r.id
		JOIN asset.birds b ON b.id=t.bird_id
		WHERE t.user_id<>b.owner_id AND t.gantangan_id IS NOT NULL LIMIT 1`).Scan(
		&arena, &category, &event, &owner, &round, &ticket, &bird, &participant, &gantangan,
	); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `SELECT id::text, category_id::text FROM competition.events WHERE arena_id<>$1::bigint`,
		arena).Scan(&otherEvent, &foreignCategory); err != nil {
		t.Fatal(err)
	}
	exec("INSERT INTO judging.round_judges(round_id,judge_user_id) VALUES($1::bigint,$2::bigint)", round, owner)
	exec(`INSERT INTO judging.round_scores(arena_id,round_id,registration_id,user_id,criteria_id,score_value)
		SELECT $1::bigint,$2::bigint,$3::bigint,$4::bigint,id,8.5 FROM judging.score_criteria WHERE arena_id=$1::bigint LIMIT 1`,
		arena, round, ticket, owner)

	exec(read("migrations/024_normalize_event_registration.down.sql"))
	exec("UPDATE competition.events SET description=$2 WHERE id=$1::bigint",
		event, `<!--KICAU_OVERVIEW:{"category_ids":["1"],"competition_schedule":"08:30 – 16:45"}-->`)
	exec("UPDATE competition.events SET description=$2 WHERE id=$1::bigint",
		otherEvent, `<!--KICAU_OVERVIEW:{"category_ids":["1","2"],"competition_schedule":"12:00 – 09:00"}-->`)
	var malformed string
	if err := db.QueryRow(ctx, `INSERT INTO competition.events(arena_id,owner_id,title,event_date,description)
		VALUES($1::bigint,$2::bigint,'Malformed','2026-11-26','<!--KICAU_OVERVIEW:{-->') RETURNING id::text`,
		arena, owner).Scan(&malformed); err != nil {
		t.Fatal(err)
	}
	exec(read("migrations/024_normalize_event_registration.up.sql"))

	var preserved bool
	if err := db.QueryRow(ctx, `SELECT EXISTS (
		SELECT FROM competition.events e JOIN competition.rounds r ON r.event_id=e.id
		JOIN competition.registrations t ON t.round_id=r.id JOIN judging.round_scores s ON s.registration_id=t.id
		WHERE e.id=$1::bigint AND r.id=$2::bigint AND t.id=$3::bigint AND s.score_value=8.5
	)`, event, round, ticket).Scan(&preserved); err != nil || !preserved {
		t.Fatalf("event or dependent records lost: %v", err)
	}
	for _, id := range []string{event, otherEvent, malformed} {
		var categoryID, start, end *string
		if err := db.QueryRow(ctx, `SELECT category_id::text,event_time_start::text,event_time_end::text
			FROM competition.events WHERE id=$1::bigint`, id).Scan(&categoryID, &start, &end); err != nil {
			t.Fatal(err)
		}
		if categoryID != nil {
			t.Fatal("legacy event category was retained")
		}
		if id == event {
			if start == nil || end == nil || *start != "08:30:00" || *end != "16:45:00" {
				t.Fatal("valid legacy hours were not migrated")
			}
		} else if start != nil || end != nil {
			t.Fatal("invalid legacy hours were migrated")
		}
	}

	pre, err := cloud.Auth.Login(ctx, identity.LoginRequest{
		Email: "admin@mock.kicau.test", Password: "KicauMock2026!", DeviceID: "normalized-event-device",
	})
	if err != nil || len(pre.AccessibleScopes) == 0 {
		t.Fatalf("fixture login: %v", err)
	}
	auth, err := cloud.Auth.SelectScope(ctx, identity.SelectScopeRequest{
		PreAuthToken: pre.PreAuthToken, ScopeID: pre.AccessibleScopes[0].ScopeID, DeviceID: "normalized-event-device",
	})
	if err != nil {
		t.Fatal(err)
	}
	router := delivery.Router(delivery.Options{RequestTimeout: 15 * time.Second}, cloud.Handlers)
	call := func(method, path string, payload any, want int) map[string]any {
		t.Helper()
		body, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+auth.AccessToken)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, rec.Code, want, rec.Body)
		}
		var response struct{ Data map[string]any }
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		return response.Data
	}
	events := "/arenas/" + arena + "/events"
	created := call("POST", events, map[string]any{
		"owner_id": owner, "title": "Event baru", "event_date": "2026-11-26", "category_id": category,
		"event_time_start": "07:00", "event_time_end": "14:00",
	}, 200)
	if created["event_time_start"] != "07:00" || created["event_time_end"] != "14:00" ||
		created["category_id"] != category || created["category_name"] == "" || created["arena_address"] == nil {
		t.Fatalf("unexpected event: %#v", created)
	}
	eventPath := events + "/" + created["id"].(string)
	call("PATCH", eventPath, map[string]any{"category_id": foreignCategory}, 409)
	call("PATCH", eventPath, map[string]any{"event_time_start": "08:00"}, 400)
	call("PATCH", eventPath, map[string]any{"event_time_start": "18:00", "event_time_end": "08:00"}, 400)
	call("PATCH", eventPath, map[string]any{"event_time_start": "08:00:00", "event_time_end": "09:00"}, 400)
	updated := call("PATCH", eventPath, map[string]any{"title": "Event direvisi"}, 200)
	if updated["category_id"] != category || updated["event_time_start"] != "07:00" {
		t.Fatal("partial update reset category or hours")
	}
	cleared := call("PATCH", eventPath, map[string]any{
		"category_id": nil, "event_time_start": nil, "event_time_end": nil,
	}, 200)
	if cleared["category_id"] != nil || cleared["event_time_start"] != nil || cleared["event_time_end"] != nil {
		t.Fatal("event fields could not be cleared")
	}

	var speciesID string
	if err := db.QueryRow(ctx, "SELECT bird_species_id::text FROM asset.birds WHERE id=$1::bigint", bird).Scan(&speciesID); err != nil {
		t.Fatal(err)
	}
	newRound := call("POST", "/arenas/"+arena+"/rounds", map[string]any{
		"event_id": created["id"], "title": "Ronde Baru", "bird_species_id": speciesID, "round_number": 1,
	}, 200)
	eligibleBird := call("POST", "/birds", map[string]any{
		"name": "Burung peserta", "owner_id": participant, "bird_species_id": speciesID,
	}, 200)["id"]
	otherSpecies := call("POST", "/bird-species", map[string]any{"name": "Spesies uji registrasi"}, 200)["id"]
	wrongSpeciesBird := call("POST", "/birds", map[string]any{
		"name": "Burung beda spesies", "owner_id": participant, "bird_species_id": otherSpecies,
	}, 200)["id"]
	registration := map[string]any{
		"user_id": participant, "bird_id": eligibleBird, "round_id": newRound["id"], "entry_fee": "50000", "payment_method": "CASH",
	}
	newTicket := call("POST", "/registrations?arena_id="+arena, registration, 200)
	registrationPath := "/registrations/" + newTicket["id"].(string) + "?arena_id=" + arena
	for _, invalidBirdID := range []any{bird, wrongSpeciesBird} {
		registration["bird_id"] = invalidBirdID
		call("POST", "/registrations?arena_id="+arena, registration, 400)
		call("PATCH", registrationPath, registration, 400)
	}
	if saved := call("GET", registrationPath, nil, 200); saved["bird_id"] != eligibleBird {
		t.Fatalf("invalid edit changed the saved bird: %#v", saved)
	}
	registration["bird_id"] = eligibleBird
	registration["entry_fee"] = "60000"
	editedTicket := call("PATCH", registrationPath, registration, 200)
	if newTicket["user_id"] != participant || editedTicket["entry_fee"] != "60000.00" {
		t.Fatalf("unexpected normalized registration: %#v", editedTicket)
	}

	var asset string
	if err := db.QueryRow(ctx, `WITH engine AS (
		INSERT INTO media.ingest_engines(arena_id,token_hash,created_by)
		VALUES($1::bigint,'normalized-test',$2::bigint) RETURNING id
	), ingest AS (
		INSERT INTO media.ingest_sessions(engine_id,local_session_id,round_id,created_by)
		SELECT id,'session',$3::bigint,$2::bigint FROM engine RETURNING id,engine_id
	), mapping AS (
		INSERT INTO media.ingest_mappings(ingestion_id,channel_id,registration_id,gantangan_id,snapshot)
		SELECT id,'channel',$4::bigint,$5::bigint,'{}' FROM ingest RETURNING ingestion_id,channel_id
	)
	INSERT INTO media.recording_assets(engine_id,ingestion_id,channel_id,local_recording_id,object_key,size_bytes,sha256,started_at,ended_at)
	SELECT ingest.engine_id,mapping.ingestion_id,mapping.channel_id,'recording','test-recording',1,repeat('a',64),now(),now()
	FROM ingest JOIN mapping ON ingest.id=mapping.ingestion_id RETURNING id::text`,
		arena, owner, round, ticket, gantangan).Scan(&asset); err != nil {
		t.Fatal(err)
	}
	exec("SELECT set_config('app.actor_id',$1,false)", owner)
	exec("UPDATE iam.users SET name='Peserta terbaru', phone='081200000090' WHERE id=$1::bigint", participant)
	exec("UPDATE iam.users SET name='Pemilik terbaru', phone='081200000091' WHERE id=$1::bigint", owner)
	exec("UPDATE asset.birds SET owner_id=$2::bigint WHERE id=$1::bigint", bird, owner)
	record := call("GET", "/registrations/"+ticket+"?arena_id="+arena, nil, 200)
	if record["registrant_name"] != "Peserta terbaru" || record["registrant_phone"] != "081200000090" ||
		record["owner_name"] != "Pemilik terbaru" || record["owner_phone"] != "081200000091" {
		t.Fatalf("unexpected registration contacts: %#v", record)
	}
	for _, phone := range []string{"081200000090", ""} {
		if phone == "" {
			exec("UPDATE iam.users SET phone=NULL WHERE id=$1::bigint", participant)
		}
		var media map[string]any
		if err := cloud.Database.QueryRow(ctx, queries.Get("DesktopAssetRead"), asset).Scan(&media); err != nil || media["user_phone"] != phone {
			t.Fatalf("unexpected delivery recipient: %v, %v", media["user_phone"], err)
		}
	}
}
