package sparebank1

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"bekk/internal/schema"
)

type User struct {
	Sub         string `json:"sub"`
	Email       string `json:"email"`
	Lastname    string `json:"lastname"`
	Firstname   string `json:"firstname"`
	DateOfBirth string `json:"dateOfbirth"`
	Phone       string `json:"mobilePhoneNumber"`
}

func (s *User) Convert() *schema.User {
	u := new(schema.User)
	u.ID = s.Sub
	u.Email = s.Email
	u.FirstName = s.Firstname
	u.LastName = s.Lastname
	return u
}

func GetUser(ctx context.Context, opts ...Opt) (*User, error) {
	reqURL, err := url.Parse("https://api.sparebank1.no/common/user/info")
	if err != nil {
		return nil, err
	}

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

	var user User
	if err := json.NewDecoder(res.Body).Decode(&user); err != nil {
		return nil, err
	}

	return &user, nil
}
