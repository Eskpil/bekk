package bekk

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"bekk/internal/schema"
	"bekk/sparebank1"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	authorizationEndpoint = "https://api.sparebank1.no/oauth/authorize"
	tokenEndpoint         = "https://api.sparebank1.no/oauth/token"
	stateCookieName       = "oauthState"
	clientCookieName      = "clientId"
)

type Oauth2Token struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	expiry       time.Time
}

func (s *Bekk) Authorize(w http.ResponseWriter, r *http.Request) {
	state, err := generateState()
	if err != nil {
		fmt.Println(err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}
	query := r.URL.Query()

	// Get a single parameter
	clientID := query.Get("client_id")

	// Set state to cookie
	cookie := &http.Cookie{
		Name:     stateCookieName,
		Value:    state,
		Path:     "/",
		Expires:  time.Now().Add(10 * time.Minute),
		HttpOnly: true,
	}
	http.SetCookie(w, cookie)

	cookie = &http.Cookie{
		Name:     clientCookieName,
		Value:    clientID,
		Path:     "/",
		Expires:  time.Now().Add(10 * time.Minute),
		HttpOnly: true,
	}
	http.SetCookie(w, cookie)

	u, err := s.createAuthorizationRequestURL(clientID, state)
	if err != nil {
		fmt.Println(err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	log.Printf("authorization request url = %v\n", u)

	// Send authorization request by redirection
	http.Redirect(w, r, u.String(), http.StatusFound)
}

func (s *Bekk) Callback(w http.ResponseWriter, r *http.Request) {
	log.Printf("callback: state=%v, code=%v", r.FormValue("state"), r.FormValue("code"))

	// 1. Handle OAuth error response
	if e := r.FormValue("error"); e != "" {
		s.writeError(w, http.StatusBadRequest, fmt.Errorf("authorization error: %v", e))
		return
	}

	// 2. Validate state
	state, err := validateState(r)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err)
		return
	}

	clientID, err := r.Cookie(clientCookieName)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, fmt.Errorf("authorization error: %v", err))
		return

	}

	http.SetCookie(w, &http.Cookie{
		Name:     clientCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
	})

	// Clear state cookie (prevent replay)
	http.SetCookie(w, &http.Cookie{
		Name:     stateCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
	})

	// 3. Validate code
	code := r.FormValue("code")
	if code == "" {
		s.writeError(w, http.StatusBadRequest, fmt.Errorf("missing code"))
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	// 4. Exchange code for token
	token, err := s.exchange(ctx, clientID.Value, code, state)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	// 5. Fetch user from SpareBank1
	suser, err := sparebank1.GetUser(ctx, sparebank1.WithAccessToken(token.AccessToken))
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}
	user := suser.Convert()

	// 6. Persist user + tokens (transaction!)
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Check if user exists
		existing, err := gorm.G[*schema.User](tx).
			Where("id = ?", user.ID).
			First(ctx)

		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		accessToken := &schema.AccessToken{
			ID:        uuid.NewString(),
			Value:     token.AccessToken,
			ExpiresAt: token.expiry,
		}

		refreshToken := &schema.RefreshToken{
			ID:        uuid.NewString(),
			Value:     token.RefreshToken,
			ExpiresAt: time.Now().Add(365 * 24 * time.Hour),
		}

		if err := gorm.G[schema.AccessToken](tx).Create(ctx, accessToken); err != nil {
			return err
		}
		if err := gorm.G[schema.RefreshToken](tx).Create(ctx, refreshToken); err != nil {
			return err
		}

		if err == nil && existing != nil {
			// Update existing user
			existing.AccessTokenID = accessToken.ID
			existing.RefreshTokenID = refreshToken.ID
			existing.Oauth2ClientID = clientID.Value

			_, err = gorm.G[*schema.User](tx).Where("id = ?", existing.ID).Updates(ctx, user)
			return err
		}

		// New user
		user.AccessTokenID = accessToken.ID
		user.RefreshTokenID = refreshToken.ID
		user.Oauth2ClientID = clientID.Value

		return gorm.G[schema.User](tx).Create(ctx, user)
	})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	// 7. Create session
	sessionCookie, err := CreateSession(ctx, s.db, user.ID)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	http.SetCookie(w, &sessionCookie)

	// 8. Redirect instead of dumping token
	http.Redirect(w, r, "/", http.StatusFound)
}

func (s *Bekk) createAuthorizationRequestURL(
	clientId string,
	state string,
) (*url.URL, error) {
	u, err := url.Parse(authorizationEndpoint)
	if err != nil {
		return nil, err
	}

	oauth2Client, err := s.findOauth2Client(clientId)
	if err != nil {
		return nil, err
	}

	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", oauth2Client.ClientID)
	q.Set("finInst", oauth2Client.FinInst)
	if s.cfg.RedirectURL != "" {
		q.Set("redirect_uri", s.cfg.RedirectURL)
	}
	q.Set("state", state)
	u.RawQuery = q.Encode()

	return u, nil
}

func generateState() (string, error) {
	nu, err := rand.Int(rand.Reader, big.NewInt(1000000000))
	if err != nil {
		return "", err
	}

	return nu.Text(10), nil
}

func validateState(r *http.Request) (string, error) {
	state := r.FormValue("state")
	oauthState, err := r.Cookie(stateCookieName)
	if err != nil {
		return "", fmt.Errorf("failed to get cookie %v", stateCookieName)
	}
	if state != oauthState.Value {
		return "", fmt.Errorf("state doesn't match")
	}
	return state, nil
}

func (s *Bekk) exchange(ctx context.Context, clientId string, code string, state string) (*Oauth2Token, error) {
	oauth2Client, err := s.findOauth2Client(clientId)
	if err != nil {
		return nil, err
	}

	v := url.Values{
		"client_id":     {oauth2Client.ClientID},
		"client_secret": {oauth2Client.ClientSecret},
		"code":          {code},
		"grant_type":    {"authorization_code"},
		"state":         {state},
		"redirect_uri":  {s.cfg.RedirectURL},
	}
	req, err := http.NewRequest("POST", tokenEndpoint, strings.NewReader(v.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	// Send token request
	resp, err := http.DefaultClient.Do(req.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("oauth2: cannot fetch token: %v", err)
	}
	if code := resp.StatusCode; code < 200 || code > 299 {
		// Should handler error correctly as described in https://tools.ietf.org/html/rfc6749#section-5.2
		log.Printf("token request failed: statusCode=%v, body=%v\n", code, string(body))
		return nil, fmt.Errorf("oauth2: token request failed: statusCode=%v", code)
	}

	// Create tokenEntity from response
	token := new(Oauth2Token)
	contentType, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil {
		return nil, fmt.Errorf("oauth2: failed to parse Content-Type header: %v", err)
	}
	if contentType != "application/json" {
		return nil, fmt.Errorf("oauth2: invalid Content-Type in response: %v", contentType)
	}
	if err = json.Unmarshal(body, token); err != nil {
		return nil, err
	}
	if token.ExpiresIn != 0 {
		token.expiry = time.Now().Add(time.Duration(token.ExpiresIn) * time.Second)
	}

	return token, nil
}
