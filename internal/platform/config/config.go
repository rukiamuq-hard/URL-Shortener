package config

import (
	"os"

	_ "github.com/joho/godotenv/autoload"
)

type Config struct {
	HTTPAddr    string
	PostgresDSN string
	RedisAddr   string
	JWTSecret   string
	JWTTTL      string
}

func Load() *Config {
	return &Config{
		HTTPAddr:    os.Getenv("HTTPAddr"),
		PostgresDSN: os.Getenv("PostgresDSN"),
		RedisAddr:   os.Getenv("RedisAddr"),
		JWTSecret:   os.Getenv("JWTSecret"),
		JWTTTL:      os.Getenv("JWTTTL"),
	}
}
