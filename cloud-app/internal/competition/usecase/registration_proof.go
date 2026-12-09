package usecase

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"time"

	"kicau.cloud/control/internal/apperror"
)

func (u *CompetitionUsecase) UploadProof(ctx context.Context, arenaID, id string, data []byte, mime string) error {
	if u.proofs == nil {
		return apperror.ErrUnavailable
	}
	var previous *string
	var uploaded string
	err := u.tx.Do(ctx, func(txCtx context.Context) error {
		reg, err := u.regs.Lock(txCtx, arenaID, id)
		if err != nil {
			return err
		}
		if !paymentOpen(reg.Status) {
			return apperror.ErrConflict
		}
		previous = reg.PaymentProofURL
		key := "registration-proofs/" + arenaID + "/" + id + "/" + rand.Text()
		uploaded, err = u.proofs.PutProof(txCtx, key, data, mime)
		if err != nil {
			return err
		}
		return u.regs.SetProofURL(txCtx, arenaID, id, uploaded)
	})
	if uploaded == "" {
		return err
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err != nil {
		current, readErr := u.regs.ProofURL(cleanupCtx, arenaID, id)
		switch {
		case errors.Is(readErr, apperror.ErrNotFound), readErr == nil && (current == nil || *current != uploaded):
			u.deleteProof(cleanupCtx, uploaded)
		case readErr != nil:
			slog.Warn("payment proof cleanup could not verify database reference", "url", uploaded, "error", readErr)
		}
	} else if previous != nil {
		u.deleteProof(cleanupCtx, *previous)
	}
	return err
}

func (u *CompetitionUsecase) deleteProof(ctx context.Context, url string) {
	if err := u.proofs.DeleteProof(ctx, url); err != nil {
		slog.Warn("payment proof cleanup failed", "url", url, "error", err)
	}
}

func (u *CompetitionUsecase) ReadProof(ctx context.Context, arenaID, id string) ([]byte, string, error) {
	if u.proofs == nil {
		return nil, "", apperror.ErrUnavailable
	}
	var data []byte
	var mime string
	err := u.tx.Do(ctx, func(txCtx context.Context) error {
		reg, err := u.regs.Lock(txCtx, arenaID, id)
		if err != nil {
			return err
		}
		if reg.PaymentProofURL == nil {
			return apperror.ErrNotFound
		}
		data, mime, err = u.proofs.GetProof(txCtx, *reg.PaymentProofURL)
		return err
	})
	return data, mime, err
}
