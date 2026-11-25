package response

import (
	"errors"
	"fmt"
	"net/http"
)

// Kode error yang dipakai lintas service. Kode ini bagian dari KONTRAK API:
// client (dan dev) membaca field "code", jadi jangan ganti sembarangan
const (
	CodeBadRequest            = "BAD_REQUEST"
	CodeValidation            = "VALIDATION_ERROR"
	CodeUnauthorized          = "UNAUTHORIZED"
	CodeForbidden             = "FORBIDDEN"
	CodeNotFound              = "NOT_FOUND"
	CodeConflict              = "CONFLICT"
	CodeInsufficientInventory = "INSUFFICIENT_INVENTORY"
	CodeRateLimited           = "RATE_LIMITED"
	CodeInternal              = "INTERNAL_ERROR"
	CodeServiceUnavailable    = "SERVICE_UNAVAILABLE"
)

// AppError adalah error yang "tahu" bagaimana ia harus ditampilkan ke client:
// status HTTP, kode, dan pesan yang aman dibaca user
type AppError struct {
	Status  int    // HTTP status, mis. 404
	Code    string // kode mesin, mis. "NOT_FOUND"
	Message string // pesan untuk manusia, aman ditampilkan
	Details any    // info tambahan opsional (mis. daftar field yang salah)
	Err     error  // penyebab asli, hanya untuk log, TIDAK dikirim ke client
}

func (e *AppError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Err)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// Unwrap membuat errors.Is / errors.As bisa "melihat" ke penyebab aslinya
func (e *AppError) Unwarp() error { return e.Err }

// WithDetails mengembalikan SALINAN error dengan Details terisi
// Salinan, supaya error "template" (variabel global) tidak ikut berubah
func (e *AppError) WithDetails(details any) *AppError {
	cp := *e
	cp.Details = details
	return &cp
}

// NewError membuat AppError bebas.
func NewError(status int, code, message string) *AppError {
	return &AppError{Status: status, Code: code, Message: message}
}

func BadRequest(message string) *AppError {
	return NewError(http.StatusBadRequest, CodeBadRequest, message)
}

func Validation(message string, details any) *AppError {
	return &AppError{Status: http.StatusBadRequest, Code: CodeValidation, Message: message, Details: details}
}

func Unauthorized(message string) *AppError {
	return NewError(http.StatusUnauthorized, CodeUnauthorized, message)
}

func Forbidden(message string) *AppError {
	return NewError(http.StatusForbidden, CodeForbidden, message)
}

func NotFound(message string) *AppError {
	return NewError(http.StatusNotFound, CodeNotFound, message)
}

// Conflict menerima kode spesifik, mis. CodeInsufficientInventory atau "EMAIL_ALREADY_EXISTS"
func Conflict(code, message string) *AppError {
	return NewError(http.StatusConflict, code, message)
}

func ServiceUnavailable(message string) *AppError {
	return NewError(http.StatusServiceUnavailable, CodeServiceUnavailable, message)
}

// Internal membungkus error tak terduga. Pesan ke client sengaja generik;
// detail aslinya (err) hanya masuk ke log
func Internal(err error) *AppError {
	return &AppError{
		Status:  http.StatusInternalServerError,
		Code:    CodeInternal,
		Message: "terjadi kesalahan pada server",
		Err:     err,
	}
}

// As adalah jalan pintas untuk errors.As ke *AppError.
func As(err error) (*AppError, bool) {
	var appErr *AppError
	ok := errors.As(err, &appErr)
	return appErr, ok
}
