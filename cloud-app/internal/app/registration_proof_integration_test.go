package app

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"kicau.cloud/control/internal/apperror"
	competitionModel "kicau.cloud/control/internal/competition/model"
	competitionRepo "kicau.cloud/control/internal/competition/repository"
	competitionUC "kicau.cloud/control/internal/competition/usecase"
	"kicau.cloud/control/internal/delivery"
	"kicau.cloud/control/internal/identity/model"
	"kicau.cloud/control/internal/infra/postgres"
	mediaService "kicau.cloud/control/internal/media/service"
)

func TestRegistrationProofSeaweed(t *testing.T) {
	endpoint, bucket := os.Getenv("KICAU_TEST_S3_ENDPOINT"), os.Getenv("KICAU_TEST_S3_BUCKET")
	if endpoint == "" || bucket == "" {
		t.Skip("Set isolated Seaweed S3 test endpoint and bucket")
	}
	ctx, db, cloud := newIntegrationCloud(t)
	seed, err := os.ReadFile("../../db/seeds/mock_data.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, "BEGIN;\n"+string(seed)+"\nCOMMIT;"); err != nil {
		t.Fatal(err)
	}
	var arena, id, otherArena string
	if err = db.QueryRow(ctx, `SELECT t.arena_id::text, t.id::text,
		(SELECT id::text FROM asset.arenas WHERE id<>t.arena_id LIMIT 1)
		FROM competition.registrations t WHERE status='PENDING_PAYMENT' AND payment_method='TRANSFER' LIMIT 1`).
		Scan(&arena, &id, &otherArena); err != nil {
		t.Fatal(err)
	}
	store, err := mediaService.NewObjects(ctx, endpoint, "us-east-1", bucket, os.Getenv("KICAU_TEST_S3_ACCESS_KEY"), os.Getenv("KICAU_TEST_S3_SECRET_KEY"))
	if err != nil {
		t.Fatal(err)
	}
	router := delivery.Router(delivery.Options{RequestTimeout: 15 * time.Second}, cloud.Handlers)
	tokenFor := func(email, device string) string {
		t.Helper()
		pre, err := cloud.Auth.Login(ctx, model.LoginRequest{Email: email, Password: "KicauMock2026!", DeviceID: device})
		if err != nil {
			t.Fatal(err)
		}
		tokens, err := cloud.Auth.SelectScope(ctx, model.SelectScopeRequest{
			PreAuthToken: pre.PreAuthToken, ScopeID: pre.AccessibleScopes[0].ScopeID, DeviceID: device,
		})
		if err != nil {
			t.Fatal(err)
		}
		return tokens.AccessToken
	}
	admin := tokenFor("admin@mock.kicau.test", "proof-admin-device")
	outsider := tokenFor("peserta.1@mock.kicau.test", "proof-participant-device")
	otherArenaOperator := tokenFor("operator.a@mock.kicau.test", "proof-operator-device")
	path := "/api/v1/registrations/" + id + "/proof?arena_id="
	call := func(method, token, arenaID string, data []byte, want int) *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		var contentType string
		if method == http.MethodPost {
			writer := multipart.NewWriter(&body)
			part, err := writer.CreateFormFile("file", "proof.png")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := part.Write(data); err != nil {
				t.Fatal(err)
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			contentType = writer.FormDataContentType()
		}
		req := httptest.NewRequest(method, path+arenaID, &body)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", contentType)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s proof got %d, want %d: %s", method, res.Code, want, res.Body)
		}
		return res
	}
	imageBytes := func(red uint8) []byte {
		t.Helper()
		var buf bytes.Buffer
		img := image.NewRGBA(image.Rect(0, 0, 1, 1))
		img.SetRGBA(0, 0, color.RGBA{R: red, A: 255})
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	location := func() string {
		t.Helper()
		var value string
		if err := db.QueryRow(ctx, "SELECT payment_proof_url FROM competition.registrations WHERE id=$1::bigint", id).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	first, second := imageBytes(50), imageBytes(100)
	if _, err := cloud.Competition.TicketAction(ctx, arena, id, "verify", ""); !errors.Is(err, apperror.ErrConflict) {
		t.Fatalf("verification without proof: %v", err)
	}
	if _, err := cloud.Competition.TicketAction(ctx, arena, id, "disqualify", "DQ"); !errors.Is(err, apperror.ErrConflict) {
		t.Fatalf("disqualification before verification: %v", err)
	}
	call("POST", outsider, arena, first, 403)
	call("POST", admin, arena, first, 200)
	oldURL := location()
	t.Cleanup(func() { _ = store.DeleteProof(ctx, oldURL) })
	call("GET", admin, otherArena, nil, 404)
	call("GET", outsider, arena, nil, 403)
	call("GET", otherArenaOperator, arena, nil, 403)
	call("POST", admin, arena, second, 200)
	newURL := location()
	t.Cleanup(func() { _ = store.DeleteProof(ctx, newURL) })
	if newURL == oldURL {
		t.Fatal("proof replacement reused key")
	}
	if _, _, err := store.GetProof(ctx, oldURL); !errors.Is(err, apperror.ErrNotFound) {
		t.Fatalf("replaced object remains readable: %v", err)
	}
	result := call("GET", admin, arena, nil, 200)
	if result.Header().Get("Content-Type") != "image/png" || !bytes.Equal(result.Body.Bytes(), second) {
		t.Fatal("replacement proof or its content metadata did not round trip")
	}
	deniedStore, err := mediaService.NewObjects(ctx, endpoint, "us-east-1", bucket, "invalid-proof-key", "invalid-proof-secret")
	if err != nil {
		t.Fatal(err)
	}
	postgresStore := &postgres.Store{Pool: cloud.Database}
	deniedUpload := competitionUC.NewCompetitionUsecase(postgresStore, nil, nil, competitionRepo.NewRegistrationRepository(postgresStore), nil, deniedStore)
	if err := deniedUpload.UploadProof(ctx, arena, id, first, "image/png"); !errors.Is(err, apperror.ErrUnavailable) || location() != newURL {
		t.Fatalf("failed S3 upload changed the saved URL: %v", err)
	}
	countProofs := func() int {
		t.Helper()
		result, err := store.Client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
			Bucket: aws.String(bucket), Prefix: aws.String("registration-proofs/" + arena + "/" + id + "/"),
		})
		if err != nil {
			t.Fatal(err)
		}
		return len(result.Contents)
	}
	before := countProofs()
	if _, err = db.Exec(ctx, `
		CREATE FUNCTION competition.fail_proof_update() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'test rollback'; END $$;
		CREATE TRIGGER fail_proof_update BEFORE UPDATE OF payment_proof_url ON competition.registrations
		FOR EACH ROW EXECUTE FUNCTION competition.fail_proof_update();
	`); err != nil {
		t.Fatal(err)
	}
	call("POST", admin, arena, first, 500)
	if location() != newURL || countProofs() != before {
		t.Fatal("failed database update changed the saved URL or leaked the staged object")
	}
	if result := call("GET", admin, arena, nil, 200); !bytes.Equal(result.Body.Bytes(), second) {
		t.Fatal("failed replacement removed the live proof")
	}
	verified, err := cloud.Competition.TicketAction(ctx, arena, id, "verify", "")
	if err != nil || verified.Status != competitionModel.RegistrationConfirmed || verified.VerifiedAt == nil {
		t.Fatalf("verify transfer with proof: %#v, %v", verified, err)
	}
	disqualified, err := cloud.Competition.TicketAction(ctx, arena, id, "disqualify", "DQ")
	if err != nil || disqualified.Status != competitionModel.RegistrationDisqualified ||
		disqualified.VerifiedAt == nil || !verified.VerifiedAt.Equal(*disqualified.VerifiedAt) {
		t.Fatalf("disqualify confirmed ticket: %#v, %v", disqualified, err)
	}
	if err := cloud.Competition.SaveScores(ctx, arena, verified.RoundID, id, "1", []competitionModel.ScoreItemRequest{{CriteriaID: "1", ScoreValue: 7}}); !errors.Is(err, apperror.ErrConflict) {
		t.Fatalf("disqualified ticket could be scored: %v", err)
	}
	restored, err := cloud.Competition.TicketAction(ctx, arena, id, "requalify", "")
	if err != nil || restored.Status != competitionModel.RegistrationConfirmed || restored.DisqualifiedAt != nil {
		t.Fatalf("restore disqualified ticket: %#v, %v", restored, err)
	}
}
