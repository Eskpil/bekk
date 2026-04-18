package schema

type AccountType string

const (
	AccountTypeCreditCard AccountType = "creditcard"
	AccountTypeSavings    AccountType = "savings"
	AccountTypeChecking   AccountType = "checking"
	AccountTypeBSU        AccountType = "bsu"
)

type Account struct {
	ID            string      `json:"id"`
	Balance       float64     `json:"balance"`
	Key           string      `json:"key" gorm:"index"`
	Type          AccountType `json:"type"`
	UserID        string      `json:"-"`
	User          *User       `json:"user,omitempty"`
	CreditLimit   float64     `json:"credit_limit"`
	Name          string      `json:"name"`
	AccountNumber string      `json:"account_number"`
}
