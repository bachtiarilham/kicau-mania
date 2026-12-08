package media

import (
	"context"
	"crypto/subtle"
	"net/http"

	"github.com/gin-gonic/gin"
	core "kicau.cloud/control/internal/core/model"
	"kicau.cloud/control/internal/delivery/middleware"
	"kicau.cloud/control/internal/delivery/rest/request"
	"kicau.cloud/control/internal/media/model"
)

type liveBusiness interface {
	OpenLive(context.Context, core.Record, string, model.LiveRequest) ([]model.LiveGrant, error)
	CloseLive(context.Context, core.Record, string, string) error
	LiveCameras(context.Context) ([]core.Record, error)
	AuthorizeLive(context.Context, string, string, string) (core.Record, error)
}

func (h *Handler) liveEngineRoutes(engine *gin.RouterGroup) {
	uc, ok := h.UC.(liveBusiness)
	if !ok {
		return
	}
	engine.POST("/livestream-sessions", func(c *gin.Context) {
		var b model.LiveRequest
		if !request.Bind(c, &b) {
			return
		}
		token, _ := middleware.Bearer(c)
		grants, err := uc.OpenLive(c.Request.Context(), identity(c), token, b)
		c.Header("Cache-Control", "no-store")
		send(c, grants, err)
	})
	engine.DELETE("/livestream-sessions/:session", func(c *gin.Context) {
		token, _ := middleware.Bearer(c)
		send(c, nil, uc.CloseLive(c.Request.Context(), identity(c), token, c.Param("session")))
	})
}

func (h *Handler) InternalLiveRoutes(r *gin.Engine) {
	uc, ok := h.UC.(liveBusiness)
	if !ok || len(h.LiveKey) < 32 {
		return
	}
	g := r.Group("/internal/livestream", func(c *gin.Context) {
		if subtle.ConstantTimeCompare([]byte(c.GetHeader("X-Livestream-Key")), []byte(h.LiveKey)) != 1 {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		c.Header("Cache-Control", "no-store")
	})
	if programs, ok := h.UC.(programBusiness); ok {
		g.GET("/programs", func(c *gin.Context) {
			rows, err := programs.LivePrograms(c.Request.Context())
			send(c, rows, err)
		})
	}
	g.GET("/cameras", func(c *gin.Context) {
		rows, err := uc.LiveCameras(c.Request.Context())
		send(c, rows, err)
	})
	g.POST("/authorize", func(c *gin.Context) {
		var b struct {
			ID       string `json:"id"`
			Action   string `json:"action"`
			Protocol string `json:"protocol"`
			User     string `json:"user"`
			Path     string `json:"path"`
			Password string `json:"password"`
		}
		if c.ShouldBindJSON(&b) != nil || b.Action != "publish" || b.Protocol != "rtmp" || b.User != "publisher" {
			c.Status(http.StatusUnauthorized)
			return
		}
		row, err := uc.AuthorizeLive(c.Request.Context(), b.Path, b.Password, b.ID)
		if err != nil {
			c.Status(http.StatusUnauthorized)
			return
		}
		response := gin.H{}
		if expiresAt := core.Text(row, "expires_at"); expiresAt != "" {
			response["expireAt"] = expiresAt
		}
		c.JSON(http.StatusOK, response)
	})
}
