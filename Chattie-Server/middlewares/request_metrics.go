package middlewares

import (
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

type requestBucket struct {
	second int64
	count  uint64
}

type HTTPMetrics struct {
	startedAt time.Time
	inFlight  atomic.Int64
	total     atomic.Uint64
	mu        sync.Mutex
	recent    [60]requestBucket
}

type HTTPMetricsSnapshot struct {
	StartedAt      time.Time `json:"started_at"`
	RequestsTotal  uint64    `json:"requests_total"`
	RequestsMinute uint64    `json:"requests_last_minute"`
	InFlight       int64     `json:"in_flight"`
}

func NewHTTPMetrics() *HTTPMetrics {
	return &HTTPMetrics{startedAt: time.Now()}
}

func (m *HTTPMetrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		now := time.Now()
		m.total.Add(1)
		m.inFlight.Add(1)
		m.mu.Lock()
		index := now.Unix() % int64(len(m.recent))
		bucket := &m.recent[index]
		if bucket.second != now.Unix() {
			bucket.second = now.Unix()
			bucket.count = 0
		}
		bucket.count++
		m.mu.Unlock()

		defer m.inFlight.Add(-1)
		next.ServeHTTP(w, r)
	})
}

func (m *HTTPMetrics) Snapshot() HTTPMetricsSnapshot {
	now := time.Now().Unix()
	var requestsMinute uint64
	m.mu.Lock()
	for _, bucket := range m.recent {
		if bucket.second > now-60 && bucket.second <= now {
			requestsMinute += bucket.count
		}
	}
	m.mu.Unlock()
	return HTTPMetricsSnapshot{
		StartedAt:      m.startedAt,
		RequestsTotal:  m.total.Load(),
		RequestsMinute: requestsMinute,
		InFlight:       m.inFlight.Load(),
	}
}
