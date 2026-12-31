package config

import (
	"errors"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL string
	Host        string
	Port        string
	Origins     []string
}

func Load() (Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, errors.New("cannot load .env: check file permissions and syntax")
	}
	c := Config{
		DatabaseURL: strings.TrimSpace(os.Getenv("SUPABASE_DB_URL")),
		Host:        strings.TrimSpace(os.Getenv("HOST")),
		Port:        strings.TrimSpace(os.Getenv("PORT")),
	}
	if c.Host == "" {
		c.Host = "127.0.0.1"
	}
	if c.Port == "" {
		c.Port = "8080"
	}
	for _, origin := range strings.Split(os.Getenv("CORS_ORIGINS"), ",") {
		if origin = strings.TrimSpace(origin); origin != "" {
			c.Origins = append(c.Origins, strings.TrimSuffix(origin, "/"))
		}
	}
	if len(c.Origins) == 0 {
		c.Origins = []string{
			"https://system-request-maka-v2.vercel.app",
			"http://localhost:5173",
			"http://127.0.0.1:5173",
		}
	}
	return c, nil
}
