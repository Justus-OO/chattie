package services

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGeneratePDF(t *testing.T) {
	const htmlContent = "<html><body><h1>PDF smoke test</h1></body></html>"
	const apiKey = "test-private-render-key"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("request method = %q, want POST", r.Method)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+apiKey {
			t.Errorf("authorization header = %q, want bearer test key", got)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("content type = %q, want application/json", got)
		}

		var payload pdf4devRenderRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode render payload: %v", err)
		}
		if payload.HTML != htmlContent {
			t.Errorf("rendered HTML = %q, want %q", payload.HTML, htmlContent)
		}

		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write([]byte("%PDF-1.7\nprivate endpoint smoke test"))
	}))
	defer server.Close()

	t.Setenv("PDF4DEV_RENDER_URL", server.URL+"/api/v1/render")
	t.Setenv("PDF4DEV_API_KEY", apiKey)

	pdf, err := GeneratePDF(context.Background(), htmlContent)
	if err != nil {
		t.Fatalf("GeneratePDF returned an error: %v", err)
	}
	if !strings.HasPrefix(string(pdf), "%PDF-") {
		t.Fatalf("GeneratePDF returned data without a PDF signature")
	}
}

func TestGeneratePDFRequiresPrivateServiceConfiguration(t *testing.T) {
	t.Setenv("PDF4DEV_RENDER_URL", "")
	t.Setenv("PDF4DEV_API_KEY", "")

	_, err := GeneratePDF(context.Background(), "<html></html>")
	if !errors.Is(err, ErrPDFServiceUnavailable) {
		t.Fatalf("GeneratePDF error = %v, want ErrPDFServiceUnavailable", err)
	}
}

func TestPDF4DevRenderConfigRejectsPublicEndpoint(t *testing.T) {
	t.Setenv("PDF4DEV_RENDER_URL", "https://pdf4.dev/api/v1/render")
	t.Setenv("PDF4DEV_API_KEY", "test-key")

	_, _, err := pdf4devRenderConfig()
	if !errors.Is(err, ErrPDFServiceUnavailable) {
		t.Fatalf("pdf4devRenderConfig error = %v, want ErrPDFServiceUnavailable", err)
	}
}

func TestGeneratePDFDoesNotFollowRedirectsOrExposeServiceBody(t *testing.T) {
	redirectTargetCalled := make(chan struct{}, 1)
	redirectTarget := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		redirectTargetCalled <- struct{}{}
	}))
	defer redirectTarget.Close()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", redirectTarget.URL)
		w.WriteHeader(http.StatusFound)
	}))
	defer server.Close()

	t.Setenv("PDF4DEV_RENDER_URL", server.URL+"/api/v1/render")
	t.Setenv("PDF4DEV_API_KEY", "test-key")

	_, err := GeneratePDF(context.Background(), "<html></html>")
	if err == nil || !strings.Contains(err.Error(), "HTTP 302") {
		t.Fatalf("GeneratePDF error = %v, want HTTP 302", err)
	}
	select {
	case <-redirectTargetCalled:
		t.Fatal("PDF service redirect was followed")
	default:
	}
	if strings.Contains(err.Error(), "test-key") {
		t.Fatal("PDF service error exposed the API key")
	}
}

func TestGeneratePDFRejectsNonPDFResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("not a PDF"))
	}))
	defer server.Close()

	t.Setenv("PDF4DEV_RENDER_URL", server.URL+"/api/v1/render")
	t.Setenv("PDF4DEV_API_KEY", "test-key")

	_, err := GeneratePDF(context.Background(), "<html></html>")
	if err == nil || !strings.Contains(err.Error(), "unexpected content type") {
		t.Fatalf("GeneratePDF error = %v, want unexpected content type", err)
	}
}
