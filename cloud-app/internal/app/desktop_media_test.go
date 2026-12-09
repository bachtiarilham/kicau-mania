package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
	"github.com/jackc/pgx/v5"
	"io"
	"kicau.cloud/control/internal/apperror"
	core "kicau.cloud/control/internal/core/model"
	media "kicau.cloud/control/internal/media/model"
	mediaService "kicau.cloud/control/internal/media/service"
	uc "kicau.cloud/control/internal/media/usecase"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

type fixtureObjects struct {
	present bool
	upload  string
	starts  int
}

func (o *fixtureObjects) Begin(context.Context, string, string) (string, error) {
	o.starts++
	o.upload = "multipart-fixture"
	return o.upload, nil
}
func (o *fixtureObjects) Sign(context.Context, string, string, media.SignPart) (media.Signed, error) {
	return media.Signed{URL: "https://storage.example.test/signed-part", Headers: map[string]string{}}, nil
}
func (o *fixtureObjects) Complete(context.Context, string, string, []media.Part) error {
	o.present = true
	return nil
}
func (o *fixtureObjects) Exists(context.Context, string, int64, string) (bool, error) {
	return o.present, nil
}
func (o *fixtureObjects) Parts(_ context.Context, _ string, id string) ([]media.Part, error) {
	if id != o.upload {
		return nil, apperror.ErrNotFound
	}
	return []media.Part{{Number: 1, ETag: "fixture", SHA256: "fixture"}}, nil
}
func (o *fixtureObjects) RecordingURL(context.Context, string, bool, time.Time) (media.SignedRecording, error) {
	return media.SignedRecording{URL: "https://storage.example.test/private-download", ExpiresIn: 60}, nil
}
func testDesktopMedia(t *testing.T, c *Container, migrationDB *pgx.Conn, call func(string, string, any, int) map[string]any, token, refresh *string, arena, round, ticket, gantangan string) {
	t.Helper()
	ctx := context.Background()
	objects := &fixtureObjects{}
	business := c.Handlers.Media.UC.(*uc.UseCase)
	business.Objects = objects
	actorToken, actorRefresh := *token, *refresh
	defer func() { *token, *refresh = actorToken, actorRefresh }()
	engineID, _ := core.NewID()
	pair := call("POST", "/media/engine-pairings/"+engineID, map[string]any{"arena_id": arena}, 200)
	engineToken := pair["token"].(string)
	pairedEngineID := pair["id"].(string)
	badArena, _ := core.NewID()
	call("POST", "/media/engine-pairings/"+badArena, map[string]any{"arena_id": badArena}, 400)
	sessionID := "desktop-session-fixture"
	mapping := map[string]any{"engine_id": pairedEngineID, "session_id": sessionID, "round_id": round, "mappings": []map[string]any{{"channel_id": "gantangan01", "registration_id": ticket, "gantangan_id": gantangan}}}
	ingestion := call("POST", "/media/recording-ingestions", mapping, 200)
	again := call("POST", "/media/recording-ingestions", mapping, 200)
	if ingestion["id"] != again["id"] {
		t.Fatal("duplicate ingestion")
	}
	call("POST", "/registrations/"+ticket+"/disqualify?arena_id="+arena, map[string]any{"reason": "Verifikasi rekaman peserta"}, 200)
	mapping["session_id"] = "disqualified-session-fixture"
	call("POST", "/media/recording-ingestions", mapping, 200)
	mapping["session_id"] = sessionID
	call("POST", "/registrations/"+ticket+"/requalify?arena_id="+arena, map[string]any{}, 200)
	changed := map[string]any{}
	for k, v := range mapping {
		changed[k] = v
	}
	changed["mappings"] = []map[string]any{{"channel_id": "gantangan02", "registration_id": ticket, "gantangan_id": gantangan}}
	call("POST", "/media/recording-ingestions", changed, 409)
	*token = engineToken
	call("GET", "/auth/me", nil, 401)
	digest := sha256.Sum256([]byte("recording fixture"))
	payload := map[string]any{"session_id": sessionID, "channel_id": "gantangan01", "recording_id": "recording-fixture", "size_bytes": 17, "sha256": hex.EncodeToString(digest[:]), "started_at": time.Now().Add(-time.Minute).UTC(), "ended_at": time.Now().UTC()}
	asset := call("POST", "/media/recording-uploads", payload, 200)
	id := asset["id"].(string)
	again = call("POST", "/media/recording-uploads", payload, 200)
	if again["id"] != id || objects.starts != 1 {
		t.Fatal("upload not idempotent")
	}
	bad := map[string]any{}
	for k, v := range payload {
		bad[k] = v
	}
	bad["size_bytes"] = 18
	call("POST", "/media/recording-uploads", bad, 409)
	call("POST", "/media/recording-uploads/"+id+"/parts", map[string]any{"number": 2, "sha256": "fixture"}, 400)
	call("POST", "/media/recording-uploads/"+id+"/parts", map[string]any{"number": 1, "sha256": "fixture"}, 200)
	done := call("PUT", "/media/recording-uploads/"+id+"/completion", nil, 200)
	if done["state"] != "UPLOADED" {
		t.Fatal("completion not persisted")
	}
	repeated := call("PUT", "/media/recording-uploads/"+id+"/completion", nil, 200)
	uploadedAt, err := time.Parse(time.RFC3339Nano, done["uploaded_at"].(string))
	if err != nil {
		t.Fatal(err)
	}
	expiresAt, err := time.Parse(time.RFC3339Nano, done["expires_at"].(string))
	if err != nil || expiresAt.Sub(uploadedAt) != 120*time.Hour || repeated["expires_at"] != done["expires_at"] {
		t.Fatalf("invalid or mutable recording expiry: %v, %v", expiresAt, err)
	}
	*token = actorToken
	page := call("GET", "/media/recordings?arena_id="+arena, nil, 200)
	if len(page["items"].([]any)) != 1 {
		t.Fatal("recording list missing asset")
	}
	read := call("GET", "/media/recordings/"+id, nil, 200)
	if read["multipart_id"] != nil || read["registration_id"] != ticket {
		t.Fatal("unsafe/mismatched recording")
	}
	call("GET", "/media/recordings/"+id+"/download", nil, 200)
	call("POST", "/media/recordings/"+id+"/deliveries/whatsapp", nil, 200)
	call("POST", "/arenas/"+arena+"/rounds/"+round+"/deliveries/whatsapp", nil, 200)
	publicCode := read["public_code"].(string)
	*token = ""
	call("GET", "/media/shared-recordings/"+publicCode, nil, 401)
	*token = actorToken
	call("GET", "/media/shared-recordings/"+publicCode, nil, 403)
	call("POST", "/users", map[string]any{
		"name": "Peserta lain", "email": "other-recording-owner@example.test", "phone": "081290000021",
		"password": "test-password-other-010", "is_active": true, "roles": []string{"PESERTA_LOMBA"},
	}, 200)
	participant := func(email, password, device string) {
		t.Helper()
		*token = ""
		pre := call("POST", "/auth/login", map[string]any{"email": email, "password": password, "device_id": device}, 200)
		session := call("POST", "/auth/select-scope", map[string]any{
			"pre_auth_token": pre["pre_auth_token"], "scope_id": "global:PESERTA_LOMBA", "device_id": device,
		}, 200)
		*token = session["access_token"].(string)
	}
	participant("other-recording-owner@example.test", "test-password-other-010", "recording-other")
	noRecordings := call("GET", "/media/my-recordings", nil, 200)
	if len(noRecordings["items"].([]any)) != 0 {
		t.Fatal("participant recording list exposed another registration")
	}
	call("GET", "/media/shared-recordings/"+publicCode, nil, 404)
	participant("owner@example.test", "test-password-owner-010", "recording-owner")
	refreshed := call("POST", "/auth/refresh", nil, 200)
	*token = refreshed["access_token"].(string)
	own := call("GET", "/media/my-recordings", nil, 200)["items"].([]any)
	if len(own) != 1 || own[0].(map[string]any)["public_code"] != publicCode {
		t.Fatal("missing participant recording", own)
	}
	call("GET", "/media/shared-recordings/"+publicCode, nil, 200)
	applyMigration := func(file string) {
		t.Helper()
		sql, err := os.ReadFile("../../db/migrations/028_recording_retention." + file + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := migrationDB.Exec(ctx, string(sql)); err != nil {
			t.Fatal(err)
		}
	}
	applyMigration("down")
	legacyUploadedAt := time.Now().UTC().Truncate(time.Second).Add(-120 * time.Hour)
	if _, err := c.Database.Exec(ctx, "UPDATE media.recording_assets SET updated_at=$2 WHERE id=$1::text::bigint", id, legacyUploadedAt); err != nil {
		t.Fatal(err)
	}
	applyMigration("up")
	var backfilledUpload, backfilledExpiry time.Time
	if err := c.Database.QueryRow(ctx, "SELECT uploaded_at, expires_at FROM media.recording_assets WHERE id=$1::text::bigint", id).Scan(&backfilledUpload, &backfilledExpiry); err != nil {
		t.Fatal(err)
	}
	if !backfilledUpload.Equal(legacyUploadedAt) || !backfilledExpiry.Equal(legacyUploadedAt.Add(120*time.Hour)) {
		t.Fatalf("legacy deadline changed: upload %v, expiry %v", backfilledUpload, backfilledExpiry)
	}
	call("GET", "/media/shared-recordings/"+publicCode, nil, 404)
	*token, *refresh = actorToken, actorRefresh
	call("GET", "/media/recordings/"+id+"/download", nil, 404)
	call("POST", "/media/recordings/"+id+"/deliveries/whatsapp", nil, 404)
	if c.RecordingWorker != nil {
		testRecordingWorkerPurge(t, c, id)
	}
	call("GET", "/public/watch/"+publicCode, nil, 404)
	payload["recording_id"] = "recording-second-session"
	objects.present = false
	*token = engineToken
	second := call("POST", "/media/recording-uploads", payload, 200)
	if second["id"] == id {
		t.Fatal("second recording overwrote first asset")
	}
	*token = actorToken
	call("DELETE", "/media/engine-pairings/"+pairedEngineID, nil, 200)
	*token = engineToken
	call("GET", "/media/recording-uploads/"+id, nil, 401)
	*token = actorToken
	rotated := call("POST", "/media/engine-pairings/"+engineID, map[string]any{"arena_id": arena}, 200)
	*token = rotated["token"].(string)
	call("GET", "/media/recording-uploads/"+id, nil, 200)
	call("DELETE", "/media/engine-pairing", nil, 200)
	call("DELETE", "/media/engine-pairing", nil, 200)
	call("GET", "/media/recording-uploads/"+id, nil, 401)
	*token = engineToken
	call("GET", "/media/recording-uploads/"+id, nil, 401)
	*token = actorToken
	var count int
	var stored string
	if e := c.Database.QueryRow(ctx, "SELECT count(*),min(token_hash) FROM media.ingest_engines WHERE id=$1::text::bigint", pairedEngineID).Scan(&count, &stored); e != nil || count != 1 || strings.Contains(stored, engineToken) {
		t.Fatal("unsafe engine credential", e)
	}
}

func testRecordingWorkerPurge(t *testing.T, c *Container, id string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	runner := *c.RecordingWorker
	storage := runner.Storage.(*mediaService.Objects)
	if !strings.HasPrefix(storage.Bucket, "kicau-test-") {
		t.Fatal("Refusing a non-test bucket")
	}
	runID, err := core.NewID()
	if err != nil {
		t.Fatal(err)
	}
	original := "arenas/recording-test/" + runID + ".mkv"
	preview := "recording-previews/" + id + ".mp4"
	proof := "registration-proofs/" + runID + ".png"
	for _, key := range []string{original, preview, proof} {
		_, err := storage.Client.PutObject(ctx, &s3.PutObjectInput{
			Bucket: aws.String(storage.Bucket), Key: aws.String(key), Body: bytes.NewReader([]byte("fixture")),
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_ = storage.DeleteRecording(ctx, key)
		})
	}
	deadline := time.Now().Add(20 * time.Second)
	signed, err := storage.RecordingURL(ctx, preview, true, deadline)
	if err != nil || signed.ExpiresIn <= 0 || signed.ExpiresIn > 20 {
		t.Fatalf("unexpected playback URL lifetime %d: %v", signed.ExpiresIn, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, signed.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Range", "bytes=0-2")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil || res.StatusCode != http.StatusPartialContent || string(body) != "fix" {
		t.Fatalf("SeaweedFS playback range: status %d, body %q, error %v", res.StatusCode, body, err)
	}
	if _, err := c.Database.Exec(ctx, "UPDATE media.recording_assets SET object_key=$2, preview_key=$3 WHERE id=$1::text::bigint", id, original, preview); err != nil {
		t.Fatal(err)
	}

	runner.PurgeEnabled = true
	workerCtx, stopWorker := context.WithCancel(ctx)
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		runner.Run(workerCtx)
	}()
	defer func() {
		stopWorker()
		<-stopped
	}()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		var purged bool
		if err := c.Database.QueryRow(ctx, "SELECT purged_at IS NOT NULL FROM media.recording_assets WHERE id=$1::text::bigint", id).Scan(&purged); err != nil {
			t.Fatal(err)
		}
		if purged {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("worker did not mark expired recording purged")
		case <-ticker.C:
		}
	}

	for _, key := range []string{original, preview, proof} {
		_, err := storage.Client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(storage.Bucket), Key: aws.String(key)})
		if key == proof {
			if err != nil {
				t.Fatalf("payment proof is missing: %v", err)
			}
			continue
		}
		var apiError smithy.APIError
		if !errors.As(err, &apiError) || (apiError.ErrorCode() != "NotFound" && apiError.ErrorCode() != "NoSuchKey") {
			t.Fatalf("recording object should be missing: %v", err)
		}
	}
}
