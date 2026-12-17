// Package devconfig resolves runtime configuration for local development, tests, and production deployments.
package devconfig

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// AppEnv validates and returns APP_ENV ("development" when unset).
func AppEnv() (string, error) {
	env := strings.TrimSpace(os.Getenv("APP_ENV"))
	switch env {
	case "", "development":
		return "development", nil
	case "test", "production":
		return env, nil
	default:
		return "", fmt.Errorf("unsupported APP_ENV %q; expected development, test, or production", env)
	}
}

// IsProduction reports whether APP_ENV is explicitly set to "production".
func IsProduction() bool {
	return strings.TrimSpace(os.Getenv("APP_ENV")) == "production"
}

// DatabaseURL resolves DATABASE_URL (enforcing TLS by default for non-loopback hosts)
// or falls back to local POSTGRES_PASSWORD in development/test.
func DatabaseURL() (string, error) {
	env, err := AppEnv()
	if err != nil {
		return "", err
	}
	if raw := strings.TrimSpace(os.Getenv("DATABASE_URL")); raw != "" {
		return normalizeDatabaseURL(raw)
	}
	if env == "production" {
		return "", fmt.Errorf("DATABASE_URL is required when APP_ENV=production")
	}
	password := os.Getenv("POSTGRES_PASSWORD")
	if password == "" {
		return "", fmt.Errorf("POSTGRES_PASSWORD is missing; set DATABASE_URL or load the root .env.local")
	}
	dsn := &url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword("yingxiang", password),
		Host:     "127.0.0.1:15432",
		Path:     "/yingxiang",
		RawQuery: "sslmode=disable",
	}
	return dsn.String(), nil
}

func normalizeDatabaseURL(raw string) (string, error) {
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") || parsed.Host == "" {
		return "", fmt.Errorf("DATABASE_URL must be a valid postgres:// or postgresql:// connection URI")
	}
	query := parsed.Query()
	if strings.TrimSpace(query.Get("sslmode")) == "" && !isLoopbackHost(parsed.Hostname()) {
		query.Set("sslmode", "require")
		parsed.RawQuery = query.Encode()
	}
	return parsed.String(), nil
}

func isLoopbackHost(host string) bool {
	h := strings.TrimSpace(strings.ToLower(host))
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// ListenAddr resolves LISTEN_ADDR, or 0.0.0.0:$PORT when PORT/production is active,
// preserving 127.0.0.1:8081 for local development.
func ListenAddr() string {
	if explicit := strings.TrimSpace(os.Getenv("LISTEN_ADDR")); explicit != "" {
		return explicit
	}
	host := strings.TrimSpace(os.Getenv("HOST"))
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port != "" {
		if host == "" {
			host = "0.0.0.0"
		}
		return net.JoinHostPort(host, port)
	}
	if IsProduction() {
		if host == "" {
			host = "0.0.0.0"
		}
		return net.JoinHostPort(host, "8081")
	}
	if host == "" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, "8081")
}

// AllowedOrigins resolves PUBLIC_ORIGIN (comma-separated) or RENDER_EXTERNAL_URL.
// In production at least one explicit origin is required; local dev defaults to http://127.0.0.1:4173.
func AllowedOrigins() ([]string, error) {
	env, err := AppEnv()
	if err != nil {
		return nil, err
	}
	raw := strings.TrimSpace(os.Getenv("PUBLIC_ORIGIN"))
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("RENDER_EXTERNAL_URL"))
	}
	if raw == "" {
		if env == "production" {
			return nil, fmt.Errorf("PUBLIC_ORIGIN (or RENDER_EXTERNAL_URL) is required when APP_ENV=production")
		}
		return []string{"http://127.0.0.1:4173"}, nil
	}
	parts := strings.Split(raw, ",")
	origins := make([]string, 0, len(parts))
	seen := map[string]bool{}
	for _, part := range parts {
		candidate := strings.TrimRight(strings.TrimSpace(part), "/")
		if candidate == "" {
			continue
		}
		u, parseErr := url.Parse(candidate)
		if parseErr != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
			return nil, fmt.Errorf("invalid origin %q in PUBLIC_ORIGIN; expected scheme://host[:port]", part)
		}
		if env == "production" && u.Scheme != "https" && !isLoopbackHost(u.Hostname()) {
			return nil, fmt.Errorf("production PUBLIC_ORIGIN %q must use https:// (except loopback testing)", candidate)
		}
		norm := u.Scheme + "://" + u.Host
		if !seen[norm] {
			seen[norm] = true
			origins = append(origins, norm)
		}
	}
	if len(origins) == 0 {
		return nil, fmt.Errorf("PUBLIC_ORIGIN did not contain any valid origin")
	}
	return origins, nil
}

// AutoMigrate reports whether the API server should automatically apply embedded SQL migrations on boot.
func AutoMigrate() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("AUTO_MIGRATE"))) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return IsProduction() || strings.TrimSpace(os.Getenv("RENDER")) != ""
	}
}

// BcryptCost parses BCRYPT_COST (bounded 10..14), returning 0 to use the identity package default (12) when unset.
func BcryptCost() int {
	raw := strings.TrimSpace(os.Getenv("BCRYPT_COST"))
	if raw == "" {
		return 0
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0
	}
	if v < 10 {
		return 10
	}
	if v > 14 {
		return 14
	}
	return v
}

// RegistrationEnabled reports whether self-service account registration is open (default true).
func RegistrationEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("REGISTRATION_ENABLED"))) {
	case "0", "false", "no", "off":
		return false
	default:
		return true
	}
}
