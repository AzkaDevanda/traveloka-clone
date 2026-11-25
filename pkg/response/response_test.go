package response

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// newTestContext membuat gin.Context palsu + perekam response.
func newTestContext() (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	return c, w
}

func TestOK(t *testing.T) {
	c, w := newTestContext()

	OK(c, gin.H{"name": "Budi"})

	assert.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"data":{"name":"Budi"}}`, w.Body.String())
}

func TestPaginated(t *testing.T) {
	c, w := newTestContext()

	Paginated(c, []int{1, 2}, Meta{Page: 1, Limit: 20, Total: 2})

	assert.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"data":[1,2],"meta":{"page":1,"limit":20,"total":2}}`, w.Body.String())
}

func TestError_AppError(t *testing.T) {
	c, w := newTestContext()
	c.Set(ContextKeyRequestID, "req-123")

	Error(c, Conflict(CodeInsufficientInventory, "Kursi tidak tersedia"))

	assert.Equal(t, http.StatusConflict, w.Code)
	assert.JSONEq(t,
		`{"error":{"code":"INSUFFICIENT_INVENTORY","message":"Kursi tidak tersedia","request_id":"req-123"}}`,
		w.Body.String())
	assert.True(t, c.IsAborted())
}

func TestError_WrappedAppError(t *testing.T) {
	c, w := newTestContext()
	err := fmt.Errorf("get booking: %w", NotFound("booking tidak ditemukan"))

	Error(c, err)

	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Contains(t, w.Body.String(), `"code":"NOT_FOUND"`)
}

func TestError_UnknownErrorIsHidden(t *testing.T) {
	c, w := newTestContext()

	Error(c, errors.New("pq: password authentication failed"))

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Contains(t, w.Body.String(), `"code":"INTERNAL_ERROR"`)
	assert.NotContains(t, w.Body.String(), "pq:")
}

func TestWithDetails_DoesNotMutateOriginal(t *testing.T) {
	base := Validation("input tidak valid", nil)

	withDetails := base.WithDetails(map[string]string{"email": "format salah"})

	assert.Nil(t, base.Details)
	assert.NotNil(t, withDetails.Details)
}
