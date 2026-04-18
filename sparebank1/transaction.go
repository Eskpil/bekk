package sparebank1

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

const transactionBaseUrl = "https://api.sparebank1.no/personal/banking/transactions"

type TransactionWrapper struct {
	Transaction  Transaction `json:"transaction"`
	Subscription bool        `json:"subscription"`
	Recurring    bool        `json:"recurring"`
	Categories   []Category  `json:"categories"`
}

type Transaction struct {
	ID                    string                `json:"id"`
	NonUniqueID           string                `json:"nonUniqueId"`
	Description           string                `json:"description"`
	CleanedDescription    string                `json:"cleanedDescription"`
	AccountNumber         AccountNumber         `json:"accountNumber"`
	RemoteAccountNumber   string                `json:"remoteAccountNumber"`
	Amount                float64               `json:"amount"`
	Date                  int64                 `json:"date"`
	TypeCode              string                `json:"typeCode"`
	TypeText              string                `json:"typeText"`
	CurrencyCode          string                `json:"currencyCode"`
	CanShowDetails        bool                  `json:"canShowDetails"`
	Source                string                `json:"source"`
	IsConfidential        bool                  `json:"isConfidential"`
	BookingStatus         string                `json:"bookingStatus"`
	MCC                   string                `json:"mcc"`
	MCCGroup              string                `json:"mccGroup"`
	AccountName           string                `json:"accountName"`
	AccountKey            string                `json:"accountKey"`
	AccountCurrency       string                `json:"accountCurrency"`
	CreditCardIdentifiers CreditCardIdentifiers `json:"creditCardIdentifiers"`
	CurrencyAmount        float64               `json:"currencyAmount"`
	IsFromCurrencyAccount bool                  `json:"isFromCurrencyAccount"`
	ClassificationInput   ClassificationInput   `json:"classificationInput"`
	DetailsURL            string                `json:"detailsUrl"`
}

type AccountNumber struct {
	Value       string `json:"value"`
	Formatted   string `json:"formatted"`
	Unformatted string `json:"unformatted"`
}

type CreditCardIdentifiers struct {
	PartitionKey string `json:"partitionKey"`
	NonUniqueID  string `json:"nonUniqueId"`
}

type ClassificationInput struct {
	ID     string  `json:"id"`
	Amount float64 `json:"amount"`
	Type   string  `json:"type"`
	Text   string  `json:"text"`
	Date   int64   `json:"date"`
	MCC    string  `json:"mcc"`
}

type Category struct {
	Confidence int    `json:"confidence"`
	Main       string `json:"main"`
	MainI18n   string `json:"mainI18n"`
	Sub        string `json:"sub"`
	SubI18n    string `json:"subI18n"`
}

func TransactionFingerprint(t Transaction) string {
	base := fmt.Sprintf("%s|%d|%.2f|%s|%s",
		t.AccountKey,
		t.Date,
		t.Amount,
		t.CleanedDescription,
		t.RemoteAccountNumber,
	)

	hash := sha256.Sum256([]byte(base))
	return hex.EncodeToString(hash[:])
}

func GetTransactions(ctx context.Context, accountKey string, opts ...Opt) ([]*TransactionWrapper, error) {
	reqURL, err := url.Parse(transactionBaseUrl + "/classified")
	if err != nil {
		return nil, err
	}

	q := reqURL.Query()
	q.Set("accountKey", accountKey)
	//	q.Set("fromDate", "2026-01-01")
	q.Set("source", "ALL")
	reqURL.RawQuery = q.Encode()

	req := &http.Request{
		Method: http.MethodGet,
		URL:    reqURL,
		Header: make(http.Header),
	}
	req = req.WithContext(ctx)

	res, err := DoReq(req, opts...)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	// Check for non-200 responses
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		body, _ := io.ReadAll(res.Body)
		return nil, fmt.Errorf("unexpected status %d: %s", res.StatusCode, string(body))
	}

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}

	var data struct {
		Transactions []*TransactionWrapper `json:"transactions"`
		Errors       []any                 `json:"errors"`
	}

	if err := json.Unmarshal(body, &data); err != nil {
		return nil, err
	}

	return data.Transactions, nil
}
