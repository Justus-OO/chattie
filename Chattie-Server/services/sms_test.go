package services

import (
	"context"
	"errors"
	"testing"
)

func TestSMSDeliveryFailsClosedWhenProviderIsMissing(t *testing.T) {
	client := &SMSClient{}
	if err := client.dispatchRawSMS(context.Background(), "+254712345678", "Your code is 123456"); !errors.Is(err, ErrSMSDeliveryNotConfigured) {
		t.Fatalf("dispatchRawSMS error = %v, want not-configured error", err)
	}
	if err := client.QueueTemplatedSMS(context.Background(), "+254712345678", "otp", map[string]any{"Code": "123456"}); !errors.Is(err, ErrSMSDeliveryNotConfigured) {
		t.Fatalf("QueueTemplatedSMS error = %v, want not-configured error", err)
	}
}
