package repository

import (
	"testing"
	"time"
)

func TestFinancialLedgerRange(t *testing.T) {
	start, end, err := financialLedgerRange(2025, 12)
	if err != nil {
		t.Fatalf("financialLedgerRange returned an error: %v", err)
	}
	if want := time.Date(2025, time.December, 1, 0, 0, 0, 0, time.UTC); !start.Equal(want) {
		t.Fatalf("period start = %v, want %v", start, want)
	}
	if want := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC); !end.Equal(want) {
		t.Fatalf("period end = %v, want %v", end, want)
	}
	if _, _, err := financialLedgerRange(2025, 13); err == nil {
		t.Fatal("invalid month should return an error")
	}
}
