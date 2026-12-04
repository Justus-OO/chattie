package services

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type paystackRoundTripper func(*http.Request) (*http.Response, error)

func (roundTripper paystackRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return roundTripper(request)
}

func TestPaystackVerificationDistinguishesTerminalFailures(t *testing.T) {
	tests := []struct {
		status string
		paid   bool
		failed bool
	}{
		{status: "success", paid: true},
		{status: "failed", failed: true},
		{status: "abandoned", failed: true},
		{status: "ongoing"},
	}

	for _, test := range tests {
		t.Run(test.status, func(t *testing.T) {
			responseBody := `{"status":true,"message":"ok","data":{"status":"` + test.status + `","amount":1000,"currency":"KES","metadata":{"user_id":"user-1"}}}`
			gateway := &PaystackGateway{
				SecretKey: "test-secret",
				HTTPClient: &http.Client{
					Transport: paystackRoundTripper(func(*http.Request) (*http.Response, error) {
						return &http.Response{
							StatusCode: http.StatusOK,
							Header:     make(http.Header),
							Body:       io.NopCloser(strings.NewReader(responseBody)),
						}, nil
					}),
				},
			}

			verification, err := gateway.VerifyPaymentDetails(context.Background(), "reference")
			if err != nil {
				t.Fatalf("VerifyPaymentDetails() error = %v", err)
			}
			if verification.Paid != test.paid || verification.Failed != test.failed {
				t.Fatalf("VerifyPaymentDetails() = paid %v, failed %v; want paid %v, failed %v",
					verification.Paid, verification.Failed, test.paid, test.failed)
			}
		})
	}
}

func TestCreateADCheckoutReturnsHostedURLAndCallbackURL(t *testing.T) {
	var requestPayload map[string]interface{}
	gateway := &PaystackGateway{
		SecretKey: "test-secret",
		PublicKey: "test-public",
		HTTPClient: &http.Client{
			Transport: paystackRoundTripper(func(request *http.Request) (*http.Response, error) {
				if request.Method != http.MethodPost || request.URL.String() != "https://api.paystack.co/transaction/initialize" {
					t.Fatalf("unexpected Paystack request: %s %s", request.Method, request.URL)
				}
				if err := json.NewDecoder(request.Body).Decode(&requestPayload); err != nil {
					t.Fatalf("decode Paystack request: %v", err)
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body: io.NopCloser(strings.NewReader(
						`{"status":true,"message":"ok","data":{"authorization_url":"https://checkout.paystack.com/test","access_code":"access-code","reference":"intent-1"}}`,
					)),
				}, nil
			}),
		},
	}

	checkout, err := gateway.CreateADCheckout(context.Background(), "user@example.test", "user-1", "intent-1", 2500, "deposit", "https://chattie.example/afterdark/feed?ad_payment_intent=intent-1")
	if err != nil {
		t.Fatalf("CreateADCheckout() error = %v", err)
	}
	if checkout.PaymentURL != "https://checkout.paystack.com/test" {
		t.Fatalf("PaymentURL = %q, want hosted checkout URL", checkout.PaymentURL)
	}
	if requestPayload["callback_url"] != "https://chattie.example/afterdark/feed?ad_payment_intent=intent-1" {
		t.Fatalf("callback_url = %v", requestPayload["callback_url"])
	}
}
