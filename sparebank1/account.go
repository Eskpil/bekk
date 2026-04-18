package sparebank1

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

const accountBaseUrl = "https://api.sparebank1.no/personal/banking/accounts"

type Account struct {
	Key                   string            `json:"key"`
	AccountNumber         string            `json:"accountNumber"`
	IBAN                  string            `json:"iban"`
	Name                  string            `json:"name"`
	Description           string            `json:"description"`
	Balance               float64           `json:"balance"`
	AvailableBalance      float64           `json:"availableBalance"`
	CurrencyCode          string            `json:"currencyCode"`
	Owner                 *Owner            `json:"owner,omitempty"`
	ProductType           string            `json:"productType"`
	Type                  string            `json:"type"`
	ProductID             string            `json:"productId"`
	DescriptionCode       string            `json:"descriptionCode"`
	AccountProperties     AccountProperties `json:"accountProperties"`
	CreditCardCreditLimit float64           `json:"creditCardCreditLimit,omitempty"`
	CreditCardAccountID   string            `json:"creditCardAccountID,omitempty"`
}

type Owner struct {
	Name        string `json:"name"`
	FirstName   string `json:"firstName"`
	LastName    string `json:"lastName"`
	Type        string `json:"type"`
	Age         int    `json:"age"`
	CustomerKey string `json:"customerKey"`
	SsnKey      string `json:"ssnKey"`
}

type AccountProperties struct {
	IsTransferFromEnabled                 bool `json:"isTransferFromEnabled"`
	IsTransferToEnabled                   bool `json:"isTransferToEnabled"`
	IsPaymentFromEnabled                  bool `json:"isPaymentFromEnabled"`
	IsAllowedInAvtaleGiro                 bool `json:"isAllowedInAvtaleGiro"`
	HasAccess                             bool `json:"hasAccess"`
	IsBalancePreferred                    bool `json:"isBalancePreferred"`
	IsFlexiLoan                           bool `json:"isFlexiLoan"`
	IsCodebitorLoan                       bool `json:"isCodebitorLoan"`
	IsSecurityBalance                     bool `json:"isSecurityBalance"`
	IsAksjesparekonto                     bool `json:"isAksjesparekonto"`
	IsSavingsAccount                      bool `json:"isSavingsAccount"`
	IsBonusAccount                        bool `json:"isBonusAccount"`
	UserHasRightOfDisposal                bool `json:"userHasRightOfDisposal"`
	UserHasRightOfAccess                  bool `json:"userHasRightOfAccess"`
	IsOwned                               bool `json:"isOwned"`
	IsWithdrawalsAllowed                  bool `json:"isWithdrawalsAllowed"`
	IsBlocked                             bool `json:"isBlocked"`
	IsHidden                              bool `json:"isHidden"`
	IsBalanceUpdatedImmediatelyOnTransfer bool `json:"isBalanceUpdatedImmediatelyOnTransferTo"`
	IsDefaultPaymentAccount               bool `json:"isDefaultPaymentAccount"`
}

func GetAccounts(ctx context.Context, opts ...Opt) ([]*Account, error) {
	reqURL, err := url.Parse(accountBaseUrl)
	if err != nil {
		return nil, err
	}

	q := reqURL.Query()
	q.Set("includeNokAccounts", "true")
	q.Set("includeCurrencyAccounts", "true")
	q.Set("includeBsuAccounts", "true")
	q.Set("includeCreditCardAccounts", "true")
	q.Set("includeAskAccounts", "true")
	q.Set("includePensionAccounts", "true")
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
		Accounts []*Account `json:"accounts"`
		Errors   []any      `json:"errors"`
	}

	if err := json.Unmarshal(body, &data); err != nil {
		return nil, err
	}

	return data.Accounts, nil
}
