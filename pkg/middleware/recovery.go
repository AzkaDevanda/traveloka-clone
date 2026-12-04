package middleware

import (
	"fmt"
	"runtime/debug"
	"traveloka-clone/pkg/logger"
	"traveloka-clone/pkg/response"

	"github.com/gin-gonic/gin"
)

// Recovery menangkap panic di handler supaya satu bug tidak mematikan
// seluruh service. Client menerima 500 standar; stack trace hanya masuk log
func Recovery() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				logger.FromContext(ctx.Request.Context()).Error().
					Interface("panic", r).
					Bytes("stack", debug.Stack()).
					Msg("panic recovered")

				response.Error(ctx, response.Internal(fmt.Errorf("panic: %v", r)))
			}
		}()
		ctx.Next()
	}
}
