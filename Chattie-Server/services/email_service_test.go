package services

import (
	"context"
	"strings"
	"testing"
)

func TestRenderEmailLayoutAddsBrandingAndThemeSupport(t *testing.T) {
	t.Setenv("FRONTEND_URL", "https://chattie.example")
	t.Setenv("EMAIL_LOGO_URL", "")

	body, err := renderEmailLayout("Welcome <Alex>", "<h1>Hello, Alex</h1>")
	if err != nil {
		t.Fatalf("render email layout: %v", err)
	}

	for _, expected := range []string{
		"<title>Welcome &lt;Alex&gt;</title>",
		`src="https://chattie.example/chattie.svg"`,
		"@media (prefers-color-scheme: dark)",
		"<h1>Hello, Alex</h1>",
		"https://chattie.example/",
	} {
		if !strings.Contains(body, expected) {
			t.Errorf("rendered email layout does not contain %q", expected)
		}
	}
}

func TestRenderEmailLayoutRejectsUnsafeLogoURL(t *testing.T) {
	t.Setenv("FRONTEND_URL", "https://chattie.example")
	t.Setenv("EMAIL_LOGO_URL", "javascript:alert(1)")

	if _, err := renderEmailLayout("Welcome", "<p>Hello</p>"); err == nil {
		t.Fatal("expected unsafe logo URL to be rejected")
	}
}

func TestBuildMessageUsesChattieSenderName(t *testing.T) {
	t.Setenv("FRONTEND_URL", "https://chattie.example")
	client := &EmailClient{From: "sender@example.com"}

	message, err := client.buildMessage("recipient@example.com", "Subject", "<p>Body</p>", nil)
	if err != nil {
		t.Fatalf("build email message: %v", err)
	}

	from := message.GetFrom()
	if len(from) != 1 {
		t.Fatalf("expected one From address, got %d", len(from))
	}
	if from[0].Name != "Chattie" {
		t.Errorf("expected sender name Chattie, got %q", from[0].Name)
	}
	if from[0].Address != client.From {
		t.Errorf("expected sender address %q, got %q", client.From, from[0].Address)
	}
}

func TestSendHTMLNowFailsWhenSMTPIsNotConfigured(t *testing.T) {
	client := &EmailClient{}

	err := client.SendHTMLNow(context.Background(), "recipient@example.com", "Subject", "<p>Body</p>", nil)
	if err == nil || !strings.Contains(err.Error(), "SMTP is not fully configured") {
		t.Fatalf("SendHTMLNow error = %v, want explicit SMTP configuration error", err)
	}
}
