package bekk

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"time"

	"bekk/internal/schema"
	"bekk/utils"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Usage struct {
	InAmount    float64
	OutAmount   float64
	TotalAmount float64
}

type BudgedetCategory struct {
	BudgetPost schema.BudgetPost
	Category   schema.Category
	Usage      Usage
}

type BudgetResponse struct {
	Budget               schema.Budget
	User                 schema.User
	Income               float64
	Expenses             float64
	Result               float64
	BudgedetSpending     float64
	UnbudgedetCategories []schema.Category
	BudgedetCategories   []BudgedetCategory
}

type BudgetPageResponse struct {
	User        schema.User
	LastBudgets []BudgetBucket
}

func (s *Bekk) getCreateBudgetPage(w http.ResponseWriter, r *http.Request) {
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

	budgets, err := gorm.G[schema.Budget](s.db).
		Where("user_id = ?", user.ID).
		Order("actual_period_start DESC").
		Limit(3).
		Find(ctx)
	if err != nil {
		fmt.Println("failed to get accounts", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	buckets, err := s.fillBudgetBuckets(ctx, budgets)
	if err != nil {
		fmt.Println("failed to get buckets", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	data := BudgetPageResponse{
		User:        user,
		LastBudgets: buckets,
	}

	Templates.ExecuteTemplate(w, "create_budget", data)
}

func (s *Bekk) CreateBudget(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		s.getCreateBudgetPage(w, r)
		return
	}

	if r.Method != "POST" {
		w.WriteHeader(http.StatusNotFound)
		return
	}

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

	name := r.FormValue("name")
	startStr := r.FormValue("period_start")
	endStr := r.FormValue("period_end")

	start, err := time.Parse("2006-01-02", startStr)
	if err != nil {
		fmt.Println("failed to parse time", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	end, err := time.Parse("2006-01-02", endStr)
	if err != nil {
		fmt.Println("failed to parse time", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	actualStart := utils.FindClosestBusinessDay(start)
	actualEnd := utils.FindClosestBusinessDay(end)

	budget := schema.Budget{
		ID:                uuid.NewString(),
		Name:              name,
		ActualPeriodStart: actualStart,
		ActualPeriodEnd:   actualEnd,
		PeriodStart:       start,
		PeriodEnd:         end,
		UserID:            user.ID,
	}

	err = gorm.G[schema.Budget](s.db).Create(ctx, &budget)
	if err != nil {
		fmt.Println("failed to create budget", err)
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	w.WriteHeader(http.StatusSeeOther)
	w.Header().Set("Location", fmt.Sprintf("/budgets/%s", budget.ID))
}

func (s *Bekk) Budget(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	// Get user
	userID, err := GetSession(r, s.db)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	user, err := gorm.G[schema.User](s.db).
		Where("id = ?", userID).
		First(ctx)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	budgetID := r.PathValue("budget_id")

	// 🔒 Ensure ownership
	budget, err := gorm.G[schema.Budget](s.db).
		Where("id = ? AND user_id = ?", budgetID, user.ID).
		First(ctx)
	if err != nil {
		s.writeError(w, http.StatusNotFound, err)
		return
	}

	// Budget posts
	budgetPosts, err := gorm.G[schema.BudgetPost](s.db).
		Where("budget_id = ?", budget.ID).
		Preload("Budget", nil).
		Find(ctx)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	// Categories
	categories, err := gorm.G[schema.Category](s.db).
		Find(ctx)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	// Unique categories by slug
	categoryMap := make(map[string]schema.Category)
	for _, c := range categories {
		categoryMap[c.Slug] = c
	}

	// Aggregate usage per slug
	usedAmounts := make(map[string]Usage)
	budgetPostMap := make(map[string]schema.BudgetPost)

	income, expenses, err := CalculateTotalPeriodUsage(ctx, s.db, user.ID, budget.ActualPeriodStart, budget.ActualPeriodEnd)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	for _, p := range budgetPosts {
		inAmount, outAmount, err := CalculateBudgetPostUsage(ctx, s.db, user.ID, p.Budget.ActualPeriodStart, p.Budget.ActualPeriodEnd, p.CategorySlug)
		if err != nil {
			fmt.Println("could not calculate budget post usage", err)
			s.writeError(w, http.StatusInternalServerError, err)
			return
		}

		usedAmounts[p.CategorySlug] = Usage{
			InAmount:    inAmount,
			OutAmount:   outAmount,
			TotalAmount: inAmount - outAmount,
		}

		// keep first post as representative
		if _, exists := budgetPostMap[p.CategorySlug]; !exists {
			budgetPostMap[p.CategorySlug] = p
		}
	}

	var unBudgetedCategories []schema.Category
	var budgetedCategories []BudgedetCategory

	var budgedetAmount float64

	for slug, c := range categoryMap {
		if usage, ok := usedAmounts[slug]; ok {
			budgetedCategories = append(budgetedCategories, BudgedetCategory{
				BudgetPost: budgetPostMap[slug],
				Category:   c,
				Usage:      usage,
			})
			budgedetAmount += budgetPostMap[slug].Amount
		} else {
			unBudgetedCategories = append(unBudgetedCategories, c)
		}
	}

	// Stable ordering
	sort.Slice(budgetedCategories, func(i, j int) bool {
		return budgetedCategories[i].Category.PrettyName < budgetedCategories[j].Category.PrettyName
	})

	sort.Slice(unBudgetedCategories, func(i, j int) bool {
		return unBudgetedCategories[i].PrettyName < unBudgetedCategories[j].PrettyName
	})

	data := BudgetResponse{
		User:                 user,
		Budget:               budget,
		UnbudgedetCategories: unBudgetedCategories,
		BudgedetCategories:   budgetedCategories,
		Income:               income,
		Expenses:             expenses,
		Result:               income - expenses,
		BudgedetSpending:     budgedetAmount,
	}

	if err := Templates.ExecuteTemplate(w, "budget", data); err != nil {
		fmt.Println(err)

		s.writeError(w, http.StatusInternalServerError, err)
	}
}
