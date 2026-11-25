package response

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"traveloka-clone/pkg/logger"
)

// ContextKeyRequestID adalah key di gin.Context tempat middleware RequestID
// menyimpan request id. Error() membacanya dari sini
const ContextKeyRequestID = "request_id"

// Meta = metadata pagination
type Meta struct {
	Page  int   `json:"page"`
	Limit int   `json:"limit"`
	Total int64 `json:"total"`
}

type successBody struct {
	Data any   `json:"data"`
	Meta *Meta `json:"meta,omitempty"`
}

type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Details   any    `json:"details,omitempty"`
	RequestID string `json:"request_id,omitempty"`
}

// OK -> 200 {"data" : data}
func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, successBody{Data: data})
}

// Created -> 201 {"data" :data}
func Created(c *gin.Context, data any) {
	c.JSON(http.StatusCreated, successBody{Data: data})
}

// Paginated -> 200 {"data":data,"meta" : {...} }
func Paginated(c *gin.Context, data any, meta Meta) {
	c.JSON(http.StatusOK, successBody{Data: data, Meta: &meta})
}

// NoContent -> 204 tanpa body
func NoContent(c *gin.Context) {
	c.Status(http.StatusNoContent)
}

// Error menulis response error standar dan menghentikan handler berikutnya
// Error yang bukan *AppError dianggap bug/kegagalan tak terduga -> 500
func Error(c *gin.Context, err error) {
	appErr, ok := As(err)
	if !ok {
		appErr = Internal(err)
	}

	if appErr.Status >= http.StatusInternalServerError {
		logger.FromContext(c.Request.Context()).Error().Err(err).Str("code", appErr.Code).Msg("request failed")
	}

	c.AbortWithStatusJSON(appErr.Status, errorBody{Error: errorDetail{
		Code:      appErr.Code,
		Message:   appErr.Message,
		Details:   appErr.Details,
		RequestID: c.GetString(ContextKeyRequestID),
	}})

}
