package usecase

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"kicau.cloud/control/internal/apperror"
	core "kicau.cloud/control/internal/core/model"
	"kicau.cloud/control/internal/media/model"
)

var liveID = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$")

func (u *UseCase) liveOrigin() (*url.URL, error) {
	origin, err := url.Parse(u.LiveIngestURL)
	if err != nil || origin.Scheme != "srt" || origin.Hostname() == "" || origin.Port() == "" || origin.User != nil ||
		(origin.Path != "" && origin.Path != "/") || origin.ForceQuery || origin.RawQuery != "" || origin.Fragment != "" || len(u.LiveKey) < 32 ||
		len(u.LiveSRTPassphrase) < 32 || len(u.LiveSRTPassphrase) > 79 {
		return nil, apperror.ErrUnavailable
	}
	return origin, nil
}

func (u *UseCase) liveDestination(origin url.URL, path, password string) string {
	origin.Path = ""
	latency := u.LiveSRTLatencyMS
	if latency <= 0 {
		latency = 200
	}
	origin.RawQuery = url.Values{
		"streamid":   {"publish:" + path + ":publisher:" + password},
		"passphrase": {u.LiveSRTPassphrase}, "pbkeylen": {"32"},
		"pkt_size": {"1316"}, "latency": {strconv.Itoa(latency * 1000)}, "mode": {"caller"},
	}.Encode()
	return origin.String()
}

func (u *UseCase) OpenLive(ctx context.Context, engine core.Record, token string, in model.LiveRequest) ([]model.LiveGrant, error) {
	origin, err := u.liveOrigin()
	if err != nil {
		return nil, err
	}
	if !liveID.MatchString(in.SessionID) || len(in.Channels) == 0 || len(in.Channels) > 24 || in.DurationSeconds < 60 || in.DurationSeconds > 86400 {
		return nil, apperror.ErrInvalid
	}
	channels := slices.Clone(in.Channels)
	slices.Sort(channels)
	for i, ch := range channels {
		if !liveID.MatchString(ch) || (ch == "arena-overview" || strings.HasPrefix(ch, gridPrefix) || strings.HasPrefix(ch, model.ProgramFocusPrefix) || strings.HasPrefix(ch, model.ProgramOverviewPrefix)) || (i > 0 && channels[i-1] == ch) {
			return nil, apperror.ErrInvalid
		}
	}
	engineID, arenaID, pairing := text(engine, "id"), text(engine, "arena_id"), hash(token)
	grants := make([]model.LiveGrant, 0, len(channels))
	digests := make([]string, 0, len(channels))
	paths := make([]string, 0, len(channels))
	for _, ch := range channels {
		path := "a-" + arenaID + "-e-" + engineID + "-" + ch
		mac := hmac.New(sha256.New, []byte(u.LiveKey))
		mac.Write([]byte(strings.Join([]string{"live/publisher", pairing, in.SessionID, path}, "\x00")))
		password := hex.EncodeToString(mac.Sum(nil))
		grants = append(grants, model.LiveGrant{ChannelID: ch, URL: u.liveDestination(*origin, path, password)})
		digests = append(digests, hash(password))
		paths = append(paths, path)
	}
	err = u.DB.Do(ctx, func(tx context.Context) error {
		if _, err := u.DB.One(tx, "LiveLockEngine", engineID, pairing); err != nil {
			if errors.Is(err, apperror.ErrNotFound) {
				return apperror.ErrForbidden
			}
			return err
		}
		prior, err := u.DB.Many(tx, "LiveSession", engineID, in.SessionID)
		if err != nil {
			return err
		}
		if len(prior) > 0 {
			if len(prior) != len(channels) {
				return apperror.ErrConflict
			}
			for i, row := range prior {
				if text(row, "channel_id") != channels[i] || text(row, "credential_hash") != digests[i] || !core.Flag(row, "active") {
					return apperror.ErrConflict
				}
			}
			return nil
		}
		if err := u.DB.Exec(tx, "LiveClosePrevious", engineID, in.SessionID); err != nil {
			return err
		}
		for i, ch := range channels {
			if err := u.DB.Exec(tx, "LiveInsertGrant", engineID, in.SessionID, ch, paths[i], digests[i], pairing, in.DurationSeconds); err != nil {
				return err
			}
		}
		return nil
	})
	return grants, err
}

func (u *UseCase) CloseLive(ctx context.Context, engine core.Record, token, session string) error {
	if !liveID.MatchString(session) {
		return apperror.ErrInvalid
	}
	return u.DB.Exec(ctx, "LiveCloseSession", text(engine, "id"), session, hash(token))
}

func (u *UseCase) LiveCameras(ctx context.Context) ([]core.Record, error) {
	return u.DB.Many(ctx, "LiveCatalogCameras")
}

func (u *UseCase) AuthorizeLive(ctx context.Context, path, password, publisherID string) (core.Record, error) {
	if len(path) > 110 || !digest.MatchString(password) || !core.UUID(publisherID) {
		return nil, apperror.ErrUnauthorized
	}
	return u.DB.One(ctx, "LiveAuthorizePublisher", path, hash(password), publisherID)
}
