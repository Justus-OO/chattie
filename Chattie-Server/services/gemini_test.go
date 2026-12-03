package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestGeminiGenerateUsesServerKeyHeaderAndReturnsText(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("x-goog-api-key"); got != "test-secret" {
			t.Fatalf("unexpected API key header: %q", got)
		}
		if strings.Contains(r.URL.String(), "test-secret") {
			t.Fatal("API key must not be sent in the URL")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"Hello there"}]}}]}`))
	}))
	defer server.Close()

	service := NewGeminiService("test-secret", "gemini-test")
	service.client = server.Client()
	service.endpoint = server.URL + "/"

	got, err := service.Generate(context.Background(), "system", "prompt", 128)
	if err != nil {
		t.Fatalf("Generate returned an error: %v", err)
	}
	if got != "Hello there" {
		t.Fatalf("Generate returned %q", got)
	}
}

func TestGeminiGenerateJSONRequestsStructuredSuggestions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			GenerationConfig struct {
				ResponseMimeType string `json:"responseMimeType"`
				ResponseSchema   struct {
					Type       string `json:"type"`
					Properties map[string]struct {
						Type     string `json:"type"`
						MinItems int    `json:"minItems"`
						MaxItems int    `json:"maxItems"`
						Items    struct {
							Type string `json:"type"`
						} `json:"items"`
					} `json:"properties"`
					Required []string `json:"required"`
				} `json:"responseSchema"`
			} `json:"generationConfig"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if request.GenerationConfig.ResponseMimeType != "application/json" {
			t.Errorf("responseMimeType = %q, want application/json", request.GenerationConfig.ResponseMimeType)
		}
		suggestions := request.GenerationConfig.ResponseSchema.Properties["suggestions"]
		if request.GenerationConfig.ResponseSchema.Type != "OBJECT" ||
			suggestions.Type != "ARRAY" || suggestions.Items.Type != "STRING" ||
			suggestions.MinItems != 3 || suggestions.MaxItems != 3 ||
			len(request.GenerationConfig.ResponseSchema.Required) != 1 ||
			request.GenerationConfig.ResponseSchema.Required[0] != "suggestions" {
			t.Errorf("unexpected response schema: %+v", request.GenerationConfig.ResponseSchema)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"{\"suggestions\":[\"one\",\"two\",\"three\"]}"}]}}]}`))
	}))
	defer server.Close()

	service := NewGeminiService("test-secret", "gemini-test")
	service.client = server.Client()
	service.endpoint = server.URL + "/"

	got, err := service.GenerateJSON(context.Background(), "system", "prompt", 128)
	if err != nil {
		t.Fatalf("GenerateJSON returned an error: %v", err)
	}
	if got != `{"suggestions":["one","two","three"]}` {
		t.Fatalf("GenerateJSON returned %q", got)
	}
}

func TestGeminiAssessIdentityPoseSendsPrivateImageAndReturnsStructuredAssessment(t *testing.T) {
	imageData := []byte{0x01, 0x02, 0x03}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Contents []struct {
				Parts []struct {
					Text       string `json:"text"`
					InlineData *struct {
						MIMEType string `json:"mimeType"`
						Data     string `json:"data"`
					} `json:"inlineData"`
				} `json:"parts"`
			} `json:"contents"`
			GenerationConfig struct {
				ResponseMimeType string `json:"responseMimeType"`
			} `json:"generationConfig"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if request.GenerationConfig.ResponseMimeType != "application/json" {
			t.Errorf("responseMimeType = %q, want application/json", request.GenerationConfig.ResponseMimeType)
		}
		if len(request.Contents) != 1 || len(request.Contents[0].Parts) != 2 {
			t.Fatalf("expected prompt and image parts, got %+v", request.Contents)
		}
		parts := request.Contents[0].Parts
		if !strings.Contains(parts[0].Text, "two fingers") {
			t.Errorf("pose prompt does not include database instruction: %q", parts[0].Text)
		}
		if parts[1].InlineData == nil ||
			parts[1].InlineData.MIMEType != "image/jpeg" ||
			parts[1].InlineData.Data != "AQID" {
			t.Errorf("unexpected inline image data: %+v", parts[1].InlineData)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"{\"matched\":true,\"score\":91,\"detected_pose\":\"two fingers\",\"feedback\":\"Keep both fingers visible.\"}"}]}}]}`))
	}))
	defer server.Close()

	service := NewGeminiService("test-secret", "gemini-test")
	service.client = server.Client()
	service.endpoint = server.URL + "/"

	got, err := service.AssessIdentityPose(context.Background(), "Hold up two fingers beside your face.", imageData, "image/jpeg")
	if err != nil {
		t.Fatalf("AssessIdentityPose returned an error: %v", err)
	}
	if !got.Matched || got.Score != 91 || got.DetectedPose != "two fingers" || got.Feedback != "Keep both fingers visible." {
		t.Errorf("unexpected assessment: %+v", got)
	}
}

func TestGeminiAssessIdentityPoseRejectsInvalidModelAssessment(t *testing.T) {
	for _, response := range []string{
		`{"matched":true,"score":101,"detected_pose":"two fingers","feedback":"Looks good."}`,
		`{"matched":true,"score":80,"detected_pose":"","feedback":"Try again."}`,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":` + strconv.Quote(response) + `}]}}]}`))
		}))
		service := NewGeminiService("test-secret", "gemini-test")
		service.client = server.Client()
		service.endpoint = server.URL + "/"
		if _, err := service.AssessIdentityPose(context.Background(), "Raise your hand.", []byte{1}, "image/png"); err == nil {
			t.Errorf("AssessIdentityPose accepted invalid response %s", response)
		}
		server.Close()
	}
}

func TestGeminiAssessIdentityVerificationSendsReferencePoseAndIDFront(t *testing.T) {
	imageData := []byte{0x01, 0x02, 0x03}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Contents []struct {
				Parts []struct {
					Text       string `json:"text"`
					InlineData *struct {
						MIMEType string `json:"mimeType"`
						Data     string `json:"data"`
					} `json:"inlineData"`
				} `json:"parts"`
			} `json:"contents"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if len(request.Contents) != 1 || len(request.Contents[0].Parts) != 4 {
			t.Fatalf("expected prompt and three image parts, got %+v", request.Contents)
		}
		for i, part := range request.Contents[0].Parts[1:] {
			if part.InlineData == nil ||
				part.InlineData.MIMEType != "image/jpeg" ||
				part.InlineData.Data != "AQID" {
				t.Errorf("unexpected image part %d: %+v", i, part.InlineData)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"{\"pose_matched\":true,\"pose_score\":97,\"face_matched\":true,\"face_score\":96,\"feedback\":\"Both comparisons are clear.\"}"}]}}]}`))
	}))
	defer server.Close()

	service := NewGeminiService("test-secret", "gemini-test")
	service.client = server.Client()
	service.endpoint = server.URL + "/"

	got, err := service.AssessIdentityVerification(
		context.Background(), "Hold up two fingers beside your face.",
		imageData, imageData, imageData, "image/jpeg", "image/jpeg", "image/jpeg",
	)
	if err != nil {
		t.Fatalf("AssessIdentityVerification returned an error: %v", err)
	}
	if !got.PoseMatched || got.PoseScore != 97 || !got.FaceMatched || got.FaceScore != 96 {
		t.Errorf("unexpected assessment: %+v", got)
	}
}

func TestGeminiCompareProfilePhotoSendsBothImagesAndReturnsScore(t *testing.T) {
	imageData := []byte{0x01, 0x02, 0x03}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Contents []struct {
				Parts []struct {
					InlineData *struct {
						MIMEType string `json:"mimeType"`
						Data     string `json:"data"`
					} `json:"inlineData"`
				} `json:"parts"`
			} `json:"contents"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if len(request.Contents) != 1 || len(request.Contents[0].Parts) != 3 {
			t.Fatalf("expected prompt and two images, got %+v", request)
		}
		for _, part := range request.Contents[0].Parts[1:] {
			if part.InlineData == nil || part.InlineData.MIMEType != "image/jpeg" || part.InlineData.Data != "AQID" {
				t.Errorf("unexpected image data: %+v", part.InlineData)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"{\"same_person\":true,\"similarity_score\":97,\"feedback\":\"The visible faces are strongly similar.\"}"}]}}]}`))
	}))
	defer server.Close()

	service := NewGeminiService("test-secret", "gemini-test")
	service.client = server.Client()
	service.endpoint = server.URL + "/"

	got, err := service.CompareProfilePhoto(context.Background(), imageData, imageData, "image/jpeg", "image/jpeg")
	if err != nil {
		t.Fatalf("CompareProfilePhoto returned an error: %v", err)
	}
	if !got.SamePerson || got.Score != 97 || got.Feedback == "" {
		t.Errorf("unexpected assessment: %+v", got)
	}
}

func TestGeminiGenerateRejectsMissingKey(t *testing.T) {
	service := NewGeminiService("", "")
	if _, err := service.Generate(context.Background(), "system", "prompt", 128); err == nil {
		t.Fatal("expected an error when the API key is missing")
	}
}

func TestNormalizeGeminiJSONAcceptsPlainAndFencedJSON(t *testing.T) {
	for _, response := range []string{
		`{"answer":"ok"}`,
		"```json\n{\"answer\":\"ok\"}\n```",
		"```JSON\r\n{\"answer\":\"ok\"}\r\n```",
	} {
		got, err := NormalizeGeminiJSON(response)
		if err != nil {
			t.Errorf("NormalizeGeminiJSON(%q) error = %v", response, err)
			continue
		}
		if got != `{"answer":"ok"}` {
			t.Errorf("NormalizeGeminiJSON(%q) = %q", response, got)
		}
	}
}

func TestNormalizeGeminiJSONRejectsInvalidOutput(t *testing.T) {
	for _, response := range []string{
		"```json\n{\"answer\":\"ok\"}",
		"```text\n{\"answer\":\"ok\"}\n```",
		"not json",
	} {
		if _, err := NormalizeGeminiJSON(response); err == nil {
			t.Errorf("NormalizeGeminiJSON(%q) succeeded; want an error", response)
		}
	}
}
