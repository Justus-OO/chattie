package handlers

import (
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
