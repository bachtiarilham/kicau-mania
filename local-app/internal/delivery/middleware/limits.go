package middleware

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"kicau.local/edge/internal/streaming/model"
)

func RequestLimits() gin.HandlerFunc {
	return func(c *gin.Context) {
		limit := int64(2 * 1024 * 1024)
		if c.Request.Method == http.MethodPost && c.Request.URL.Path == "/api/v1/desktop/livestream/ads/upload" {
			limit = model.MaxAdSize
			controller := http.NewResponseController(c.Writer)
			_ = controller.SetReadDeadline(time.Now().Add(4 * time.Minute))
			_ = controller.SetWriteDeadline(time.Now().Add(4*time.Minute + 5*time.Second))
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		c.Next()
	}
}
