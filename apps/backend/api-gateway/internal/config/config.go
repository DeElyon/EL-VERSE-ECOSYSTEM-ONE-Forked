package config

import (
	"os"
)

type Config struct {
	Port           string
	JWTSecret      string
	AllowedOrigins string
}

func LoadConfig() *Config {
	port := os.Getenv("PORT")
	if port == "" {
		port = "10000"
	}
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		jwtSecret = os.Getenv("SUPABASE_JWT_SECRET")
	}
	allowedOrigins := os.Getenv("ALLOWED_ORIGINS")
	if allowedOrigins == "" {
		allowedOrigins = "https://elcoders.elverse.com,https://portal.elcoders.elverse.com,https://dev.elcoders.elverse.com,https://elspace.elverse.com"
	}
	return &Config{
		Port:           port,
		JWTSecret:      jwtSecret,
		AllowedOrigins: allowedOrigins,
	}
}
