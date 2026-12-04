package middleware

import (
	"regexp"
	"traveloka-clone/pkg/response"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// HeaderRequestID adalah nama header yang membawa request id antar service
const HeaderRequestID = "X-Request-ID"

// valudRequestID: huruf, angka, `-`, `_`, panjang 1-64
// Request id dari luar yang aneh (terlalu panjang, berisi spasi/newline)
// diganti baru
var validRequestID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

// RequestID memastikan setiap request punya X-Request-ID
// - Jika client/gateway sudah mengirim yang valid -> dipakai ulang (tracing lintas service)
// - Jika tidak ada / tidak valid -> dibuat UUID baru
// Nilainya disimpan di gin.Context, di header request (agar ikut diteruskan saat gatway mem-proxy),
// dan di header response (agar client bisa melaporkanya)
func RequestID() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		id := ctx.GetHeader(HeaderRequestID)
		if !validRequestID.MatchString(id) {
			id = uuid.NewString()
		}

		ctx.Set(response.ContextKeyRequestID, id)
		ctx.Request.Header.Set(HeaderRequestID, id)
		ctx.Header(HeaderRequestID, id)

		ctx.Next()
	}
}
