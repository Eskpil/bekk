package bekk

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"bekk/internal/schema"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

func (s *Bekk) refreshTokens(ctx context.Context, g *gorm.DB, refreshToken *schema.RefreshToken, user schema.User) (string, error) {
	//curl \
	//--location \
	//--request POST \
	//https://api.sparebank1.no/oauth/token \
	//--header 'Content-Type: application/x-www-form-urlencoded' \
	//--data-urlencode "client_id=CLIENT_ID" \
	//--data-urlencode "client_secret=CLIENT_SECRET" \
	//--data-urlencode "refresh_token=REFRESH_TOKEN" \
	//--data-urlencode 'grant_type=refresh_token'

	oauth2Client, err := s.findOauth2Client(user.Oauth2ClientID)
	if err != nil {
		return "", err
	}

	v := url.Values{
		"client_id":     {oauth2Client.ClientID},
		"client_secret": {oauth2Client.ClientSecret},
		"refresh_token": {refreshToken.Value},
		"grant_type":    {"refresh_token"},
	}
	req, err := http.NewRequest("POST", tokenEndpoint, strings.NewReader(v.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	// Send token request
	resp, err := http.DefaultClient.Do(req.WithContext(ctx))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("oauth2: cannot fetch token: %v", err)
	}
	if code := resp.StatusCode; code < 200 || code > 299 {
		// Should handler error correctly as described in https://tools.ietf.org/html/rfc6749#section-5.2
		log.Printf("token request failed: statusCode=%v, body=%v\n", code, string(body))
		return "", fmt.Errorf("oauth2: token request failed: statusCode=%v", code)
	}

	// Create tokenEntity from response
	token := new(Oauth2Token)
	contentType, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil {
		return "", fmt.Errorf("oauth2: failed to parse Content-Type header: %v", err)
	}
	if contentType != "application/json" {
		return "", fmt.Errorf("oauth2: invalid Content-Type in response: %v", contentType)
	}
	if err = json.Unmarshal(body, token); err != nil {
		return "", err
	}
	if token.ExpiresIn != 0 {
		token.expiry = time.Now().Add(time.Duration(token.ExpiresIn) * time.Second)
	}

	existing, err := gorm.G[*schema.User](g).
		Where("id = ?", user.ID).
		First(ctx)

	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return "", err
	}

	accessToken := &schema.AccessToken{
		ID:        uuid.NewString(),
		Value:     token.AccessToken,
		ExpiresAt: token.expiry,
	}

	refreshToken = &schema.RefreshToken{
		ID:        uuid.NewString(),
		Value:     token.RefreshToken,
		ExpiresAt: time.Now().Add(365 * 24 * time.Hour),
	}

	if err := gorm.G[schema.AccessToken](g).Create(ctx, accessToken); err != nil {
		return "", err
	}
	if err := gorm.G[schema.RefreshToken](g).Create(ctx, refreshToken); err != nil {
		return "", err
	}

	// Update existing user
	existing.AccessTokenID = accessToken.ID
	existing.RefreshTokenID = refreshToken.ID

	_, err = gorm.G[*schema.User](g).Where("id = ?", existing.ID).Updates(ctx, existing)

	return token.AccessToken, err
}

func (s *Bekk) GetAccessToken(ctx context.Context, g *gorm.DB, user schema.User) (string, error) {
	accessToken, err := gorm.G[*schema.AccessToken](g).Where("id = ? ", user.AccessTokenID).First(ctx)
	if err != nil {
		return "", err
	}

	if time.Now().Before(accessToken.ExpiresAt) {
		return accessToken.Value, nil
	}

	refreshToken, err := gorm.G[*schema.RefreshToken](g).Where("id = ?", user.RefreshTokenID).First(ctx)
	if err != nil {
		return "", err
	}

	if time.Now().Before(refreshToken.ExpiresAt) {
		return s.refreshTokens(ctx, g, refreshToken, user)
	}

	panic("invalidate session")

	return "", nil
}
