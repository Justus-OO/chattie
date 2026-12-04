package handlers

import (
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"testing"

	"chattie-backend/repository"
	"chattie-backend/services"
)

func TestPaystackWebhookSignatureValid(t *testing.T) {
	body := []byte(`{"event":"charge.success"}`)
	secret := "test-secret"
	mac := hmac.New(sha512.New, []byte(secret))
	_, _ = mac.Write(body)
	signature := hex.EncodeToString(mac.Sum(nil))

	if !paystackWebhookSignatureValid(body, signature, secret) {
		t.Fatal("valid Paystack signature was rejected")
	}
	if paystackWebhookSignatureValid(body, signature, "wrong-secret") {
		t.Fatal("signature signed with a different secret was accepted")
	}
	if paystackWebhookSignatureValid(body, "not-hex", secret) {
		t.Fatal("malformed signature was accepted")
	}
}

func TestCompleteVerifiedPaymentRejectsMismatchedOrder(t *testing.T) {
	payment := &repository.BillingPayment{
		Reference:   "intent",
		UserID:      "user",
		AmountMinor: 12500,
		Currency:    "KES",
	}
	tests := []struct {
		name         string
		userID       string
		verification *services.PaymentVerification
	}{
		{
			name:   "amount",
			userID: "user",
			verification: &services.PaymentVerification{
				Paid: true, AmountMinor: 12400, Currency: "KES", UserID: "user",
			},
		},
		{
			name:   "currency",
			userID: "user",
			verification: &services.PaymentVerification{
				Paid: true, AmountMinor: 12500, Currency: "USD", UserID: "user",
			},
		},
		{
			name:   "payer",
			userID: "user",
			verification: &services.PaymentVerification{
				Paid: true, AmountMinor: 12500, Currency: "KES", UserID: "other-user",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, _, err := (&BillingHandler{}).completeVerifiedPayment(
				context.Background(), payment, test.userID, test.verification,
			)
			if !errors.Is(err, errBillingPaymentMismatch) {
				t.Fatalf("completeVerifiedPayment() error = %v, want order mismatch", err)
			}
		})
	}
}
