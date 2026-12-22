package httpserver

import (
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"net/http"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

const prometheusContentType = "text/plain; version=0.0.4; charset=utf-8"

type requestMetricKey struct {
	method string
	route  string
	status int
}

// metricsRegistry holds lightweight process-local Prometheus metrics without
// adding a client dependency (D88).
type metricsRegistry struct {
	mu       sync.Mutex
	started  time.Time
	requests map[requestMetricKey]uint64
	inFlight atomic.Int64
}

func newMetricsRegistry() *metricsRegistry {
	return &metricsRegistry{
		started:  time.Now(),
		requests: make(map[requestMetricKey]uint64),
	}
}

func (m *metricsRegistry) observe(method, route string, status int) {
	key := requestMetricKey{method: method, route: route, status: status}
	m.mu.Lock()
	m.requests[key]++
	m.mu.Unlock()
}

func (m *metricsRegistry) render() string {
	var b strings.Builder

	m.mu.Lock()
	keys := make([]requestMetricKey, 0, len(m.requests))
	for key := range m.requests {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].route != keys[j].route {
			return keys[i].route < keys[j].route
		}
		if keys[i].method != keys[j].method {
			return keys[i].method < keys[j].method
		}
		return keys[i].status < keys[j].status
	})
	requestLines := make([]string, 0, len(keys))
	for _, key := range keys {
		requestLines = append(requestLines, fmt.Sprintf(
			"pizzaiolo_http_requests_total{method=%q,route=%q,status=%q} %d",
			key.method,
			key.route,
			strconv.Itoa(key.status),
			m.requests[key],
		))
	}
	m.mu.Unlock()

	b.WriteString("# HELP pizzaiolo_http_requests_total Total HTTP requests served, partitioned by method, route and status.\n")
	b.WriteString("# TYPE pizzaiolo_http_requests_total counter\n")
	for _, line := range requestLines {
		b.WriteString(line)
		b.WriteByte('\n')
	}

	b.WriteString("# HELP pizzaiolo_http_requests_in_flight Current in-flight HTTP requests.\n")
	b.WriteString("# TYPE pizzaiolo_http_requests_in_flight gauge\n")
	fmt.Fprintf(&b, "pizzaiolo_http_requests_in_flight %d\n", m.inFlight.Load())

	b.WriteString("# HELP pizzaiolo_process_start_time_seconds Start time of the process since unix epoch in seconds.\n")
	b.WriteString("# TYPE pizzaiolo_process_start_time_seconds gauge\n")
	fmt.Fprintf(&b, "pizzaiolo_process_start_time_seconds %.3f\n", float64(m.started.UnixNano())/1e9)

	b.WriteString("# HELP pizzaiolo_go_goroutines Number of goroutines that currently exist.\n")
	b.WriteString("# TYPE pizzaiolo_go_goroutines gauge\n")
	fmt.Fprintf(&b, "pizzaiolo_go_goroutines %d\n", runtime.NumGoroutine())

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	b.WriteString("# HELP pizzaiolo_go_mem_heap_alloc_bytes Bytes of allocated heap objects.\n")
	b.WriteString("# TYPE pizzaiolo_go_mem_heap_alloc_bytes gauge\n")
	fmt.Fprintf(&b, "pizzaiolo_go_mem_heap_alloc_bytes %d\n", mem.HeapAlloc)
	b.WriteString("# HELP pizzaiolo_go_mem_heap_sys_bytes Total bytes of heap memory obtained from the OS.\n")
	b.WriteString("# TYPE pizzaiolo_go_mem_heap_sys_bytes gauge\n")
	fmt.Fprintf(&b, "pizzaiolo_go_mem_heap_sys_bytes %d\n", mem.HeapSys)

	return b.String()
}

// metricsMiddleware records request counts and in-flight gauge values.
func (s *Server) metricsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		s.metrics.inFlight.Add(1)
		defer s.metrics.inFlight.Add(-1)
		c.Next()
		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		s.metrics.observe(c.Request.Method, route, c.Writer.Status())
	}
}

func (s *Server) registerMetricsRoute() {
	s.engine.GET("/metrics", s.handleMetrics)
}

func (s *Server) handleMetrics(c *gin.Context) {
	if !s.metricsAuthorized(c.Request) {
		c.Header("WWW-Authenticate", `Bearer realm="metrics"`)
		response.Error(c, http.StatusUnauthorized, response.CodeUnauthenticated, "unauthorized")
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, prometheusContentType, []byte(s.metrics.render()))
}

func (s *Server) metricsAuthorized(r *http.Request) bool {
	token := s.cfg.MetricsToken
	if token == "" {
		return true
	}
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	scheme, value, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return false
	}
	expected := sha256.Sum256([]byte(token))
	provided := sha256.Sum256([]byte(strings.TrimSpace(value)))
	return subtle.ConstantTimeCompare(expected[:], provided[:]) == 1
}
