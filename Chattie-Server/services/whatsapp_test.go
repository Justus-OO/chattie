package services

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWhatsAppOTPClientRejectsMissingConfiguration(t *testing.T) {
	client := &WhatsAppOTPClient{}
	if err := client.SendOTP(context.Background(), "+254712345678", "123456"); !errors.Is(err, ErrWhatsAppDeliveryNotConfigured) {
		t.Fatalf("SendOTP error = %v, want not-configured error", err)
	}
}

func TestWhatsAppOTPClientSendsApprovedTemplateWithCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v24.0/phone-id/messages" {
			t.Errorf("unexpected WhatsApp API request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-access-token" {
			t.Error("WhatsApp access token was not sent as a bearer token")
		}
		var payload struct {
			Product  string `json:"messaging_product"`
			To       string `json:"to"`
			Type     string `json:"type"`
			Template struct {
				Name     string `json:"name"`
				Language struct {
					Code string `json:"code"`
				} `json:"language"`
				Components []struct {
					Type       string `json:"type"`
					Parameters []struct {
						Type string `json:"type"`
						Text string `json:"text"`
					} `json:"parameters"`
				} `json:"components"`
			} `json:"template"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode WhatsApp payload: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if payload.Product != "whatsapp" || payload.To != "254712345678" || payload.Type != "template" ||
			payload.Template.Name != "chattie_otp" || payload.Template.Language.Code != "en" ||
			len(payload.Template.Components) != 1 || len(payload.Template.Components[0].Parameters) != 1 ||
			payload.Template.Components[0].Parameters[0].Text != "123456" {
			t.Errorf("unexpected WhatsApp OTP payload: %+v", payload)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := &WhatsAppOTPClient{
		GraphAPIBaseURL:  server.URL,
		GraphAPIVersion:  "v24.0",
		PhoneNumberID:    "phone-id",
		AccessToken:      "test-access-token",
		TemplateName:     "chattie_otp",
		TemplateLanguage: "en",
		HTTP:             server.Client(),
	}
	if err := client.SendOTP(context.Background(), "+254712345678", "123456"); err != nil {
		t.Fatalf("SendOTP returned an error: %v", err)
	}
}
