package middleware

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"traveloka-clone/pkg/logger"
	"traveloka-clone/pkg/response"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// newRouter merangkai middleware dengan urutan yang sama seperti di service asli.
func newRouter(buf *bytes.Buffer) *gin.Engine {
	r := gin.New()
	r.Use(RequestID(), Logger(logger.NewWithWriter(buf, "test-svc", "debug")), Recovery())
	return r
}

func TestRequestID_GeneratedWhenMissing(t *testing.T) {
	var buf bytes.Buffer
	r := newRouter(&buf)
	var seen string
	r.GET("/ping", func(c *gin.Context) {
		seen = c.GetString(response.ContextKeyRequestID)
		c.Status(http.StatusOK)
	})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/ping", nil))

	got := w.Header().Get(HeaderRequestID)
	assert.Len(t, got, 36) // panjang UUID
	assert.Equal(t, got, seen)
}

func TestRequestID_ReusedWhenValid(t *testing.T) {
	var buf bytes.Buffer
	r := newRouter(&buf)
	r.GET("/ping", func(c *gin.Context) { c.Status(http.StatusOK) })

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set(HeaderRequestID, "abc-123")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, "abc-123", w.Header().Get(HeaderRequestID))
}

func TestRequestID_ReplacedWhenInvalid(t *testing.T) {
	var buf bytes.Buffer
	r := newRouter(&buf)
	r.GET("/ping", func(c *gin.Context) { c.Status(http.StatusOK) })

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set(HeaderRequestID, strings.Repeat("x", 200))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Len(t, w.Header().Get(HeaderRequestID), 36)
}

func TestLogger_WritesAccessLogWithRequestID(t *testing.T) {
	var buf bytes.Buffer
	r := newRouter(&buf)
	r.GET("/users/:id", func(c *gin.Context) { c.Status(http.StatusNotFound) })

	req := httptest.NewRequest(http.MethodGet, "/users/42", nil)
	req.Header.Set(HeaderRequestID, "req-1")
	r.ServeHTTP(httptest.NewRecorder(), req)

	out := buf.String()
	assert.Contains(t, out, `"request_id":"req-1"`)
	assert.Contains(t, out, `"route":"/users/:id"`)
	assert.Contains(t, out, `"status":404`)
	assert.Contains(t, out, `"level":"warn"`)
}

func TestLogger_SkipsHealthz(t *testing.T) {
	var buf bytes.Buffer
	r := newRouter(&buf)
	r.GET("/healthz", func(c *gin.Context) { c.Status(http.StatusOK) })

	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/healthz", nil))

	assert.Empty(t, buf.String())
}

func TestRecovery_ReturnsStandard500(t *testing.T) {
	var buf bytes.Buffer
	r := newRouter(&buf)
	r.GET("/boom", func(c *gin.Context) { panic("nil map") })

	w := httptest.NewRecorder()
	require.NotPanics(t, func() {
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/boom", nil))
	})

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Contains(t, w.Body.String(), `"code":"INTERNAL_ERROR"`)
	assert.NotContains(t, w.Body.String(), "nil map")
	assert.Contains(t, buf.String(), "panic recovered")
}
