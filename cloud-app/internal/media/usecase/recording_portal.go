package usecase

import (
	"context"
	"errors"
	"strings"
	"time"

	"kicau.cloud/control/internal/apperror"
	auth "kicau.cloud/control/internal/auth/model"
	core "kicau.cloud/control/internal/core/model"
	identity "kicau.cloud/control/internal/identity/model"
	"kicau.cloud/control/internal/media/model"
)

func recordingExpiry(row core.Record) time.Time {
	expiry, _ := time.Parse(time.RFC3339Nano, text(row, "expires_at"))
	return expiry
}

func (u *UseCase) requireParticipant(ctx context.Context, user auth.UserIdentity) error {
	if user.ActiveRole != identity.RolePesertaLomba || user.ActiveArenaID != nil {
		return apperror.ErrForbidden
	}
	_, err := u.DB.One(ctx, "RecordingParticipantRole", user.UserID)
	if errors.Is(err, apperror.ErrNotFound) {
		return apperror.ErrForbidden
	}
	return err
}

func (u *UseCase) ParticipantRecordings(ctx context.Context, user auth.UserIdentity, cursor string, limit int) ([]model.ParticipantRecording, error) {
	if (cursor != "" && !core.NumericID(cursor)) || limit < 1 || limit > 101 {
		return nil, apperror.ErrInvalid
	}
	if err := u.requireParticipant(ctx, user); err != nil {
		return nil, err
	}
	rows, err := u.DB.Many(ctx, "ParticipantRecordingList", user.UserID, null(cursor), limit)
	if err != nil {
		return nil, err
	}
	items := make([]model.ParticipantRecording, 0, len(rows))
	for _, row := range rows {
		items = append(items, participantRecording(row))
	}
	return items, nil
}

func (u *UseCase) ParticipantWatch(ctx context.Context, user auth.UserIdentity, code string) (model.ParticipantRecordingWatch, error) {
	var watch model.ParticipantRecordingWatch
	if !core.UUID(code) {
		return watch, apperror.ErrNotFound
	}
	if err := u.requireParticipant(ctx, user); err != nil {
		return watch, err
	}
	row, err := u.DB.One(ctx, "ParticipantRecordingGet", user.UserID, code)
	if err != nil {
		return watch, err
	}
	recording := participantRecording(row)
	if !time.Now().Before(recording.ExpiresAt) {
		return watch, apperror.ErrNotFound
	}
	if u.Objects == nil {
		return watch, apperror.ErrUnavailable
	}
	key := text(row, "object_key")
	download, err := u.Objects.RecordingURL(ctx, key, false, recording.ExpiresAt)
	if err != nil {
		return watch, err
	}
	watch.ParticipantRecording = recording
	watch.DownloadURL = download.URL
	if recording.PlaybackStatus == "READY" {
		if preview := text(row, "preview_key"); preview != "" {
			key = preview
		}
		playback, err := u.Objects.RecordingURL(ctx, key, true, recording.ExpiresAt)
		if err != nil {
			return watch, err
		}
		watch.StreamingURL = playback.URL
	}
	return watch, nil
}

func participantRecording(row core.Record) model.ParticipantRecording {
	key := text(row, "object_key")
	recording := model.ParticipantRecording{
		RecordingID:     text(row, "id"),
		PublicCode:      text(row, "public_code"),
		BirdName:        text(row, "bird_name"),
		EventTitle:      text(row, "event_title"),
		RoundTitle:      text(row, "round_title"),
		RoundNumber:     core.Number(row, "round_number"),
		GantanganNumber: core.Number(row, "gantangan_number"),
		ExpiresAt:       recordingExpiry(row),
		PlaybackStatus:  "READY",
	}
	if strings.HasSuffix(strings.ToLower(key), ".mkv") && text(row, "preview_ready_at") == "" {
		recording.PlaybackStatus = "PREPARING"
	}
	if model.LimitedRecording(key) {
		recording.VideoNote = model.LimitedRecordingNote
	}
	return recording
}
