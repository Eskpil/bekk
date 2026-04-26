package main

import (
	"fmt"
	"log"
	"net/http"

	"bekk"
	"bekk/config"

	"github.com/joho/godotenv"
)

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Fatal("Error loading .env file")
	}

	cfg := config.Autoload()
	b, err := bekk.NewServer2(*cfg)
	if err != nil {
		panic(err)
	}

	port := 8090

	err = http.ListenAndServe(fmt.Sprintf(":%v", port), b.NewMux())
	if err != nil {
		panic(err)
	}
}
