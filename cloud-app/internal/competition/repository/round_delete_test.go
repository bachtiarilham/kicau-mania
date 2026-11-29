package repository

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"kicau.cloud/control/internal/apperror"
)

func TestRoundDeleteReportsBlockingReference(t *testing.T) {
	for table, dependency := range map[string]string{
		"registrations":   "pendaftaran peserta",
		"round_judges":    "penugasan juri",
		"round_scores":    "nilai juri",
		"ingest_sessions": "sesi rekaman",
		"other":           "data terkait",
	} {
		t.Run(table, func(t *testing.T) {
			err := roundDeleteError(&pgconn.PgError{
				Code: "23503", TableName: table, Detail: "internal record details",
			})
			var public *apperror.PublicError
			if !errors.Is(err, apperror.ErrConflict) || !errors.As(err, &public) ||
				!strings.Contains(public.Message, dependency) || strings.Contains(public.Message, "internal record details") {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
	if roundDeleteError(pgx.ErrNoRows) != nil {
		t.Fatal("deleting a missing round should remain idempotent")
	}
	if !errors.Is(roundDeleteError(&pgconn.PgError{Code: "40001"}), apperror.ErrConflict) {
		t.Fatal("serialization conflicts should retain their original classification")
	}
}
