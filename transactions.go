package bekk

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"bekk/internal/schema"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type TransactionsResponse struct {
	Account      schema.Account
	Transactions []schema.Transaction
}

type RecategorizeResponse struct {
	Transaction schema.Transaction
	Categories  []schema.Category
}

type SearchCategoriesResponse struct {
	Transaction schema.Transaction
	Categories  []schema.Category
}

func (s *Bekk) Transactions(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	userID, err := GetSession(r, s.db)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	user, err := gorm.G[schema.User](s.db).Where("id = ?", userID).First(ctx)
	if err != nil {
		fmt.Println("failed to find user", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	accountID := r.PathValue("account_id")

	account, err := gorm.G[schema.Account](s.db).
		Where("user_id = ? AND id = ?", user.ID, accountID).
		First(ctx)
	if err != nil {
		fmt.Println("failed to get account", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	account.User = &user

	transactions, err := gorm.G[schema.Transaction](s.db).
		Preload("CategoryGuesses.Category", nil).
		Preload("Account", nil).
		Where("account_id = ?", account.ID).
		Find(ctx)
	if err != nil {
		fmt.Println("failed to get transactions", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	data := TransactionsResponse{
		Account:      account,
		Transactions: transactions,
	}

	Templates.ExecuteTemplate(w, "transactions", data)
	return
}

func (s *Bekk) Recategorize(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	userID, err := GetSession(r, s.db)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	user, err := gorm.G[schema.User](s.db).Where("id = ?", userID).First(ctx)
	if err != nil {
		fmt.Println("failed to find user", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	_ = user

	transactionID := r.PathValue("transaction_id")

	transaction, err := gorm.G[schema.Transaction](s.db).
		Preload("Account", nil).
		Preload("CategoryGuesses.Category", nil).
		Where("id = ?", transactionID).
		First(ctx)
	if err != nil {
		fmt.Println("failed to find transaction", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	categories, err := gorm.G[schema.Category](s.db).Limit(16).Find(ctx)
	if err != nil {
		fmt.Println("failed to find categories", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	data := RecategorizeResponse{
		Transaction: transaction,
		Categories:  categories,
	}

	Templates.ExecuteTemplate(w, "recategorize", data)
	return
}

func (s *Bekk) ApplyCategory(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	userID, err := GetSession(r, s.db)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	user, err := gorm.G[schema.User](s.db).Where("id = ?", userID).First(ctx)
	if err != nil {
		fmt.Println("failed to find user", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	transactionID := r.PathValue("transaction_id")
	categoryID := r.PathValue("category_id")

	transaction, err := gorm.G[schema.Transaction](s.db).
		Preload("Account", nil).
		Preload("User", nil).
		Preload("CategoryGuesses.Category", nil).
		Where("id = ?", transactionID).
		First(ctx)
	if err != nil {
		fmt.Println("failed to find transaction", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	if transaction.User.ID != user.ID {
		panic("403")
	}

	applied := false

	for i := range transaction.CategoryGuesses {
		g := &transaction.CategoryGuesses[i]

		if g.CategoryID == categoryID {
			g.Confidence = 100
			applied = true
		} else {
			g.Confidence = g.Confidence / 2
		}
	}

	if !applied {
		cg := schema.CategoryGuess{
			ID:            uuid.NewString(),
			Confidence:    100,
			CategoryID:    categoryID,
			TransactionID: transactionID,
		}

		err := gorm.G[schema.CategoryGuess](s.db).Create(ctx, &cg)
		if err != nil {
			s.writeError(w, http.StatusBadRequest, err)
			return
		}

		transaction.CategoryGuesses = append(transaction.CategoryGuesses, cg)
	}

	// persist safely
	for _, g := range transaction.CategoryGuesses {
		err := s.db.Model(&schema.CategoryGuess{}).
			Where("id = ?", g.ID).
			Updates(map[string]any{
				"confidence": g.Confidence,
			}).Error
		if err != nil {
			s.writeError(w, http.StatusInternalServerError, err)
			return
		}
	}

	w.Header().Set("HX-Redirect", fmt.Sprintf("/transactions/%s/recategorize", transaction.ID))
	w.WriteHeader(http.StatusOK)
}

func (s *Bekk) SearchCategories(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	userID, err := GetSession(r, s.db)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	user, err := gorm.G[schema.User](s.db).Where("id = ?", userID).First(ctx)
	if err != nil {
		fmt.Println("failed to find user", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	transactionID := r.PathValue("transaction_id")
	search := r.FormValue("search")

	transaction, err := gorm.G[schema.Transaction](s.db).Where("id = ?", transactionID).First(ctx)
	if err != nil {
		fmt.Println("failed to find transactin", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	categories, err := gorm.G[schema.Category](s.db).
		Where("LOWER(pretty_name) LIKE LOWER(?) OR LOWER(sub_pretty_name) LIKE LOWER(?)", "%"+search+"%", "%"+search+"%").
		Find(ctx)
	if err != nil {
		fmt.Println("failed to search categories", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	_ = user

	data := SearchCategoriesResponse{
		Transaction: transaction,
		Categories:  categories,
	}

	Templates.ExecuteTemplate(w, "other_category_selections", data)
}
