package models

type BillingPlan struct {
	ID        int     `json:"id"` // The frontend uses duration_months as the plan ID.
	TierName  string  `json:"tier_name"`
	Duration  string  `json:"duration"`
	Price     float64 `json:"price"`
	Monthly   float64 `json:"monthly"`
	Currency  string  `json:"currency"`
	Save      int     `json:"save"`
	IsPopular bool    `json:"isPopular"`
}
