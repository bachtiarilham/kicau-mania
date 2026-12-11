package media

import (
	"context"
	"strconv"

	"github.com/gin-gonic/gin"
	"kicau.cloud/control/internal/apperror"
	authModel "kicau.cloud/control/internal/auth/model"
	core "kicau.cloud/control/internal/core/model"
	"kicau.cloud/control/internal/delivery/middleware"
	"kicau.cloud/control/internal/delivery/rest/request"
	"kicau.cloud/control/internal/delivery/rest/response"
	"kicau.cloud/control/internal/media/model"
)

type Business interface {
	Pair(context.Context, string, string, string) (core.Record, error)
	Revoke(context.Context, string, string) error
	RevokeToken(context.Context, string) error
	Authenticate(context.Context, string) (core.Record, error)
	Ingest(context.Context, string, model.Ingestion) (core.Record, error)
	Create(context.Context, core.Record, model.Upload) (core.Record, error)
	Status(context.Context, core.Record, string) (core.Record, error)
	Sign(context.Context, core.Record, string, model.SignPart) (model.Signed, error)
	Complete(context.Context, core.Record, string) (core.Record, error)
	Read(context.Context, string, string) (core.Record, error)
	List(context.Context, string, string, string, string, string, string, int) ([]core.Record, error)
	Download(context.Context, string, string) (model.SignedRecording, error)
	DeliverWhatsApp(context.Context, string, string, string) (*model.WhatsAppDeliveryResult, error)
	BroadcastRoundWhatsApp(context.Context, string, string, string, string) ([]model.WhatsAppDeliveryResult, error)
	ParticipantRecordings(context.Context, authModel.UserIdentity, string, int) ([]model.ParticipantRecording, error)
	ParticipantWatch(context.Context, authModel.UserIdentity, string) (model.ParticipantRecordingWatch, error)
}
type Handler struct {
	UC      Business
	LiveKey string
	focus   focusSignals
}

func send(c *gin.Context, v any, e error) {
	if e != nil {
		response.WriteError(c, e)
		return
	}
	response.Success(c, "Berhasil", v)
}
func (h *Handler) Routes(users, engine *gin.RouterGroup) {
	users.POST("/media/engine-pairings/:engine_id", func(c *gin.Context) {
		var b struct {
			Arena string `json:"arena_id"`
		}
		if !request.Bind(c, &b) {
			return
		}
		r, e := h.UC.Pair(c.Request.Context(), request.Actor(c), c.Param("engine_id"), b.Arena)
		send(c, r, e)
	})
	users.DELETE("/media/engine-pairings/:engine_id", func(c *gin.Context) {
		send(c, nil, h.UC.Revoke(c.Request.Context(), request.Actor(c), c.Param("engine_id")))
	})
	users.POST("/media/recording-ingestions", func(c *gin.Context) {
		var b model.Ingestion
		if !request.Bind(c, &b) {
			return
		}
		r, e := h.UC.Ingest(c.Request.Context(), request.Actor(c), b)
		send(c, r, e)
	})
	users.GET("/media/recordings", func(c *gin.Context) {
		n, e := strconv.Atoi(c.DefaultQuery("limit", "25"))
		if e != nil || n < 1 || n > 100 {
			response.WriteError(c, apperror.ErrInvalid)
			return
		}
		rows, e := h.UC.List(c.Request.Context(), request.Actor(c), c.Query("arena_id"), c.Query("round_id"), c.Query("session_id"), c.Query("channel_id"), c.Query("cursor"), n+1)
		if e != nil {
			send(c, nil, e)
			return
		}
		more := len(rows) > n
		next := ""
		if more {
			rows = rows[:n]
			next = core.Text(rows[len(rows)-1], "id")
		}
		send(c, gin.H{"items": rows, "has_more": more, "next_cursor": next}, nil)
	})
	users.GET("/media/recordings/:id", func(c *gin.Context) {
		r, e := h.UC.Read(c.Request.Context(), request.Actor(c), c.Param("id"))
		send(c, r, e)
	})
	users.GET("/media/recordings/:id/download", func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		signed, err := h.UC.Download(c.Request.Context(), request.Actor(c), c.Param("id"))
		send(c, signed, err)
	})
	users.POST("/media/recordings/:id/deliveries/whatsapp", func(c *gin.Context) {
		baseURL := getBaseURL(c)
		r, e := h.UC.DeliverWhatsApp(c.Request.Context(), request.Actor(c), c.Param("id"), baseURL)
		send(c, r, e)
	})
	users.POST("/arenas/:arena/rounds/:id/deliveries/whatsapp", func(c *gin.Context) {
		baseURL := getBaseURL(c)
		r, e := h.UC.BroadcastRoundWhatsApp(c.Request.Context(), request.Actor(c), c.Param("arena"), c.Param("id"), baseURL)
		send(c, r, e)
	})
	users.GET("/media/my-recordings", func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		n, err := strconv.Atoi(c.DefaultQuery("limit", "25"))
		if err != nil || n < 1 || n > 100 {
			send(c, nil, apperror.ErrInvalid)
			return
		}
		user, _ := middleware.User(c.Request.Context())
		rows, err := h.UC.ParticipantRecordings(c.Request.Context(), user, c.Query("cursor"), n+1)
		send(c, response.Paginate(rows, n, func(row model.ParticipantRecording) string { return row.RecordingID }), err)
	})
	users.GET("/media/shared-recordings/:id", func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		user, _ := middleware.User(c.Request.Context())
		watch, err := h.UC.ParticipantWatch(c.Request.Context(), user, c.Param("id"))
		send(c, watch, err)
	})
	engine.DELETE("/engine-pairing", func(c *gin.Context) {
		token, ok := middleware.Bearer(c)
		if !ok {
			response.WriteError(c, apperror.ErrUnauthorized)
			return
		}
		send(c, nil, h.UC.RevokeToken(c.Request.Context(), token))
	})
	engine.Use(func(c *gin.Context) {
		token, ok := middleware.Bearer(c)
		if !ok {
			c.Abort()
			response.WriteError(c, apperror.ErrUnauthorized)
			return
		}
		r, e := h.UC.Authenticate(c.Request.Context(), token)
		if e != nil {
			c.Abort()
			response.WriteError(c, e)
			return
		}
		c.Set("media_engine", r)
		c.Next()
	})
	h.liveEngineRoutes(engine)
	h.programRoutes(engine)
	h.engineAudioRoutes(engine)
	createUpload := func(c *gin.Context) {
		var b model.Upload
		if !request.Bind(c, &b) {
			return
		}
		r, e := h.UC.Create(c.Request.Context(), identity(c), b)
		send(c, r, e)
	}
	engine.POST("/recording-uploads", createUpload)
	engine.GET("/recording-uploads/:id", func(c *gin.Context) {
		r, e := h.UC.Status(c.Request.Context(), identity(c), c.Param("id"))
		send(c, r, e)
	})
	engine.POST("/recording-uploads/:id/parts", func(c *gin.Context) {
		var b model.SignPart
		if !request.Bind(c, &b) {
			return
		}
		r, e := h.UC.Sign(c.Request.Context(), identity(c), c.Param("id"), b)
		send(c, r, e)
	})
	engine.PUT("/recording-uploads/:id/completion", func(c *gin.Context) {
		r, e := h.UC.Complete(c.Request.Context(), identity(c), c.Param("id"))
		send(c, r, e)
	})
}

func (h *Handler) PublicRoutes(r *gin.Engine) {
	h.publicProgramRoutes(r)
	h.publicAudioRoutes(r)
}

func getBaseURL(c *gin.Context) string {
	scheme := "http"
	if c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	host := c.Request.Host
	if host == "" {
		host = "localhost:8091"
	}
	return scheme + "://" + host
}

func identity(c *gin.Context) core.Record { v, _ := c.Get("media_engine"); return v.(core.Record) }
