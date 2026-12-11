package usecase_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"kicau.cloud/control/internal/apperror"
	core "kicau.cloud/control/internal/core/model"
	"kicau.cloud/control/internal/media/model"
	"kicau.cloud/control/internal/media/usecase"
)

func TestProgramPrimaryControlsAreIdempotentAndIndependentOfRound(t *testing.T) {
	instance := strings.Repeat("a", 32)
	id := strings.Repeat("b", 32)
	playID := strings.Repeat("c", 32)
	stopID := strings.Repeat("d", 32)
	digest := sha256.Sum256([]byte("token"))
	primary := model.PrimaryPlayback{Type: "OVERVIEW"}
	program := core.Record{"active": true, "primary_enabled": true, "instance": instance,
		"engine_id": "7", "pairing_hash": hex.EncodeToString(digest[:]), "mode": "ROUND"}
	writes := 0
	uc := &usecase.UseCase{DB: &mockData{
		oneFn: func(_ context.Context, name string, args ...any) (core.Record, error) {
			switch name {
			case "LiveProgramGet":
				program["primary"] = primary
				return program, nil
			case "LiveAdsGet":
				return core.Record{"revision": 4, "ads": []model.Ad{{ID: id, Name: "Welcome.mp4", DurationMS: 8000}}}, nil
			case "LiveProgramLockArena", "LiveLockEngine":
				return core.Record{}, nil
			default:
				t.Fatalf("unexpected query %q", name)
				return nil, nil
			}
		},
		execFn: func(_ context.Context, name string, args ...any) error {
			if name != "LiveProgramSetPrimary" || args[0] != "2" || args[1] != instance {
				t.Fatalf("unexpected write %s %v", name, args)
			}
			writes++
			return json.Unmarshal([]byte(args[2].(string)), &primary)
		},
	}}
	engine := core.Record{"id": "7", "arena_id": "2"}
	play := model.PrimaryCommand{Type: "VIDEO", Instance: instance, CommandID: playID, VideoID: id}
	started, err := uc.SetProgramPrimary(t.Context(), engine, "token", play)
	if err != nil || len(started.Videos) != 1 || started.StartedAtMS <= 0 {
		t.Fatalf("start = %+v, %v", started, err)
	}
	program["mode"] = "ADS"
	repeated, err := uc.SetProgramPrimary(t.Context(), engine, "token", play)
	if err != nil || repeated.StartedAtMS != started.StartedAtMS || writes != 1 {
		t.Fatalf("retry restarted the video: %+v %v (%d writes)", repeated, err, writes)
	}
	stop := model.PrimaryCommand{Type: "OVERVIEW", Instance: instance, CommandID: stopID, ExpectedID: playID}
	result, err := uc.SetProgramPrimary(t.Context(), engine, "token", stop)
	if err != nil || result.Type != "OVERVIEW" || writes != 2 {
		t.Fatalf("stop = %+v, %v (%d writes)", result, err, writes)
	}
	if _, err := uc.SetProgramPrimary(t.Context(), engine, "token", play); !errors.Is(err, apperror.ErrConflict) || writes != 2 {
		t.Fatalf("old command should not replace the latest one: %v", err)
	}
	if _, err := uc.SetProgramPrimary(t.Context(), engine, "other-token", stop); !errors.Is(err, apperror.ErrConflict) {
		t.Fatalf("foreign pairing should not update the program: %v", err)
	}
}
