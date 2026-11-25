package logger

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewWithWriter_WritesJSONWithStandardFields(t *testing.T) {
	var buf bytes.Buffer
	l := NewWithWriter(&buf, "user-service", "debug")

	l.Info().Str("user_id", "u_1").Msg("hello")

	var m map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &m))
	assert.Equal(t, "user-service", m["service"])
	assert.Equal(t, "info", m["level"])
	assert.Equal(t, "hello", m["message"])
	assert.Equal(t, "u_1", m["user_id"])
	assert.NotEmpty(t, m["time"])
}

func TestNewWithWriter_FiltersBelowLevel(t *testing.T) {
	var buf bytes.Buffer
	l := NewWithWriter(&buf, "svc", "warn")

	l.Info().Msg("tidak boleh tercetak")
	assert.Empty(t, buf.String())

	l.Warn().Msg("harus tercetak")
	assert.Contains(t, buf.String(), "harus tercetak")
}

func TestNewWithWriter_InvalidLevelDefaultsToInfo(t *testing.T) {
	var buf bytes.Buffer
	l := NewWithWriter(&buf, "svc", "level-ngawur")

	l.Debug().Msg("debug")
	assert.Empty(t, buf.String())

	l.Info().Msg("info")
	assert.Contains(t, buf.String(), `"level":"info"`)
}

func TestContextRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	base := NewWithWriter(&buf, "svc", "info")
	reqLogger := base.With().Str("request_id", "abc-123").Logger()

	ctx := WithContext(context.Background(), reqLogger)
	FromContext(ctx).Info().Msg("dari context")

	assert.Contains(t, buf.String(), `"request_id":"abc-123"`)
}
