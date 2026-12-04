package handlers

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestADPaymentReconciliationRetryDelay(t *testing.T) {
	tests := []struct {
		attempts int
		want     time.Duration
	}{
		{attempts: 0, want: time.Minute},
		{attempts: 1, want: time.Minute},
		{attempts: 2, want: 2 * time.Minute},
		{attempts: 3, want: 4 * time.Minute},
		{attempts: 4, want: 8 * time.Minute},
		{attempts: 5, want: 16 * time.Minute},
		{attempts: 20, want: 16 * time.Minute},
	}
	for _, test := range tests {
		if got := adPaymentReconciliationRetryDelay(test.attempts); got != test.want {
			t.Errorf("adPaymentReconciliationRetryDelay(%d) = %s, want %s", test.attempts, got, test.want)
		}
	}
}

func TestAfterDarkPaystackReturnURLIncludesIntentAndSession(t *testing.T) {
	t.Setenv("AFTERDARK_RETURN_URL", "https://chattie.example/afterdark/feed?source=wallet")

	returnURL, err := afterDarkPaymentReturnURL("intent-123", "intent-123")
	if err != nil {
		t.Fatalf("afterDarkPaymentReturnURL() error = %v", err)
	}
	parsed, err := url.Parse(returnURL)
	if err != nil {
		t.Fatalf("parse return URL: %v", err)
	}
	if parsed.Query().Get("source") != "wallet" ||
		parsed.Query().Get("ad_payment_intent") != "intent-123" ||
		parsed.Query().Get("session_id") != "intent-123" {
		t.Fatalf("return URL has unexpected query parameters: %s", parsed.RawQuery)
	}

	stripeReturnURL, err := afterDarkStripeReturnURL("intent-123")
	if err != nil {
		t.Fatalf("afterDarkStripeReturnURL() error = %v", err)
	}
	if !strings.Contains(stripeReturnURL, "{CHECKOUT_SESSION_ID}") {
		t.Fatalf("Stripe return URL lost its session placeholder: %s", stripeReturnURL)
	}
}
