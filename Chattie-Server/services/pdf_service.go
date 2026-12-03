package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

var ErrPDFServiceUnavailable = errors.New("PDF generation service unavailable")

const (
	pdf4devRequestTimeout = 18 * time.Second
	maxPDFHTMLBytes       = 10 << 20
	maxPDFOutputBytes     = 50 << 20
)

var pdf4devHTTPClient = &http.Client{
	Timeout: pdf4devRequestTimeout,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

type pdf4devRenderRequest struct {
	HTML string `json:"html"`
}

// GeneratePDF renders the supplied report HTML through a configured private PDF4.dev-compatible endpoint.
func GeneratePDF(ctx context.Context, htmlContent string) ([]byte, error) {
	if ctx == nil {
		return nil, fmt.Errorf("PDF generation requires a context")
	}
	if strings.TrimSpace(htmlContent) == "" {
		return nil, fmt.Errorf("PDF template output is empty")
	}
	if len(htmlContent) > maxPDFHTMLBytes {
		return nil, fmt.Errorf("PDF template output exceeds 10 MB")
	}

	endpoint, apiKey, err := pdf4devRenderConfig()
	if err != nil {
		return nil, err
	}

	startedAt := time.Now()
	payload, err := json.Marshal(pdf4devRenderRequest{HTML: htmlContent})
	if err != nil {
		return nil, fmt.Errorf("encode PDF render request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("create PDF render request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/pdf")

	log.Printf("[PDF] remote render started html_bytes=%d", len(htmlContent))
	resp, err := pdf4devHTTPClient.Do(req)
	if err != nil {
		log.Printf("[PDF] remote render request failed elapsed=%s error=%v", time.Since(startedAt), err)
		return nil, fmt.Errorf("PDF render request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		log.Printf("[PDF] remote render rejected status=%d elapsed=%s", resp.StatusCode, time.Since(startedAt))
		return nil, fmt.Errorf("PDF render service returned HTTP %d", resp.StatusCode)
	}

	contentType, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || contentType != "application/pdf" {
		log.Printf("[PDF] remote render returned unexpected content type=%q elapsed=%s", resp.Header.Get("Content-Type"), time.Since(startedAt))
		return nil, fmt.Errorf("PDF render service returned an unexpected content type")
	}

	pdfBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxPDFOutputBytes+1))
	if err != nil {
		log.Printf("[PDF] reading rendered document failed elapsed=%s error=%v", time.Since(startedAt), err)
		return nil, fmt.Errorf("read rendered PDF: %w", err)
	}
	if len(pdfBytes) > maxPDFOutputBytes {
		return nil, fmt.Errorf("rendered PDF exceeds 50 MB")
	}
	if !bytes.HasPrefix(pdfBytes, []byte("%PDF-")) {
		return nil, fmt.Errorf("PDF render service returned an invalid PDF document")
	}

	log.Printf("[PDF] remote render completed elapsed=%s pdf_bytes=%d", time.Since(startedAt), len(pdfBytes))
	return pdfBytes, nil
}

func pdf4devRenderConfig() (string, string, error) {
	endpoint := strings.TrimSpace(os.Getenv("PDF4DEV_RENDER_URL"))
	apiKey := strings.TrimSpace(os.Getenv("PDF4DEV_API_KEY"))
	if endpoint == "" || apiKey == "" {
		return "", "", fmt.Errorf("%w: configure PDF4DEV_RENDER_URL and PDF4DEV_API_KEY", ErrPDFServiceUnavailable)
	}

	parsed, err := url.ParseRequestURI(endpoint)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", "", fmt.Errorf("%w: PDF4DEV_RENDER_URL must be an absolute render endpoint URL", ErrPDFServiceUnavailable)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", "", fmt.Errorf("%w: PDF4DEV_RENDER_URL must use HTTP or HTTPS", ErrPDFServiceUnavailable)
	}

	host := strings.TrimSuffix(strings.ToLower(parsed.Hostname()), ".")
	if host == "pdf4.dev" || strings.HasSuffix(host, ".pdf4.dev") {
		return "", "", fmt.Errorf("%w: the public PDF4.dev endpoint cannot be used for private report data", ErrPDFServiceUnavailable)
	}
	if !strings.HasSuffix(strings.TrimRight(parsed.Path, "/"), "/api/v1/render") {
		return "", "", fmt.Errorf("%w: PDF4DEV_RENDER_URL must end in /api/v1/render", ErrPDFServiceUnavailable)
	}

	return endpoint, apiKey, nil
}
