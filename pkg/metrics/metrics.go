// Package metrics menyediakan metrik Prometheus standar (RED) untuk semua API
package metrics

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics memegang registry milik satu service beserta metrik HTTP-nya
type Metrics struct {
	// Registry dipakai service untuk mendaftarkan metrik bisnis tambahan,
	// mis. inventory_hold_conflicts_total
	Registry *prometheus.Registry

	request  *prometheus.CounterVec
	duration *prometheus.HistogramVec
	inFlight prometheus.Gauge
}

// New membuat registry baru + metrik HTTP dengan label tetap service=<service>
func New(service string) *Metrics {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)

	constLabels := prometheus.Labels{"service": service}

	m := &Metrics{
		Registry: reg,
		request: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name:        "http_requests_total",
			Help:        "Jumlah HTTP request",
			ConstLabels: constLabels,
		}, []string{"method", "route", "status"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:        "http_request_duration_seconds",
			Help:        "Durasi HTTP request dalam detik",
			ConstLabels: constLabels,
			Buckets:     []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5},
		}, []string{"method", "route"}),
		inFlight: prometheus.NewGauge(prometheus.GaugeOpts{
			Name:        "http_requests_in_flight",
			Help:        "Jumlah request yang sedang diproses",
			ConstLabels: constLabels,
		}),
	}

	reg.MustRegister(m.request, m.duration, m.inFlight)
	return m

}

func (m *Metrics) Middleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		start := time.Now()
		m.inFlight.Inc()
		defer m.inFlight.Dec()

		ctx.Next()

		// PENTING: pakai route template (/users/:id), BUKAN URL asli (/users/42).
		// Kalau URL asli, setiap id baru = time series baru -> memori Prometheus meledak
		route := ctx.FullPath()
		if route == "" {
			route = "unmatched" // 404 dari path acak juga digabung jadi satu label
		}

		m.request.WithLabelValues(ctx.Request.Method, route, strconv.Itoa(ctx.Writer.Status())).Inc()
		m.duration.WithLabelValues(ctx.Request.Method, route).Observe(time.Since(start).Seconds())
	}
}

// Handler mengembalikan handler untuk endpoint GET /metrics
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.Registry, promhttp.HandlerOpts{})
}
