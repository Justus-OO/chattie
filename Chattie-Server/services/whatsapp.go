package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

var (
	ErrWhatsAppDeliveryNotConfigured = errors.New("WhatsApp delivery is not configured")
	e164PhoneNumber                  = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)
	graphAPIVersion                  = regexp.MustCompile(`^v[0-9]+\.[0-9]+$`)
)

type WhatsAppOTPClient struct {
	GraphAPIBaseURL  string
	GraphAPIVersion  string
	PhoneNumberID    string
	AccessToken      string
	TemplateName     string
	TemplateLanguage string
	HTTP             *http.Client
}

func NewWhatsAppOTPClient() *WhatsAppOTPClient {
	return &WhatsAppOTPClient{
		GraphAPIBaseURL:  "https://graph.facebook.com",
		GraphAPIVersion:  strings.TrimSpace(os.Getenv("WHATSAPP_GRAPH_API_VERSION")),
		PhoneNumberID:    strings.TrimSpace(os.Getenv("WHATSAPP_PHONE_NUMBER_ID")),
		AccessToken:      strings.TrimSpace(os.Getenv("WHATSAPP_ACCESS_TOKEN")),
		TemplateName:     strings.TrimSpace(os.Getenv("WHATSAPP_OTP_TEMPLATE_NAME")),
		TemplateLanguage: strings.TrimSpace(os.Getenv("WHATSAPP_OTP_TEMPLATE_LANGUAGE")),
		HTTP:             &http.Client{Timeout: 10 * time.Second},
	}
}

func (c *WhatsAppOTPClient) Configured() bool {
	return c != nil &&
		graphAPIVersion.MatchString(c.GraphAPIVersion) &&
		c.PhoneNumberID != "" &&
		c.AccessToken != "" &&
		c.TemplateName != "" &&
		c.TemplateLanguage != ""
}

func (c *WhatsAppOTPClient) SendOTP(ctx context.Context, phoneNumber, code string) error {
	if !c.Configured() {
		return ErrWhatsAppDeliveryNotConfigured
	}
	if !e164PhoneNumber.MatchString(phoneNumber) {
		return fmt.Errorf("phone number must use international E.164 format")
	}
	if len(code) != 6 {
		return fmt.Errorf("verification code must contain six digits")
	}

	payload := map[string]interface{}{
		"messaging_product": "whatsapp",
		"to":                strings.TrimPrefix(phoneNumber, "+"),
		"type":              "template",
		"template": map[string]interface{}{
			"name": c.TemplateName,
			"language": map[string]string{
				"code": c.TemplateLanguage,
			},
			"components": []map[string]interface{}{{
				"type": "body",
				"parameters": []map[string]string{{
					"type": "text",
					"text": code,
				}},
			}},
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode WhatsApp OTP request: %w", err)
	}

	endpoint := fmt.Sprintf(
		"%s/%s/%s/messages",
		strings.TrimRight(c.GraphAPIBaseURL, "/"),
		c.GraphAPIVersion,
		c.PhoneNumberID,
	)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create WhatsApp OTP request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+c.AccessToken)
	request.Header.Set("Content-Type", "application/json")

	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("send WhatsApp OTP request: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("WhatsApp provider rejected OTP delivery (HTTP %d)", response.StatusCode)
	}
	return nil
}
