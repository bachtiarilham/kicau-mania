package media

import (
	"context"
	"strconv"

	"github.com/gin-gonic/gin"
	"kicau.cloud/control/internal/apperror"
	core "kicau.cloud/control/internal/core/model"
	"kicau.cloud/control/internal/delivery/middleware"
	"kicau.cloud/control/internal/delivery/rest/request"
	"kicau.cloud/control/internal/media/model"
)

type audioMetricsBusiness interface {
	SaveAudioMetrics(context.Context, core.Record, string, model.AudioMetricBatch) error
	ReadAudioMetrics(context.Context, string, string, int64, int64) (model.AudioMetricHistory, error)
}

func (h *Handler) engineAudioRoutes(engine *gin.RouterGroup) {
	uc, ok := h.UC.(audioMetricsBusiness)
	if !ok {
		return
	}
	engine.POST("/livestream-programs/current"+model.AudioMetricsSuffix, func(c *gin.Context) {
		var batch model.AudioMetricBatch
		if !request.Bind(c, &batch) {
			return
		}
		token, _ := middleware.Bearer(c)
		send(c, nil, uc.SaveAudioMetrics(c.Request.Context(), identity(c), token, batch))
	})
}

func (h *Handler) publicAudioRoutes(r *gin.Engine) {
	uc, ok := h.UC.(audioMetricsBusiness)
	if !ok {
		return
	}
	r.GET(model.LivestreamProgramsPath+"/:arena"+model.AudioMetricsSuffix, func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		from, fromErr := strconv.ParseInt(c.Query("from_ms"), 10, 64)
		to, toErr := strconv.ParseInt(c.Query("to_ms"), 10, 64)
		if fromErr != nil || toErr != nil {
			send(c, nil, apperror.ErrInvalid)
			return
		}
		data, err := uc.ReadAudioMetrics(c.Request.Context(), c.Param("arena"), c.Query("run_id"), from, to)
		send(c, data, err)
	})
}
