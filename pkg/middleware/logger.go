package middleware

import (
	"net/http"
	"time"
	"traveloka-clone/pkg/logger"
	"traveloka-clone/pkg/response"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"
)

// skipAccessLog: endpoint yang dipanggil sangat sering oleh mesin
// (Docker, healthcheck, Prometheus) - tidak perlu dicatat, hanya bikin log penuh.
var skipAccessLog = map[string]bool{
	"/healthz": true,
	"/readyz":  true,
	"/metrics": true,
}

// Logger melakukan dua hal:
// 1. Membuat Logger khusus request ini (sudah berisi request_id) dan menimpan di context
// -> layer mana pun bisa logger.FromContext(ctx)
// 2. Setelah handler selesai, mencetak SATU baris access log.
//
// Harus dipasang SETELAH RequestID()
func Logger(base zerolog.Logger) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		start := time.Now()

		reqLogger := base.With().Str("request_id", ctx.GetString(response.ContextKeyRequestID)).Logger()

		ctx.Request = ctx.Request.WithContext(logger.WithContext(ctx.Request.Context(), reqLogger))

		ctx.Next()

		if skipAccessLog[ctx.Request.URL.Path] {
			return
		}

		status := ctx.Writer.Status()
		var event *zerolog.Event
		switch {
		case status >= http.StatusInternalServerError:
			event = reqLogger.Error()
		case status >= http.StatusBadRequest:
			event = reqLogger.Warn()
		default:
			event = reqLogger.Info()
		}

		event.
			Str("method", ctx.Request.Method).
			Str("path", ctx.Request.URL.Path).
			Str("route", ctx.FullPath()).
			Int("status", status).
			Int64("latency_ms", int64(time.Since(start).Microseconds())).
			Str("client_ip", ctx.ClientIP()).
			Str("user_id", ctx.GetHeader("X-User-ID")).
			Msg("http request")
	}
}
