package delivery

import (
	"context"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"kicau.local/edge/internal/apperror"
	"kicau.local/edge/internal/delivery/rest/response"
	"kicau.local/edge/internal/streaming/model"
)

type ProgramControl interface {
	Status() model.ProgramStatus
	Set(bool) (model.ProgramStatus, error)
	SetPrimary(context.Context, model.PrimaryCommand) (model.ProgramStatus, error)
}

type Ads interface {
	LiveAds(context.Context) (model.Playlist, error)
	EditLiveAds(context.Context, model.PlaylistEdit) (model.Playlist, error)
	UploadLiveAd(context.Context, string, io.Reader, int64) (model.Playlist, error)
}

type ProgramHandler struct {
	Program ProgramControl
	Ads     Ads
}

func (h ProgramHandler) Routes(g *gin.RouterGroup) {
	g.GET("/desktop/livestream", func(c *gin.Context) {
		if h.Program == nil {
			sendProgram(c, model.ProgramStatus{State: "OFF"}, nil)
			return
		}
		sendProgram(c, h.Program.Status(), nil)
	})
	g.POST("/desktop/livestream", func(c *gin.Context) {
		if h.Program == nil {
			sendProgram(c, nil, apperror.ErrUnavailable)
			return
		}
		var body struct {
			Enabled *bool `json:"enabled"`
		}
		if c.ShouldBindJSON(&body) != nil || body.Enabled == nil {
			sendProgram(c, nil, apperror.ErrInvalid)
			return
		}
		status, err := h.Program.Set(*body.Enabled)
		sendProgram(c, status, err)
	})
	g.POST("/desktop/livestream/primary", func(c *gin.Context) {
		if h.Program == nil {
			sendProgram(c, nil, apperror.ErrUnavailable)
			return
		}
		var body model.PrimaryCommand
		if c.ShouldBindJSON(&body) != nil {
			sendProgram(c, nil, apperror.ErrInvalid)
			return
		}
		status, err := h.Program.SetPrimary(c.Request.Context(), body)
		sendProgram(c, status, err)
	})
	g.GET("/desktop/livestream/ads", func(c *gin.Context) {
		playlist, err := h.Ads.LiveAds(c.Request.Context())
		sendProgram(c, playlist, err)
	})
	g.POST("/desktop/livestream/ads/edit", func(c *gin.Context) {
		var edit model.PlaylistEdit
		if c.ShouldBindJSON(&edit) != nil {
			sendProgram(c, nil, apperror.ErrInvalid)
			return
		}
		playlist, err := h.Ads.EditLiveAds(c.Request.Context(), edit)
		sendProgram(c, playlist, err)
	})
	g.POST("/desktop/livestream/ads/upload", func(c *gin.Context) {
		if c.ContentType() != "video/mp4" || c.Request.ContentLength <= 0 || c.Request.ContentLength > model.MaxAdSize {
			sendProgram(c, nil, apperror.ErrInvalid)
			return
		}
		playlist, err := h.Ads.UploadLiveAd(c.Request.Context(), c.Query("name"), c.Request.Body, c.Request.ContentLength)
		sendProgram(c, playlist, err)
	})
}

func sendProgram(c *gin.Context, data any, err error) {
	c.Header("Cache-Control", "no-store")
	if err != nil {
		response.WriteError(c, err)
		return
	}
	response.JSON(c, http.StatusOK, true, "Berhasil", data, nil)
}
