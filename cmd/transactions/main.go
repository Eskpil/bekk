package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"

	"ljwm"

	"ljwm/internal/schema"
	"ljwm/sparebank1"

	"github.com/joho/godotenv"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func main() {
	ctx := context.Background()

	userId := flag.String("u", "", "User ID")
	accountKey := flag.String("a", "", "Account Key")

	flag.Parse()

	if *userId == "" || *accountKey == "" {
		fmt.Println("Both userId and accountKey are required")
		flag.Usage()
		return
	}

	err := godotenv.Load()
	if err != nil {
		log.Fatal("Error loading .env file")
	}

	g, err := gorm.Open(sqlite.Open("test.db"))
	if err != nil {
		panic(err)
	}

	_ = g.AutoMigrate(schema.Session{}, schema.User{}, schema.AccessToken{}, schema.RefreshToken{}, schema.CategoryGuess{}, schema.Category{})

	s := ljwm.NewServer(g, os.Getenv("CLIENT_ID"), os.Getenv("CLIENT_SECRET"))

	user, err := gorm.G[schema.User](g).Where("id = ?", userId).First(ctx)
	if err != nil {
		panic(err)
		return
	}

	accessToken, err := s.GetAccessToken(ctx, g, user)
	if err != nil {
		panic(err)
	}

	transactions, err := sparebank1.GetTransactions(ctx, *accountKey, sparebank1.WithAccessToken(accessToken))
	if err != nil {
		panic(err)
	}

	_ = transactions
}
