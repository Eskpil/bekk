package schema

import "time"

type User struct {
	ID             string       `json:"id" `
	FirstName      string       `json:"first_name"`
	LastName       string       `json:"last_name"`
	Email          string       `json:"email"`
	AccessTokenID  string       `json:"-"`
	AccessToken    AccessToken  `json:"-"`
	RefreshTokenID string       `json:"-"`
	RefreshToken   RefreshToken `json:"-"`
	Oauth2ClientID string       `gorm:"column:oauth2_client_id"`
}

type AccessToken struct {
	ID        string    `json:"id"`
	Value     string    `json:"value"`
	ExpiresAt time.Time `json:"expires_at"`
}

type RefreshToken struct {
	ID        string    `json:"id"`
	Value     string    `json:"value"`
	ExpiresAt time.Time `json:"expires_at"`
}
