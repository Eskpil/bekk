package bekk

import (
	"errors"
	"fmt"
	"net/http"

	"bekk/config"
	"bekk/internal/schema"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

var ErrNoOauth2Client = errors.New("no oauth2 client found")

type Bekk struct {
	cfg config.Config
	db  *gorm.DB
}

func NewServer2(cfg config.Config) (*Bekk, error) {
	b := new(Bekk)

	b.cfg = cfg

	var err error
	b.db, err = gorm.Open(sqlite.Open("test.db"))
	if err != nil {
		return nil, err
	}

	err = b.db.AutoMigrate(schema.Session{}, schema.User{}, schema.AccessToken{}, schema.RefreshToken{}, schema.CategoryGuess{}, schema.Category{}, schema.Budget{}, schema.BudgetPost{})
	if err != nil {
		return nil, err
	}

	return b, nil
}

func (s *Bekk) NewMux() *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("/auth", s.Auth)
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

func (s *Bekk) DB() *gorm.DB {
	return s.db
}

func (b *Bekk) findOauth2Client(id string) (config.OauthConfig, error) {
	for _, c := range b.cfg.OauthClients {
		fmt.Println(c.ID, id)
		if c.ID == id {
			return c, nil
		}
	}

	return config.OauthConfig{}, ErrNoOauth2Client
}

func (s *Bekk) writeError(w http.ResponseWriter, code int, err error) {
	w.WriteHeader(code)
	fmt.Fprint(w, err.Error())
}
