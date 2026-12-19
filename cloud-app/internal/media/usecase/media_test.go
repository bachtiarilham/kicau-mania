package usecase_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	authModel "kicau.cloud/control/internal/auth/model"
	"net/url"
	"strings"
	"testing"
	"time"

	"kicau.cloud/control/internal/apperror"
	core "kicau.cloud/control/internal/core/model"
	identityContract "kicau.cloud/control/internal/identity/contract"
	identityModel "kicau.cloud/control/internal/identity/model"
	identityUsecase "kicau.cloud/control/internal/identity/usecase"
	mediaModel "kicau.cloud/control/internal/media/model"
	"kicau.cloud/control/internal/media/usecase"
)

type mockData struct {
	oneFn  func(context.Context, string, ...any) (core.Record, error)
	manyFn func(context.Context, string, ...any) ([]core.Record, error)
	execFn func(context.Context, string, ...any) error
}

func (m *mockData) One(ctx context.Context, name string, args ...any) (core.Record, error) {
	if m.oneFn != nil {
		return m.oneFn(ctx, name, args...)
	}
	return core.Record{}, nil
}

func (m *mockData) Many(ctx context.Context, name string, args ...any) ([]core.Record, error) {
	if m.manyFn != nil {
		return m.manyFn(ctx, name, args...)
	}
	return nil, nil
}

func (m *mockData) Exec(ctx context.Context, name string, args ...any) error {
	if m.execFn != nil {
		return m.execFn(ctx, name, args...)
	}
	return nil
}

func (m *mockData) Do(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

type mockACL struct{}

func TestOpenLiveUsesEncryptedSRTGrant(t *testing.T) {
	var path, storedHash string
	uc := &usecase.UseCase{
		LiveIngestURL: "srt://ingest.test:8890", LiveKey: strings.Repeat("k", 32), LiveSRTPassphrase: strings.Repeat("p", 32), LiveSRTLatencyMS: 120,
		DB: &mockData{execFn: func(_ context.Context, name string, args ...any) error {
			if name == "LiveInsertGrant" {
				path, storedHash = args[3].(string), args[4].(string)
			}
			return nil
		}},
	}
	request := mediaModel.LiveRequest{SessionID: "session", Channels: []string{"camera"}, DurationSeconds: 60}
	engine := core.Record{"arena_id": "2", "id": "7"}
	grants, err := uc.OpenLive(t.Context(), engine, "pairing-test", request)
	if err != nil || len(grants) != 1 {
		t.Fatalf("open SRT grant: %v", err)
	}
	got, err := url.Parse(grants[0].URL)
	if err != nil || got.Scheme != "srt" || got.Path != "" || got.Query().Get("latency") != "120000" || got.Query().Get("pbkeylen") != "32" {
		t.Fatal("unexpected SRT configuration")
	}
	parts := strings.Split(got.Query().Get("streamid"), ":")
	if len(parts) != 4 || parts[0] != "publish" || parts[1] != path || path != "a-2-e-7-camera" || parts[2] != "publisher" {
		t.Fatal("unexpected SRT path or publisher")
	}
	digest := sha256.Sum256([]byte(parts[3]))
	if hex.EncodeToString(digest[:]) != storedHash {
		t.Fatal("SRT grant digest mismatch")
	}
	uc.LiveIngestURL = "rtmps://ingest.test:1936"
	if _, err := uc.OpenLive(t.Context(), engine, "pairing-test", request); !errors.Is(err, apperror.ErrUnavailable) {
		t.Fatal("RTMPS grant should be rejected")
	}
}

func TestProgramFocusLeaseOnlyGrantsCamerasInCurrentRound(t *testing.T) {
	const run = "0123456789abcdef0123456789abcdef"
	const token = "pairing-test"
	const channel = "web-focus-" + run + "-0"
	digest := sha256.Sum256([]byte(token))
	pairing := hex.EncodeToString(digest[:])
	tiles := []mediaModel.ProgramTile{{Name: "gantangan01", Width: 0.5, Height: 1, Focus: true}, {Name: "gantangan02", X: 0.5, Width: 0.5, Height: 1}}
	prior := core.Record{"active": true, "mode": "ROUND", "run_id": run, "instance": run, "engine_id": "7", "pairing_hash": pairing, "tiles": tiles}
	var leasedPath, leasedHash string
	uc := &usecase.UseCase{
		LiveIngestURL: "srt://ingest.test:8890", LiveKey: strings.Repeat("k", 32), LiveSRTPassphrase: strings.Repeat("p", 32),
		DB: &mockData{
			oneFn: func(_ context.Context, name string, _ ...any) (core.Record, error) {
				if name == "LiveProgramGet" {
					return prior, nil
				}
				return core.Record{}, nil
			},
			manyFn: func(_ context.Context, name string, _ ...any) ([]core.Record, error) {
				if name != "LiveProgramFocusGrants" {
					t.Fatalf("unexpected query %s", name)
				}
				if leasedPath == "" {
					return nil, nil
				}
				return []core.Record{{"channel_id": channel}}, nil
			},
			execFn: func(_ context.Context, name string, args ...any) error {
				if name == "LiveProgramUpsertGrant" && args[2] == channel {
					leasedPath, leasedHash = args[3].(string), args[4].(string)
				}
				return nil
			},
		},
	}
	if _, err := uc.RequestProgramFocus(t.Context(), "2", run, "1"); !errors.Is(err, apperror.ErrNotFound) {
		t.Fatalf("request for unsupported camera: %v", err)
	}
	if _, err := uc.RequestProgramFocus(t.Context(), "2", strings.Repeat("a", 32), "0"); !errors.Is(err, apperror.ErrNotFound) {
		t.Fatalf("request for stale round: %v", err)
	}
	if leasedPath != "" {
		t.Fatal("invalid requests created a focus lease")
	}
	if path, err := uc.RequestProgramFocus(t.Context(), "2", run, "0"); err != nil || path != leasedPath || path != "a-2-e-7-"+channel {
		t.Fatal(err)
	}
	in := mediaModel.ProgramRequest{Instance: run, Mode: "ROUND", RunID: run, Tiles: tiles}
	grant, err := uc.SetProgram(t.Context(), core.Record{"id": "7", "arena_id": "2"}, token, in)
	if err != nil || len(grant.Focus) != 1 {
		t.Fatalf("heartbeat focus grants = %+v, %v", grant.Focus, err)
	}
	got, err := url.Parse(grant.Focus[0])
	if err != nil || got.Scheme != "srt" || got.Path != "" || got.Query().Get("passphrase") != strings.Repeat("p", 32) {
		t.Fatalf("heartbeat used an unexpected destination: %v", err)
	}
	streamID := strings.Split(got.Query().Get("streamid"), ":")
	if len(streamID) != 4 || streamID[0] != "publish" || streamID[1] != leasedPath || streamID[2] != "publisher" {
		t.Fatal("unexpected SRT stream ID")
	}
	password := sha256.Sum256([]byte(streamID[3]))
	if hex.EncodeToString(password[:]) != leasedHash {
		t.Fatal("heartbeat password does not match the lease")
	}
}

func (m *mockACL) Require(context.Context, string, string, ...string) error {
	return nil
}

type mediaUserRepository struct {
	identityContract.UserRepository
	profile identityModel.UserProfile
}

func (r mediaUserRepository) GetProfile(context.Context, string) (*identityModel.UserProfile, error) {
	return &r.profile, nil
}

func TestSuperadminCanManageEnginePairing(t *testing.T) {
	ctx := context.Background()
	users := &mediaUserRepository{profile: identityModel.UserProfile{Roles: []string{"SUPERADMIN"}}}
	var revoked bool
	uc := &usecase.UseCase{
		DB: &mockData{
			oneFn: func(context.Context, string, ...any) (core.Record, error) {
				return core.Record{"id": "4", "arena_id": "3"}, nil
			},
			execFn: func(_ context.Context, name string, _ ...any) error {
				revoked = name == "DesktopEngineRevoke"
				return nil
			},
		},
		ACL: identityUsecase.NewUserUsecase(nil, users, nil),
	}
	pairing, err := uc.Pair(ctx, "1", "4", "3")
	if err != nil || len(core.Text(pairing, "token")) != 64 {
		t.Fatalf("expected an engine token, got error %v", err)
	}
	if err := uc.Revoke(ctx, "1", "4"); err != nil || !revoked {
		t.Fatalf("expected engine revocation, got error %v", err)
	}
	users.profile.Roles = []string{"OPERATOR_MEGA_APPS"}
	if _, err := uc.Pair(ctx, "1", "4", "3"); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatalf("expected operator pairing to be denied, got %v", err)
	}
	if err := uc.Revoke(ctx, "1", "4"); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatalf("expected operator revocation to be denied, got %v", err)
	}
}

func TestSuperadminArchiveAccess(t *testing.T) {
	ctx := context.Background()
	var ownerFilter any
	db := &mockData{
		oneFn: func(context.Context, string, ...any) (core.Record, error) {
			return core.Record{"user_id": "2", "arena_id": "3", "state": "UPLOADED", "expires_at": time.Now().Add(time.Hour).Format(time.RFC3339Nano)}, nil
		},
		manyFn: func(_ context.Context, _ string, args ...any) ([]core.Record, error) {
			ownerFilter = args[len(args)-1]
			return nil, nil
		},
	}
	users := &mediaUserRepository{profile: identityModel.UserProfile{Roles: []string{"SUPERADMIN"}}}
	uc := &usecase.UseCase{
		DB:      db,
		ACL:     identityUsecase.NewUserUsecase(nil, users, nil),
		Objects: &mockObjects{downloadURL: "https://storage.test/archive.mp4"},
	}
	if _, err := uc.List(ctx, "1", "3", "", "", "", "", 25); err != nil || ownerFilter != nil {
		t.Fatalf("Superadmin archive list filtered by owner: %v, %v", ownerFilter, err)
	}
	if url, err := uc.Download(ctx, "1", "4"); err != nil || url.URL == "" {
		t.Fatalf("Superadmin download failed: %v, %v", url, err)
	}
	if _, err := uc.DeliverWhatsApp(ctx, "1", "4", ""); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatalf("expected archive access to exclude sending another user's recording: %v", err)
	}
	users.profile.Roles = []string{"JURI_LAPANGAN"}
	if _, err := uc.List(ctx, "1", "3", "", "", "", "", 25); err != nil || ownerFilter != "1" {
		t.Fatalf("Juri archive list must be filtered by owner: %v, %v", ownerFilter, err)
	}
	if _, err := uc.Download(ctx, "1", "4"); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatalf("expected download to reject a Juri who does not own the recording: %v", err)
	}
}

type mockObjects struct {
	downloadURL string
}

func (m *mockObjects) Begin(context.Context, string, string) (string, error) { return "", nil }
func (m *mockObjects) Sign(context.Context, string, string, mediaModel.SignPart) (mediaModel.Signed, error) {
	return mediaModel.Signed{}, nil
}
func (m *mockObjects) Complete(context.Context, string, string, []mediaModel.Part) error {
	return nil
}
func (m *mockObjects) Exists(context.Context, string, int64, string) (bool, error) {
	return true, nil
}
func (m *mockObjects) Parts(context.Context, string, string) ([]mediaModel.Part, error) {
	return nil, nil
}
func (m *mockObjects) RecordingURL(context.Context, string, bool, time.Time) (mediaModel.SignedRecording, error) {
	return mediaModel.SignedRecording{URL: m.downloadURL}, nil
}

type mockWhatsApp struct {
	sentTo   string
	sentText string
}

func (m *mockWhatsApp) SendMessage(ctx context.Context, phone, message string) error {
	m.sentTo = phone
	m.sentText = message
	return nil
}

func TestUseCase_DeliverWhatsApp(t *testing.T) {
	ctx := context.Background()
	assetID := "1"
	publicCode := "018f0a00-1111-7000-8000-000000000001"
	regID := "018f0a00-2222-7000-8000-000000000002"
	arenaID := "018f0a00-3333-7000-8000-000000000003"
	actorID := "018f0a00-4444-7000-8000-000000000004"

	db := &mockData{
		oneFn: func(ctx context.Context, name string, args ...any) (core.Record, error) {
			if name == "DesktopAssetRead" {
				return core.Record{
					"public_code": publicCode, "id": assetID,
					"state":           "UPLOADED",
					"expires_at":      time.Now().Add(time.Hour).Format(time.RFC3339Nano),
					"registration_id": regID,
					"arena_id":        arenaID,
					"user_id":         actorID,
					"channel_id":      "cam-05",
					"object_key":      "arenas/test/video.mkv",
					"user_phone":      "081298765432",
					"snapshot": map[string]any{
						"bird_name":       "Halilintar",
						"registrant_name": "Budi Santoso",
					},
				}, nil
			}
			return nil, nil
		},
	}

	wa := &mockWhatsApp{}
	obj := &mockObjects{downloadURL: "https://storage.test/presigned-video.mp4"}

	uc := &usecase.UseCase{
		DB:       db,
		ACL:      &mockACL{},
		Objects:  obj,
		WhatsApp: wa,
	}

	res, err := uc.DeliverWhatsApp(ctx, actorID, assetID, "https://kicau.app")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.Status != "SENT" {
		t.Errorf("expected status SENT, got %s", res.Status)
	}
	if res.RecipientPhone != "081298765432" {
		t.Errorf("expected phone 081298765432, got %s", res.RecipientPhone)
	}
	if wa.sentTo != "081298765432" {
		t.Errorf("expected WA sent to 081298765432, got %s", wa.sentTo)
	}
	if res.StreamingURL != "https://kicau.app/v/"+publicCode {
		t.Errorf("expected streaming url https://kicau.app/v/%s, got %s", assetID, res.StreamingURL)
	}
}

func TestParticipantWatchOwnershipAndExpiry(t *testing.T) {
	ctx := t.Context()
	code := "018f0a00-1111-7000-8000-000000000001"
	expiry := time.Now().Add(time.Hour)
	row := core.Record{"id": "1", "bird_name": "Petir", "object_key": "arenas/test/video.mkv",
		"expires_at": expiry.Format(time.RFC3339Nano)}
	db := &mockData{oneFn: func(_ context.Context, name string, args ...any) (core.Record, error) {
		switch name {
		case "RecordingParticipantRole":
			return core.Record{"id": args[0]}, nil
		case "ParticipantRecordingGet":
			if args[0] == "1" && args[1] == code {
				return row, nil
			}
		}
		return nil, apperror.ErrNotFound
	}}
	uc := &usecase.UseCase{DB: db, Objects: &mockObjects{downloadURL: "https://storage.test/signed"}}
	owner := authModel.UserIdentity{UserID: "1", ActiveRole: identityModel.RolePesertaLomba}
	watch, err := uc.ParticipantWatch(ctx, owner, code)
	if err != nil || watch.BirdName != "Petir" || watch.PlaybackStatus != "PREPARING" || watch.StreamingURL != "" || watch.DownloadURL == "" {
		t.Fatalf("unexpected preparing recording: %+v, %v", watch, err)
	}
	row["preview_key"], row["preview_ready_at"] = "recording-previews/1.mp4", time.Now().Format(time.RFC3339Nano)
	watch, err = uc.ParticipantWatch(ctx, owner, code)
	if err != nil || watch.PlaybackStatus != "READY" || watch.StreamingURL == "" {
		t.Fatalf("unexpected playable recording: %+v, %v", watch, err)
	}
	other := authModel.UserIdentity{UserID: "2", ActiveRole: identityModel.RolePesertaLomba}
	if _, err := uc.ParticipantWatch(ctx, other, code); !errors.Is(err, apperror.ErrNotFound) {
		t.Fatalf("other participant received %v", err)
	}
	row["expires_at"] = time.Now().Format(time.RFC3339Nano)
	if _, err := uc.ParticipantWatch(ctx, owner, code); !errors.Is(err, apperror.ErrNotFound) {
		t.Fatalf("expired recording received %v", err)
	}
	owner.ActiveRole = identityModel.RoleAdministratorMegaApps
	if _, err := uc.ParticipantWatch(ctx, owner, code); !errors.Is(err, apperror.ErrForbidden) {
		t.Fatalf("admin scope received %v", err)
	}
}
