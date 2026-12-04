package repository

import (
	"strings"
	"testing"
)

func TestADCreatorEarningHoldReason(t *testing.T) {
	tests := []struct {
		name       string
		amount     int64
		hasReports bool
		wantHeld   bool
		wantReason string
	}{
		{name: "small unreported transaction is available", amount: 999_999},
		{name: "threshold amount is held", amount: 1_000_000, wantHeld: true, wantReason: "threshold"},
		{name: "reported payer is held below threshold", amount: 100, hasReports: true, wantHeld: true, wantReason: "reports"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reason := adCreatorEarningHoldReason(tt.amount, tt.hasReports)
			if (reason != "") != tt.wantHeld {
				t.Fatalf("held = %t, want %t (reason %q)", reason != "", tt.wantHeld, reason)
			}
			if tt.wantReason != "" && !strings.Contains(reason, tt.wantReason) {
				t.Fatalf("reason %q does not contain %q", reason, tt.wantReason)
			}
		})
	}
}
