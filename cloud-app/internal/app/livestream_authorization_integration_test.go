package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kicau.cloud/control/db/queries"
	"kicau.cloud/control/internal/delivery"
)

func TestLivestreamPublisherExpiry(t *testing.T) {
	ctx, db, cloud := newIntegrationCloud(t)
	const key = "livestream-authorization-test-key"
	const run = "0123456789abcdef0123456789abcdef"
	const publisher = "00000000-0000-4000-8000-000000000001"
	password := strings.Repeat("a", 64)
	digest := sha256.Sum256([]byte(password))
	if err := cloud.User.Bootstrap(ctx, "Admin", "admin@example.test", "081200000001", "test-password-admin-010"); err != nil {
		t.Fatal(err)
	}
	var arena, engine string
	err := db.QueryRow(ctx, `WITH arena AS (
		INSERT INTO asset.arenas(name) VALUES('Livestream test') RETURNING id
	)
	INSERT INTO media.ingest_engines(arena_id,token_hash,created_by)
	SELECT id,'pairing',(SELECT id FROM iam.users WHERE email='admin@example.test') FROM arena
	RETURNING arena_id::text,id::text`).Scan(&arena, &engine)
	if err != nil {
		t.Fatal(err)
	}
	gridChannel := "web-grid-" + run
	grid := fmt.Sprintf("a-%s-e-%s-%s", arena, engine, gridChannel)
	camera := fmt.Sprintf("a-%s-e-%s-gantangan1", arena, engine)
	exec := func(statement string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, statement, args...); err != nil {
			t.Fatal(err)
		}
	}
	renew := func() {
		exec(queries.Get("LiveProgramUpsertGrant"), engine, run, gridChannel, grid, hex.EncodeToString(digest[:]), "pairing")
	}
	renew()
	exec(queries.Get("LiveInsertGrant"), engine, "camera-session", "gantangan1", camera, hex.EncodeToString(digest[:]), "pairing", 60)

	cloud.Handlers.Media.LiveKey = key
	router := delivery.Router(delivery.Options{RequestTimeout: 5 * time.Second}, cloud.Handlers)
	authorize := func(path string, wantStatus int) string {
		t.Helper()
		body := fmt.Sprintf(`{"id":%q,"action":"publish","protocol":"rtmp","user":"publisher","path":%q,"password":%q}`, publisher, path, password)
		req := httptest.NewRequest(http.MethodPost, "/internal/livestream/authorize", strings.NewReader(body))
		req.Header.Set("X-Livestream-Key", key)
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != wantStatus {
			t.Fatalf("authorize %s: status %d, want %d", path, res.Code, wantStatus)
		}
		if wantStatus != http.StatusOK {
			return ""
		}
		var payload map[string]string
		if err := json.Unmarshal(res.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		return payload["expireAt"]
	}
	if expiresAt := authorize(grid, http.StatusOK); expiresAt != "" {
		t.Fatalf("grid authorization set a fixed expiration: %s", expiresAt)
	}
	if expiresAt := authorize(camera, http.StatusOK); expiresAt == "" {
		t.Fatal("camera authorization lost its fixed expiration")
	}

	listed := func(want bool) {
		t.Helper()
		rows, err := db.Query(ctx, queries.Get("LiveCatalogCameras"))
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var found bool
		for rows.Next() {
			var row struct {
				Path      string `json:"id"`
				Publisher string `json:"publisher_id"`
			}
			if err := rows.Scan(&row); err != nil {
				t.Fatal(err)
			}
			found = found || (row.Path == grid && row.Publisher == publisher)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if found != want {
			t.Fatalf("grid publisher in reconciliation catalog = %t, want %t", found, want)
		}
	}
	renew()
	listed(true)
	exec("UPDATE media.live_grants SET expires_at=now()-interval '1 second' WHERE path=$1", grid)
	listed(false)
	authorize(grid, http.StatusUnauthorized)
	renew()
	listed(true)
	exec(queries.Get("LiveCloseSession"), engine, run, "pairing")
	listed(false)
	authorize(grid, http.StatusUnauthorized)
}
