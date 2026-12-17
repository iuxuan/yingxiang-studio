package devconfig

import (
	"strings"
	"testing"
)

func TestDatabaseURLResolution(t *testing.T) {
	t.Run("local_dev_fallback_with_postgres_password", func(t *testing.T) {
		t.Setenv("APP_ENV", "development")
		t.Setenv("DATABASE_URL", "")
		t.Setenv("POSTGRES_PASSWORD", "secret-dev-pw")
		dsn, err := DatabaseURL()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.Contains(dsn, "127.0.0.1:15432/yingxiang?sslmode=disable") {
			t.Fatalf("unexpected local dsn: %s", dsn)
		}
	})

	t.Run("production_requires_database_url", func(t *testing.T) {
		t.Setenv("APP_ENV", "production")
		t.Setenv("DATABASE_URL", "")
		t.Setenv("POSTGRES_PASSWORD", "ignored-local-pw")
		if _, err := DatabaseURL(); err == nil {
			t.Fatal("expected error when DATABASE_URL is missing in production")
		}
	})

	t.Run("remote_database_url_defaults_to_sslmode_require", func(t *testing.T) {
		t.Setenv("APP_ENV", "production")
		t.Setenv("DATABASE_URL", "postgresql://neondb_owner:pw@ep-cool-sky.us-east-2.aws.neon.tech/yingxiang")
		dsn, err := DatabaseURL()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.Contains(dsn, "sslmode=require") {
			t.Fatalf("expected sslmode=require on remote DSN, got %s", dsn)
		}
	})

	t.Run("explicit_sslmode_is_preserved", func(t *testing.T) {
		t.Setenv("APP_ENV", "production")
		t.Setenv("DATABASE_URL", "postgres://user:pw@db.example.com:5432/app?sslmode=verify-full")
		dsn, err := DatabaseURL()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.Contains(dsn, "sslmode=verify-full") {
			t.Fatalf("expected sslmode=verify-full preserved, got %s", dsn)
		}
	})

	t.Run("loopback_database_url_does_not_force_ssl", func(t *testing.T) {
		t.Setenv("APP_ENV", "development")
		t.Setenv("DATABASE_URL", "postgres://yingxiang:pw@127.0.0.1:15432/yingxiang")
		dsn, err := DatabaseURL()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if strings.Contains(dsn, "sslmode=require") {
			t.Fatalf("did not expect sslmode=require for loopback, got %s", dsn)
		}
	})

	t.Run("invalid_app_env_rejected", func(t *testing.T) {
		t.Setenv("APP_ENV", "staging-typo")
		t.Setenv("DATABASE_URL", "postgres://user:pw@127.0.0.1:5432/app")
		if _, err := DatabaseURL(); err == nil {
			t.Fatal("expected invalid APP_ENV error")
		}
	})
}

func TestListenAddrAndAllowedOrigins(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("PORT", "")
	t.Setenv("HOST", "")
	t.Setenv("LISTEN_ADDR", "")
	if got := ListenAddr(); got != "127.0.0.1:8081" {
		t.Fatalf("ListenAddr() = %q, want 127.0.0.1:8081", got)
	}

	t.Setenv("PORT", "10000")
	if got := ListenAddr(); got != "0.0.0.0:10000" {
		t.Fatalf("ListenAddr() with PORT = %q, want 0.0.0.0:10000", got)
	}

	t.Setenv("APP_ENV", "production")
	t.Setenv("PUBLIC_ORIGIN", "")
	t.Setenv("RENDER_EXTERNAL_URL", "")
	if _, err := AllowedOrigins(); err == nil {
		t.Fatal("expected error when PUBLIC_ORIGIN and RENDER_EXTERNAL_URL are both missing in production")
	}

	t.Setenv("RENDER_EXTERNAL_URL", "https://yingxiang-studio.onrender.com/")
	origins, err := AllowedOrigins()
	if err != nil || len(origins) != 1 || origins[0] != "https://yingxiang-studio.onrender.com" {
		t.Fatalf("AllowedOrigins() from RENDER_EXTERNAL_URL = %v, err=%v", origins, err)
	}

	t.Setenv("PUBLIC_ORIGIN", "https://comic.example.com/, https://yingxiang-studio.onrender.com")
	origins, err = AllowedOrigins()
	if err != nil || len(origins) != 2 || origins[0] != "https://comic.example.com" {
		t.Fatalf("AllowedOrigins() multi = %v, err=%v", origins, err)
	}

	t.Setenv("PUBLIC_ORIGIN", "http://insecure.example.com")
	if _, err := AllowedOrigins(); err == nil {
		t.Fatal("expected non-https non-loopback origin to be rejected in production")
	}
}
