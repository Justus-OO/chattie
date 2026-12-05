package middlewares

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPMetricsTracksInFlightAndRecentRequests(t *testing.T) {
	metrics := NewHTTPMetrics()
	started := make(chan struct{})
	release := make(chan struct{})
	handler := metrics.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		close(started)
		<-release
	}))

	done := make(chan struct{})
	go func() {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
		close(done)
	}()
	<-started
	inFlight := metrics.Snapshot()
	if inFlight.InFlight != 1 || inFlight.RequestsTotal != 1 || inFlight.RequestsMinute != 1 {
		t.Fatalf("active request snapshot = %+v, want one in-flight and one recent request", inFlight)
	}

	close(release)
	<-done
	if got := metrics.Snapshot().InFlight; got != 0 {
		t.Fatalf("in-flight after completion = %d, want 0", got)
	}
}
