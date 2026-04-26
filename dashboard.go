package bekk

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"bekk/internal/schema"

	"gorm.io/gorm"
)

type BudgetBucket struct {
	Income      float64
	Expenses    float64
	Result      float64
	TotalBudget float64

	Budget schema.Budget
}

type DashboardResponse struct {
	Accounts []schema.Account
	Buckets  []BudgetBucket
	User     schema.User
}

type DashboardBudgetsResponse struct {
	Buckets []BudgetBucket
}

func (s *Bekk) fillBudgetBuckets(ctx context.Context, budgets []schema.Budget) ([]BudgetBucket, error) {
	var buckets []BudgetBucket

	for _, budget := range budgets {
		income, expenses, err := CalculateTotalPeriodUsage(ctx, s.db, budget.UserID, budget.ActualPeriodStart, budget.ActualPeriodEnd)
		if err != nil {
			return nil, err
		}

		total, err := CalculateTotalBudget(ctx, s.db, budget)
		if err != nil {
			return nil, err
		}

		bucket := BudgetBucket{
			Income:      income,
			Expenses:    expenses,
			Result:      income - expenses,
			TotalBudget: total,
			Budget:      budget,
		}

		buckets = append(buckets, bucket)
	}

	return buckets, nil
}

func (s *Bekk) Dashboard(w http.ResponseWriter, r *http.Request) {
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

	accounts, err := gorm.G[schema.Account](s.db).Where("user_id = ?", user.ID).Find(ctx)
	if err != nil {
		fmt.Println("failed to get accounts", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	budgets, err := gorm.G[schema.Budget](s.db).
		Where("user_id = ?", user.ID).
		Where("? < actual_period_end", time.Now()).
		Order("actual_period_start DESC").
		Find(ctx)
	if err != nil {
		fmt.Println("failed to get accounts", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	buckets, err := s.fillBudgetBuckets(ctx, budgets)
	if err != nil {
		fmt.Println("failed to get accounts", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	data := DashboardResponse{
		User:     user,
		Buckets:  buckets,
		Accounts: accounts,
	}

	err = Templates.ExecuteTemplate(w, "dashboard", data)
	if err != nil {
		fmt.Println("failed to render template", err)
	}
}

func (s *Bekk) DashboardBudgets(w http.ResponseWriter, r *http.Request) {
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

	showHistory, err := strconv.ParseBool(r.URL.Query().Get("showHistory"))
	if err != nil {
		fmt.Println("failed to parse showHistory", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	query := gorm.G[schema.Budget](s.db).
		Where("user_id = ?", user.ID)

	if !showHistory {
		query = query.Where("? < actual_period_end", time.Now())
	}

	budgets, err := query.
		Order("actual_period_start DESC").
		Find(ctx)
	if err != nil {
		fmt.Println("failed to get budgets", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}
	buckets, err := s.fillBudgetBuckets(ctx, budgets)
	if err != nil {
		fmt.Println("failed to get accounts", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	data := DashboardBudgetsResponse{
		Buckets: buckets,
	}

	err = Templates.ExecuteTemplate(w, "dashboard_budgets_list", data)
	if err != nil {
		panic(err)
	}
}
