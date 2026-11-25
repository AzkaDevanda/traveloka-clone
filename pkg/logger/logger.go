package logger

import (
	"context"
	"io"
	"os"
	"strings"
	"time"

	"github.com/rs/zerolog"
)

// New membuat logger JSON yang menulis ke stdout
// service = nama service (muncul di setiap baris log sebagai field "service")
// level = "debug" | "info" | "warn" | "error"; nilai lain dianggap "info"
func New(service, level string) zerolog.Logger {
	return NewWithWriter(os.Stdout, service, level)
}

// NewWithWriter sama dengan New, tapi tujuan tulisnya bisa diganti.
// Dipakai di unit test (menulis ke bytes.Buffer)
func NewWithWriter(w io.Writer, service, level string) zerolog.Logger {
	zerolog.TimeFieldFormat = time.RFC3339
	zerolog.TimestampFunc = func() time.Time { return time.Now().UTC() }

	lvl, err := zerolog.ParseLevel(strings.ToLower(level))
	if err != nil || lvl == zerolog.NoLevel {
		lvl = zerolog.InfoLevel
	}

	l := zerolog.New(w).
		Level(lvl).With().Timestamp().Str("service", service).Logger()

	// Logger cadangan: dipakai FromContext jika context belum berisi logger.
	zerolog.DefaultContextLogger = &l
	return l
}

// WithContext menyimpan logger ke dalam context
func WithContext(ctx context.Context, l zerolog.Logger) context.Context {
	return l.WithContext(ctx)
}

// FromContext mengambil logger dari context
// Jika tidak ada, dikembalikan logger cadangan (atau logger nonaktif)
func FromContext(ctx context.Context) *zerolog.Logger {
	return zerolog.Ctx(ctx)
}
