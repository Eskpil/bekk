package bekk

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"bekk/internal/schema"
	"bekk/utils"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type BudgetPostAverages struct {
	LastThreePeriods float64
	LastPeriod       float64
	LastWeek         float64
}

type AddBudgetPostResponse struct {
	Budget     schema.Budget
	Category   schema.Category
	BudgetPost *schema.BudgetPost
	Averages   BudgetPostAverages
}

type BudgetPostResponse struct {
	BudgetPost   schema.BudgetPost
	InAmount     float64
	OutAmount    float64
	TotalAmount  float64
	Transactions []schema.Transaction
}

func (s *Bekk) handleAddBudgetPost(w http.ResponseWriter, r *http.Request, user schema.User) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	amount := r.FormValue("amount")

	amountParsed, err := strconv.ParseFloat(amount, 64)
	if err != nil {
		fmt.Println("failed to parse float", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	budgetID := r.PathValue("budget_id")
	categorySlug := r.PathValue("category_slug")

	existing, err := gorm.G[schema.BudgetPost](s.db).Where("budget_id = ? and category_slug = ?", budgetID, categorySlug).First(ctx)
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			fmt.Println("failed to execute query", err)
			s.writeError(w, http.StatusInternalServerError, err)
			return
		}

		budgetPost := schema.BudgetPost{
			ID:           uuid.NewString(),
			BudgetID:     budgetID,
			Amount:       amountParsed,
			CategorySlug: categorySlug,
		}

		err = gorm.G[schema.BudgetPost](s.db).Create(ctx, &budgetPost)
		if err != nil {
			fmt.Println("failed to save budget post", err)
			s.writeError(w, http.StatusInternalServerError, err)
			return
		}

		w.Header().Set("HX-Redirect", fmt.Sprintf("/budgets/%s", budgetID))
		w.WriteHeader(http.StatusOK)

		return
	}

	_, err = gorm.G[schema.BudgetPost](s.db).Where("id = ?", existing.ID).Update(ctx, "amount", amountParsed)
	if err != nil {
		fmt.Println("failed to save budget post", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	w.Header().Set("HX-Redirect", fmt.Sprintf("/budgets/%s", budgetID))
	w.WriteHeader(http.StatusOK)
	return
}

func (s *Bekk) AddBudgetPost(w http.ResponseWriter, r *http.Request) {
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

	if r.Method == http.MethodPost || r.Method == http.MethodPatch {
		s.handleAddBudgetPost(w, r, user)
		return
	}

	budgetID := r.PathValue("budget_id")
	categorySlug := r.PathValue("category_slug")

	budget, err := gorm.G[schema.Budget](s.db).Where("id = ?", budgetID).First(ctx)
	if err != nil {
		fmt.Println("failed to find budget", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	category, err := gorm.G[schema.Category](s.db).Where("slug = ?", categorySlug).First(ctx)
	if err != nil {
		fmt.Println("failed to find category", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	var lastThreePeriodsTotal float64
	var lastPeriodTotal float64
	var lastWeekTotal float64

	lastThreePeriods := utils.FindPreviousBudgetPeriods(budget.PeriodStart, 3)
	for _, period := range lastThreePeriods {
		transactions, err := GetBudgetPostTransactions(ctx, s.db, user.ID, categorySlug, period.Start, period.End)
		if err != nil {
			fmt.Println("failed to find transactions", err)
			s.writeError(w, http.StatusInternalServerError, err)
			return
		}

		_, expenses := CalculateBudgetPostUsageOverTransactions(transactions)
		lastThreePeriodsTotal += expenses
	}

	lastPeriod := utils.FindPreviousBudgetPeriods(budget.PeriodStart, 1)

	{
		period := lastPeriod[0]

		transactions, err := GetBudgetPostTransactions(ctx, s.db, user.ID, categorySlug, period.Start, period.End)
		if err != nil {
			fmt.Println("failed to find transactions", err)
			s.writeError(w, http.StatusInternalServerError, err)
			return
		}

		_, expenses := CalculateBudgetPostUsageOverTransactions(transactions)
		lastPeriodTotal = expenses
	}

	{
		transactions, err := GetBudgetPostTransactions(ctx, s.db, user.ID, categorySlug, time.Now().Add(-24*time.Hour*7), time.Now())
		if err != nil {
			fmt.Println("failed to find transactions", err)
			s.writeError(w, http.StatusInternalServerError, err)
			return
		}

		_, expenses := CalculateBudgetPostUsageOverTransactions(transactions)
		lastWeekTotal = expenses
	}

	post, _ := gorm.G[*schema.BudgetPost](s.db).Where("budget_id = ? AND category_slug = ?", budgetID, categorySlug).First(ctx)

	data := AddBudgetPostResponse{
		Budget:     budget,
		Category:   category,
		BudgetPost: post,
		Averages: BudgetPostAverages{
			LastThreePeriods: lastThreePeriodsTotal / 3,
			LastPeriod:       lastPeriodTotal,
			LastWeek:         lastWeekTotal,
		},
	}

	err = Templates.ExecuteTemplate(w, "add_budget_post", data)
	if err != nil {
		panic(err)
	}
	return
}

func (s *Bekk) BudgetPost(w http.ResponseWriter, r *http.Request) {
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
	id := r.PathValue("id")

	budgetPost, err := gorm.G[schema.BudgetPost](s.db).
		Where("id = ? ", id).
		Preload("Budget", nil).
		First(ctx)
	if err != nil {
		fmt.Println("failed to find budget post", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	transactions, err := GetBudgetPostTransactions(ctx, s.db, user.ID, budgetPost.CategorySlug, budgetPost.Budget.ActualPeriodStart, budgetPost.Budget.ActualPeriodEnd)
	if err != nil {
		fmt.Println("failed to find transactions", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	inAmount, outAmount := CalculateBudgetPostUsageOverTransactions(transactions)

	data := BudgetPostResponse{
		BudgetPost:   budgetPost,
		Transactions: transactions,
		InAmount:     inAmount,
		OutAmount:    outAmount,
		TotalAmount:  inAmount - outAmount,
	}

	err = Templates.ExecuteTemplate(w, "budget_post", data)
	if err != nil {
		panic(err)
	}
}
