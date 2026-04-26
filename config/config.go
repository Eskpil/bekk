package config

import (
	"os"

	"gopkg.in/yaml.v2"
)

type Config struct {
	RedirectURL  string        `json:"redirect_url" yaml:"redirect_url"`
	DB           string        `json:"db" yaml:"db"`
	OauthClients []OauthConfig `json:"clients" yaml:"clients"`
}

func loadConfigFrom(path string) *Config {
	contents, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}

	cfg := new(Config)
	if err := yaml.Unmarshal(contents, cfg); err != nil {
		panic(err)
	}

	return cfg
}

func Autoload() *Config {
	env := os.Getenv("BEKK_CONFIG")
	if env != "" {
		return loadConfigFrom(env)
	}

	return loadConfigFrom("bekk.yml")
}
