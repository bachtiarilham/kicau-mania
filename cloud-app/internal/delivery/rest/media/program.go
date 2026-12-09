package media

import (
	"context"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"kicau.cloud/control/internal/apperror"
	core "kicau.cloud/control/internal/core/model"
	"kicau.cloud/control/internal/delivery/middleware"
	"kicau.cloud/control/internal/delivery/rest/request"
	"kicau.cloud/control/internal/media/model"
)

type programBusiness interface {
	SetProgram(context.Context, core.Record, string, model.ProgramRequest) (model.ProgramGrant, error)
	RequestProgramFocus(context.Context, string, string, string) error
	LivePrograms(context.Context) ([]core.Record, error)
	LiveAds(context.Context, core.Record) (model.Playlist, error)
	UploadLiveAd(context.Context, core.Record, string, string, io.Reader) (model.Playlist, error)
	EditLiveAds(context.Context, core.Record, string, model.PlaylistEdit) (model.Playlist, error)
	PublicLiveAd(context.Context, string, string) (string, error)
}

func (h *Handler) programRoutes(engine *gin.RouterGroup) {
	uc, ok := h.UC.(programBusiness)
	if !ok {
		return
	}
	engine.PUT("/livestream-programs/current", func(c *gin.Context) {
		var input model.ProgramRequest
		if !request.Bind(c, &input) {
			return
		}
		token, _ := middleware.Bearer(c)
		grant, err := uc.SetProgram(c.Request.Context(), identity(c), token, input)
		c.Header("Cache-Control", "no-store")
		send(c, grant, err)
	})
	engine.GET("/livestream-programs/current/ad-playlist", func(c *gin.Context) {
		playlist, err := uc.LiveAds(c.Request.Context(), identity(c))
		send(c, playlist, err)
	})
	engine.PUT("/livestream-programs/current/ad-playlist", func(c *gin.Context) {
		var input model.PlaylistEdit
		if !request.Bind(c, &input) {
			return
		}
		token, _ := middleware.Bearer(c)
		playlist, err := uc.EditLiveAds(c.Request.Context(), identity(c), token, input)
		send(c, playlist, err)
	})
	uploads := make(chan struct{}, 2)
	engine.POST("/livestream-programs/current/ads", func(c *gin.Context) {
		if c.ContentType() != "video/mp4" || c.Request.ContentLength > model.MaxAdSize {
			send(c, nil, apperror.ErrInvalid)
			return
		}
		token, _ := middleware.Bearer(c)
		select {
		case uploads <- struct{}{}:
			defer func() { <-uploads }()
		default:
			send(c, nil, apperror.ErrUnavailable)
			return
		}
		playlist, err := uc.UploadLiveAd(c.Request.Context(), identity(c), token, c.Query("name"), c.Request.Body)
		send(c, playlist, err)
	})
}

func (h *Handler) publicProgramRoutes(r *gin.Engine) {
	if uc, ok := h.UC.(programBusiness); ok {
		r.PUT(model.LivestreamProgramsPath+"/:arena/focus/:run/:slot", func(c *gin.Context) {
			c.Header("Cache-Control", "no-store")
			if err := uc.RequestProgramFocus(c.Request.Context(), c.Param("arena"), c.Param("run"), c.Param("slot")); err != nil {
				send(c, nil, err)
				return
			}
			c.Status(http.StatusNoContent)
		})
		r.GET(model.LivestreamProgramsPath+"/:arena/ads/:id", func(c *gin.Context) {
			c.Header("Cache-Control", "no-store")
			url, err := uc.PublicLiveAd(c.Request.Context(), c.Param("arena"), c.Param("id"))
			if err != nil {
				send(c, nil, err)
				return
			}
			c.Redirect(http.StatusTemporaryRedirect, url)
		})
	}
}
