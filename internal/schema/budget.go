package schema

import "time"

type Budget struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	PeriodStart       time.Time `json:"period_start"`
	ActualPeriodStart time.Time `json:"actual_period_start"`
	PeriodEnd         time.Time `json:"period_end"`
	ActualPeriodEnd   time.Time `json:"actual_period_end"`
	UserID            string    `json:"-"`
	User              *User     `json:"user,omitempty"`
}

type BudgetPost struct {
	ID           string  `json:"id"`
	BudgetID     string  `json:"-"`
	Budget       *Budget `json:"budget,omitempty"`
	CategorySlug string  `json:"-"`
	Amount       float64 `json:"amount"`
}
