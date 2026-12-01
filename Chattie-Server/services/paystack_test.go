package services

import (
	"context"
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
