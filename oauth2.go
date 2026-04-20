package ljwm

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

	"ljwm/internal/schema"
	"ljwm/sparebank1"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	authorizationEndpoint = "https://api.sparebank1.no/oauth/authorize"
	tokenEndpoint         = "https://api.sparebank1.no/oauth/token"
	stateCookieName       = "oauthState"

// redirectURI           = "http://localhost:8090/auth/callback"
)

var scopes = []string{}

type server struct {
	clientID     string
	clientSecret string
	finInst      string
	redirectURI  string
	db           *gorm.DB
}

type Oauth2Token struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	expiry       time.Time
}

func NewServer(db *gorm.DB, finInst, redirectURI, clientID, clientSecret string) *server {
	return &server{
		clientID:     clientID,
		clientSecret: clientSecret,
		db:           db,
		finInst:      finInst,
		redirectURI:  redirectURI,
	}
}

func (s *server) NewMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/auth/callback", s.Callback)
	mux.HandleFunc("/auth/authorize", s.Authorize)
	mux.HandleFunc("/", s.Dashboard)
	mux.HandleFunc("/dashboard-budgets", s.DashboardBudgets)
	mux.HandleFunc("/account/{account_id}/transactions", s.Transactions)
	mux.HandleFunc("/transactions/{transaction_id}/recategorize", s.Recategorize)
	mux.HandleFunc("/transactions/{transaction_id}/search-categories", s.SearchCategories)
	mux.HandleFunc("/transactions/{transaction_id}/apply-category/{category_id}", s.ApplyCategory)
	mux.HandleFunc("/create-budget", s.CreateBudget)
	mux.HandleFunc("/budgets/{budget_id}", s.Budget)
	mux.HandleFunc("/budgets/{budget_id}/add-post/{category_slug}", s.AddBudgetPost)
	mux.HandleFunc("/budget-posts/{id}", s.BudgetPost)
	return mux
}

func (s *server) Authorize(w http.ResponseWriter, r *http.Request) {
	state, err := generateState()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}
	u, err := s.createAuthorizationRequestURL(s.redirectURI, state)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}
	log.Printf("authorization request url = %v\n", u)

	// Set state to cookie
	cookie := &http.Cookie{
		Name:     stateCookieName,
		Value:    state,
		Path:     "/",
		Expires:  time.Now().Add(10 * time.Minute),
		HttpOnly: true,
	}
	http.SetCookie(w, cookie)

	// Send authorization request by redirection
	http.Redirect(w, r, u.String(), http.StatusFound)
}

func (s *server) Callback(w http.ResponseWriter, r *http.Request) {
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
	token, err := s.exchange(ctx, code, state)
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

			_, err = gorm.G[*schema.User](tx).Where("id = ?", existing.ID).Updates(ctx, user)
			return err
		}

		// New user
		user.AccessTokenID = accessToken.ID
		user.RefreshTokenID = refreshToken.ID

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

func (s *server) createAuthorizationRequestURL(
	redirectURI string,
	state string,
) (*url.URL, error) {
	u, err := url.Parse(authorizationEndpoint)
	if err != nil {
		return nil, err
	}

	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", s.clientID)
	q.Set("finInst", s.finInst)
	if redirectURI != "" {
		q.Set("redirect_uri", redirectURI)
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

func (s *server) exchange(ctx context.Context, code string, state string) (*Oauth2Token, error) {
	v := url.Values{
		"client_id":     {s.clientID},
		"client_secret": {s.clientSecret},
		"code":          {code},
		"grant_type":    {"authorization_code"},
		"state":         {state},
		"redirect_uri":  {s.redirectURI},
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

func (s *server) writeError(w http.ResponseWriter, code int, err error) {
	w.WriteHeader(code)
	fmt.Fprint(w, err.Error())
}
