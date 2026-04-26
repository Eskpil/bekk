package schema

import "time"

type (
	TransactionType string
	Direction       string
)

const (
	In       Direction = "direction.in"
	Out      Direction = "direction.out"
	Internal Direction = "direction.internal"
)

const (
	InternalTransfer TransactionType = "internal_transfer"
	IncomingTransfer TransactionType = "incoming_transfer"
	OutgoingTransfer TransactionType = "outgoing_transfer"

	DebitCard  TransactionType = "debit_card"
	CreditCard TransactionType = "credit_card"

	MobilePayment TransactionType = "mobile_payment"

	DirectDebit TransactionType = "direct_debit"

	ATMWithdrawal TransactionType = "atm_withdrawal"

	Fee      TransactionType = "fee"
	Interest TransactionType = "interest"

	Refund TransactionType = "refund"

	Payment TransactionType = "payment"
)

type Transaction struct {
	ID           string          `json:"id"`
	Fingerprint  string          `json:"fingerprint" gorm:"uniqueIndex"`
	Amount       float64         `json:"amount"`
	CurrencyCode string          `json:"currency_code"`
	AccountID    string          `json:"-"`
	Account      *Account        `json:"account,omitempty"`
	UserID       string          `json:"-"`
	User         *User           `json:"user,omitempty"`
	Type         TransactionType `json:"type"`
	Direction    Direction       `json:"direction"`
	Timestamp    time.Time       `json:"timestamp"`
	Description  string          `json:"description"`

	Origin string `json:"origin"`

	CategoryGuesses []CategoryGuess `gorm:"foreignKey:TransactionID"`
}

type CategoryGuess struct {
	ID string `json:"id"`

	Confidence int `json:"confidence"`

	CategoryID string    `gorm:"primaryKey"`
	Category   *Category `gorm:"foreignKey:CategoryID"`

	TransactionID string       `gorm:"primaryKey"`
	Transaction   *Transaction `gorm:"foreignKey:TransactionID"`
}
