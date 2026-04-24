package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"ljwm"
	"ljwm/internal/schema"
	"ljwm/sparebank1"

	"github.com/google/uuid"
	"github.com/joho/godotenv"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func syncAccounts(
	ctx context.Context,
	db *gorm.DB,
	user schema.User,
	accessToken string,
) ([]*schema.Account, error) {
	sbankAccounts, err := sparebank1.GetAccounts(
		ctx,
		sparebank1.WithAccessToken(accessToken),
	)
	if err != nil {
		return nil, err
	}

	accounts := make([]*schema.Account, 0, len(sbankAccounts))

	err = db.Transaction(func(tx *gorm.DB) error {
		for _, sbankAccount := range sbankAccounts {

			// --- determine account type ---
			var typ schema.AccountType
			switch {
			case sbankAccount.CreditCardCreditLimit > 0:
				typ = schema.AccountTypeCreditCard
			case sbankAccount.AccountProperties.IsSavingsAccount:
				typ = schema.AccountTypeSavings
			default:
				typ = schema.AccountTypeChecking
			}

			// --- build incoming model ---
			incoming := schema.Account{
				Name:          sbankAccount.Name,
				AccountNumber: sbankAccount.AccountNumber,
				Key:           sbankAccount.Key,
				Balance:       sbankAccount.Balance,
				UserID:        user.ID,
				CreditLimit:   sbankAccount.CreditCardCreditLimit,
				Type:          typ,
			}

			existing, err := gorm.G[schema.Account](tx).
				Where("key = ?", sbankAccount.Key).
				First(ctx)
			if err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					// --- create ---
					incoming.ID = uuid.NewString()

					if err := gorm.G[schema.Account](tx).
						Create(ctx, &incoming); err != nil {
						return err
					}

					accounts = append(accounts, &incoming)
					continue
				}

				// real error → abort transaction
				return err
			}

			if _, err := gorm.G[schema.Account](tx).
				Where("id = ?", existing.ID).
				Updates(ctx, incoming); err != nil {
				return err
			}

			// keep ID stable
			incoming.ID = existing.ID
			accounts = append(accounts, &incoming)
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return accounts, nil
}

func syncCategories(ctx context.Context, g *gorm.DB, transactionId string, transaction sparebank1.TransactionWrapper) ([]schema.CategoryGuess, error) {
	guesses := make([]schema.CategoryGuess, 0, len(transaction.Categories))

	err := g.Transaction(func(tx *gorm.DB) error {
		for _, sparebank1Guess := range transaction.Categories {
			existing, err := gorm.G[schema.Category](tx).
				Where("slug = ? AND sub_slug = ?", sparebank1Guess.Main, sparebank1Guess.Sub).
				First(ctx)
			if err != nil {
				if !errors.Is(err, gorm.ErrRecordNotFound) {
					return err
				}
				category := schema.Category{
					ID:            uuid.NewString(),
					PrettyName:    sparebank1Guess.MainI18n,
					Slug:          sparebank1Guess.Main,
					SubSlug:       sparebank1Guess.Sub,
					SubPrettyName: sparebank1Guess.SubI18n,
				}

				if err := gorm.G[schema.Category](tx).
					Create(ctx, &category); err != nil {
					return err
				}

				existing = category

			}

			categoryGuess := &schema.CategoryGuess{
				ID:            uuid.NewString(),
				Confidence:    sparebank1Guess.Confidence,
				CategoryID:    existing.ID,
				TransactionID: transactionId,
			}

			if err := gorm.G[schema.CategoryGuess](tx).
				Create(ctx, categoryGuess); err != nil {
				return err
			}

			guesses = append(guesses, *categoryGuess)

		}

		return nil
	})

	return guesses, err
}

func syncTransactions(ctx context.Context, g *gorm.DB, account schema.Account, accessToken string) ([]*schema.Transaction, error) {
	sbankTransactions, err := sparebank1.GetTransactions(ctx, account.Key, sparebank1.WithAccessToken(accessToken))
	if err != nil {
		return nil, err
	}

	// bytes, _ := json.Marshal(sbankTransactions)

	// fmt.Println(string(bytes))
	// panic("he")

	transactions := make([]*schema.Transaction, 0, len(sbankTransactions))

	loc, err := time.LoadLocation("Europe/Oslo")
	if err != nil {
		return nil, err
	}

	err = g.Transaction(func(tx *gorm.DB) error {
		for _, sbankTransaction := range sbankTransactions {
			fingerprint := sparebank1.TransactionFingerprint(sbankTransaction.Transaction)

			origin, err := json.Marshal(sbankTransaction)
			if err != nil {
				panic(err)
				continue
			}

			// --- classify type ---
			var typ schema.TransactionType
			var dir schema.Direction
			switch sbankTransaction.Transaction.TypeCode {
			case "R_714", "R_068", "R_709", "R_710", "K_0044", "R_943", "K_044", "R_946", "R_151":
				dir = schema.Out

				typ = schema.DebitCard
			case "R_561", "PAYCTDOMOUPKID", "PAYCTDOMOUPME", "R_156":
				dir = schema.Out

				typ = schema.OutgoingTransfer
			case "R_531", "R_014", "R_200", "R_260", "R_739", "K_0052", "PAYCTTRADOMTNP":
				dir = schema.Internal

				typ = schema.InternalTransfer
			case "R_752":
				dir = schema.Out

				typ = schema.Interest
			case "K_0047":
				dir = schema.Internal

				typ = schema.Payment
			case "K_0055", "R_760":
				dir = schema.Out

				typ = schema.Fee
			case "K_0051", "R_197", "R_960", "R_013", "R_351":
				dir = schema.In

				typ = schema.IncomingTransfer
			default:
				bytes, _ := json.Marshal(sbankTransaction)
				return fmt.Errorf("unknown transaction type: %s", string(bytes))
			}

			ts := int64(sbankTransaction.Transaction.Date)
			t := time.UnixMilli(ts).UTC().In(loc)

			id := uuid.NewString()

			categories, err := syncCategories(ctx, tx, id, *sbankTransaction)
			if err != nil {
				return err
			}

			incoming := schema.Transaction{
				ID:              id,
				Fingerprint:     fingerprint,
				Amount:          sbankTransaction.Transaction.Amount,
				CurrencyCode:    sbankTransaction.Transaction.CurrencyCode,
				AccountID:       account.ID,
				Type:            typ,
				Direction:       dir,
				Description:     sbankTransaction.Transaction.Description,
				CategoryGuesses: categories,
				Origin:          string(origin),
				Timestamp:       t,
			}

			// --- insert with conflict handling ---
			result := tx.
				Clauses(clause.OnConflict{
					Columns:   []clause.Column{{Name: "fingerprint"}},
					DoNothing: true,
				}).
				Create(&incoming)

			if result.Error != nil {
				return result.Error
			}

			// Only append if actually inserted
			if result.RowsAffected > 0 {
				transactions = append(transactions, &incoming)
			}
		}

		return nil
	})

	return transactions, err
}

func main() {
	ctx := context.Background()

	err := godotenv.Load()
	if err != nil {
		log.Fatal("Error loading .env file")
	}

	g, err := gorm.Open(sqlite.Open("test.db"))
	if err != nil {
		panic(err)
	}

	_ = g.AutoMigrate(schema.Session{}, schema.User{}, schema.AccessToken{}, schema.RefreshToken{}, schema.CategoryGuess{}, schema.Category{}, schema.Budget{}, schema.BudgetPost{})

	s := ljwm.NewServer(g, os.Getenv("FIN_INST"), os.Getenv("REDIRECT_URI"), os.Getenv("CLIENT_ID"), os.Getenv("CLIENT_SECRET"))

	users, err := gorm.G[schema.User](g).Find(ctx)
	if err != nil {
		panic(err)
	}

	for _, user := range users {
		if user.Email == "linusen.a@gmail.com" {
			continue
		}

		accessToken, err := s.GetAccessToken(ctx, g, user)
		if err != nil {
			panic(err)
		}

		accounts, err := syncAccounts(ctx, g, user, accessToken)
		if err != nil {
			panic(err)
		}

		for _, account := range accounts {
			_, err = syncTransactions(ctx, g, *account, accessToken)
			if err != nil {
				panic(err)
			}
		}

		_ = accounts

	}
}
