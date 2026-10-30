package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Address      string
	DatabaseURL  string
	DatabaseHost string
	DatabaseName string
	JWTSecret    string
	JWTTTL       time.Duration
}

func value(key, fallback string) string {
	if current, ok := os.LookupEnv(key); ok {
		return current
	}
	return fallback
}

func port(key, fallback string) (string, error) {
	input := value(key, fallback)
	number, err := strconv.Atoi(input)
	if err != nil || number < 1 || number > 65535 {
		return "", fmt.Errorf("%s must be an integer between 1 and 65535", key)
	}
	return strconv.Itoa(number), nil
}

func Load() (Config, error) {
	var result Config
	httpPort, err := port("PORT", "8080")
	if err != nil {
		return result, err
	}
	dbPort, err := port("DB_PORT", "5434")
	if err != nil {
		return result, err
	}
	host := value("HOST", "127.0.0.1")
	dbHost := value("DB_HOST", "127.0.0.1")
	user := value("POSTGRES_USER", "incident_user")
	database := value("POSTGRES_DB", "incident_db")
	password := os.Getenv("POSTGRES_PASSWORD")
	if strings.TrimSpace(password) == "" || strings.HasPrefix(password, "replace-with-") {
		return result, fmt.Errorf("set POSTGRES_PASSWORD in .env")
	}
	for key, input := range map[string]string{"HOST": host, "DB_HOST": dbHost, "POSTGRES_USER": user, "POSTGRES_DB": database} {
		if strings.TrimSpace(input) == "" {
			return result, fmt.Errorf("%s must not be empty", key)
		}
	}
	secret := os.Getenv("JWT_SECRET")
	if len(strings.TrimSpace(secret)) < 32 || strings.HasPrefix(secret, "replace-with-") {
		return result, fmt.Errorf("JWT_SECRET must contain at least 32 bytes of a private random value")
	}
	ttl, err := time.ParseDuration(value("JWT_TTL", "24h"))
	if err != nil || ttl < time.Minute || ttl > 7*24*time.Hour {
		return result, fmt.Errorf("JWT_TTL must be between 1m and 168h")
	}
	sslmode := value("DB_SSLMODE", "disable")
	if sslmode != "disable" && sslmode != "require" && sslmode != "verify-ca" && sslmode != "verify-full" {
		return result, fmt.Errorf("DB_SSLMODE must be disable, require, verify-ca or verify-full")
	}
	dsn := url.URL{Scheme: "postgres", User: url.UserPassword(user, password), Host: net.JoinHostPort(dbHost, dbPort), Path: "/" + database}
	query := dsn.Query()
	query.Set("sslmode", sslmode)
	query.Set("connect_timeout", "5")
	dsn.RawQuery = query.Encode()
	return Config{
		Address:      net.JoinHostPort(host, httpPort),
		DatabaseURL:  dsn.String(),
		DatabaseHost: net.JoinHostPort(dbHost, dbPort),
		DatabaseName: database,
		JWTSecret:    secret,
		JWTTTL:       ttl,
	}, nil
}
