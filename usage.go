package bekk

import (
	"context"
	"math"
	"time"

	"bekk/internal/schema"

	"gorm.io/gorm"
)

func GetBudgetPostTransactions(ctx context.Context, g *gorm.DB, userId string, categorySlug string, periodStart, periodEnd time.Time) ([]schema.Transaction, error) {
	var transactions []schema.Transaction

	err := g.
		WithContext(ctx).
		Model(&schema.Transaction{}).
		Where(`
		EXISTS (
			SELECT 1
			FROM category_guesses cg
			JOIN categories c ON c.id = cg.category_id
			WHERE cg.transaction_id = transactions.id
			AND cg.confidence = (
				SELECT MAX(cg2.confidence)
				FROM category_guesses cg2
				WHERE cg2.transaction_id = transactions.id
			)
			AND c.slug = ?
		)
	`, categorySlug).
		Where("transactions.timestamp >= ?", periodStart).
		Where("transactions.timestamp <= ?", periodEnd).
		Where("user_id = ?", userId).
		Preload("CategoryGuesses.Category").
		Preload("Account").
		Order("timestamp DESC").
		Find(&transactions).Error

	return transactions, err
}

func CalculateBudgetPostUsageOverTransactions(transactions []schema.Transaction) (float64, float64) {
	var income float64
	var expenses float64

	for _, transaction := range transactions {
		switch transaction.Direction {
		case schema.In:
			income += transaction.Amount
		case schema.Out:
			expenses += math.Abs(transaction.Amount)
		case schema.Internal:
		default:
		}
	}

	return income, expenses
}

func CalculateBudgetPostUsage(ctx context.Context, g *gorm.DB, userId string, periodStart, periodEnd time.Time, categorySlug string) (float64, float64, error) {
	transactions, err := GetBudgetPostTransactions(ctx, g, userId, categorySlug, periodStart, periodEnd)
	if err != nil {
		return 0, 0, err
	}

	sumIn, sumOut := CalculateBudgetPostUsageOverTransactions(transactions)

	return sumIn, sumOut, nil
}

func CalculateTotalPeriodUsage(ctx context.Context, g *gorm.DB, userId string, start time.Time, end time.Time) (float64, float64, error) {
	transactions, err := gorm.G[schema.Transaction](g).
		Where("transactions.timestamp >= ?", start).
		Where("transactions.timestamp <= ?", end).
		Where("user_id = ?", userId).
		Find(ctx)
	if err != nil {
		return 0, 0, err
	}

	income, expenses := CalculateBudgetPostUsageOverTransactions(transactions)

	return income, expenses, nil
}

func CalculateTotalBudget(ctx context.Context, g *gorm.DB, b schema.Budget) (float64, error) {
	posts, err := gorm.G[schema.BudgetPost](g).
		Where("budget_id = ?", b.ID).Find(ctx)
	if err != nil {
		return 0, nil
	}

	var sum float64
	for _, post := range posts {
		sum += post.Amount
	}

	return sum, nil
}
