package app

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"kicau.cloud/control/db/queries"
)

func TestRegistrationStatusMigration(t *testing.T) {
	ctx, db, _ := newIntegrationDatabase(t, "026")
	exec := func(sql string) {
		t.Helper()
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`BEGIN;
		SELECT set_config('app.actor_id','1',true);
		INSERT INTO iam.users(id,name) VALUES (1,'Participant');
		INSERT INTO asset.arenas(id,name) VALUES (1,'Arena');
		INSERT INTO asset.bird_species(id,name) VALUES (1,'Species');
		INSERT INTO asset.gantangan(id,arena_id,number,baris,kolom) VALUES (1,1,1,1,1);
		INSERT INTO asset.birds(id,name,owner_id,bird_species_id)
		SELECT n,'Bird '||n,1,1 FROM generate_series(1,6) n;
		INSERT INTO competition.events(id,arena_id,owner_id,title,event_date) VALUES (1,1,1,'Event',current_date);
		INSERT INTO competition.rounds(id,arena_id,event_id,bird_species_id,round_number,title)
		VALUES (1,1,1,1,1,'Round');
		INSERT INTO competition.registrations(id,user_id,arena_id,round_id,bird_id,entry_fee)
		SELECT n,1,1,1,n,100 FROM generate_series(1,6) n;
		UPDATE competition.registrations SET payment_proof=decode('01','hex'), payment_proof_mime='image/png' WHERE id=1;
		UPDATE competition.registrations SET payment_status='REJECTED' WHERE id=2;
		UPDATE competition.registrations SET status='CONFIRMED',payment_status='VERIFIED',verified_at=now() WHERE id IN (3,4);
		UPDATE competition.registrations SET gantangan_id=1 WHERE id=4;
		UPDATE competition.registrations SET participant_status='DISQUALIFIED',disqualification_reason='DQ',disqualified_at=now() WHERE id IN (4,6);
		UPDATE competition.registrations SET status='CANCELLED',payment_status='VERIFIED',verified_at=now() WHERE id=5;
		COMMIT;`)
	sql, err := os.ReadFile("../../db/migrations/027_registration_status_and_proof.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range []struct{ expected, repair string }{
		{"Registration proof must be migrated first. IDs: 1", "UPDATE competition.registrations SET payment_proof=NULL,payment_proof_mime=NULL WHERE id=1"},
		{"Incompatible registration statuses. IDs: 6", "UPDATE competition.registrations SET participant_status='ACTIVE',disqualification_reason=NULL,disqualified_at=NULL WHERE id=6"},
	} {
		_, err := db.Exec(ctx, string(sql))
		if err == nil || !strings.Contains(err.Error(), problem.expected) {
			t.Fatalf("expected %q, got %v", problem.expected, err)
		}
		exec("ROLLBACK")
		exec(problem.repair)
	}
	exec(string(sql))
	var statuses []string
	var verified int
	if err := db.QueryRow(ctx, `SELECT array_agg(status::text ORDER BY id), count(*) FILTER (WHERE verified_at IS NOT NULL)
		FROM competition.registrations`).Scan(&statuses, &verified); err != nil {
		t.Fatal(err)
	}
	want := []string{"PENDING_PAYMENT", "PAYMENT_REJECTED", "CONFIRMED", "DISQUALIFIED", "CANCELLED", "PENDING_PAYMENT"}
	if !slices.Equal(statuses, want) || verified != 3 {
		t.Fatalf("unexpected migrated statuses %v, verified %d", statuses, verified)
	}
	_, err = db.Exec(ctx, "UPDATE competition.registrations SET gantangan_id=1 WHERE id=3")
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" || pgErr.ConstraintName != "registrations_confirmed_gantangan_uidx" {
		t.Fatalf("expected a disqualified ticket to keep its gantangan: %v", err)
	}
	var mapping map[string]any
	if err := db.QueryRow(ctx, queries.Get("DesktopMappingValidate"), "4", "1", "1", "1").Scan(&mapping); err != nil {
		t.Fatalf("disqualified ticket should still allow recording: %v", err)
	}
}
