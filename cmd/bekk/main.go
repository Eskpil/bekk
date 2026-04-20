package main

import (
	"fmt"
	"log"
	"net/http"
	"os"

	"ljwm/internal/schema"

	oauth2 "ljwm"

	"github.com/joho/godotenv"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Fatal("Error loading .env file")
	}

	g, err := gorm.Open(sqlite.Open("test.db"))
	if err != nil {
		panic(err)
	}

	_ = g.AutoMigrate(schema.Session{}, schema.User{}, schema.AccessToken{}, schema.RefreshToken{}, schema.CategoryGuess{}, schema.Category{}, schema.Budget{}, schema.BudgetPost{})

	s := oauth2.NewServer(g, os.Getenv("FIN_INST"), os.Getenv("REDIRECT_URI"), os.Getenv("CLIENT_ID"), os.Getenv("CLIENT_SECRET"))

	port := 8090

	err = http.ListenAndServe(fmt.Sprintf(":%v", port), s.NewMux())
	if err != nil {
		panic(err)
	}
}
