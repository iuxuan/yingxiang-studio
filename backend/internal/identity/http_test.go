package identity

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/iuxuan/yingxiang-studio/backend/internal/devconfig"
	"github.com/iuxuan/yingxiang-studio/backend/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

type brokenStore struct{}

func (brokenStore) FindAccount(context.Context, string) (Account, error) {
	return Account{}, errors.New("db offline")
}
func (brokenStore) FindSession(context.Context, string) (Session, error) {
	return Session{}, errors.New("db offline")
}
func (brokenStore) CreateSession(context.Context, Session) error { return errors.New("db offline") }
func (brokenStore) Rotate(context.Context, string, Session, *Account) error {
	return errors.New("db offline")
}

func invoke(router http.Handler, method, path, body, origin, csrf string, cookie *http.Cookie) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if origin != "" {
		request.Header.Set("Origin", origin)
	}
	if csrf != "" {
		request.Header.Set("X-XSRF-TOKEN", csrf)
	}
	if cookie != nil {
		request.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}
func requireStatus(t *testing.T, response *httptest.ResponseRecorder, status int) {
	t.Helper()
	if response.Code != status {
		t.Fatalf("got %d want %d: %s", response.Code, status, response.Body.String())
	}
}
func parseSession(t *testing.T, response *httptest.ResponseRecorder) (sessionResponse, *http.Cookie) {
	t.Helper()
	requireStatus(t, response, 200)
	var session sessionResponse
	if err := json.Unmarshal(response.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == CookieName {
			return session, cookie
		}
	}
	t.Fatal("session cookie missing")
	return session, nil
}
func TestGuardsAndUnavailableStore(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, err := NewHandler(brokenStore{}, Options{Origin: "http://127.0.0.1:4173", Cost: bcrypt.MinCost})
	if err != nil {
		t.Fatal(err)
	}
	router := h.Router()
	for _, origin := range []string{"", "http://evil.example", "null"} {
		requireStatus(t, invoke(router, "POST", "/api/auth/login", "{}", origin, "", nil), 403)
	}
	requireStatus(t, invoke(router, "GET", "/api/auth/session", "", "http://evil.example", "", nil), 403)
	requireStatus(t, invoke(router, "GET", "/api/auth/session", "", "", "", nil), 503)
	requireStatus(t, invoke(router, "POST", "/api/auth/logout", "{}", h.origin, "wrong", &http.Cookie{Name: CookieName, Value: strings.Repeat("a", 43)}), 503)
}

func TestGenerationRouteDeadlines(t *testing.T) {
	h, err := NewHandler(brokenStore{}, Options{Cost: bcrypt.MinCost})
	if err != nil {
		t.Fatal(err)
	}
	router := h.Router()
	for _, route := range []struct {
		path    string
		timeout time.Duration
	}{
		{"/api/storyboard-plans", 50 * time.Second},
		{"/api/panel-images", 125 * time.Second},
		{"/api/projects", 5 * time.Second},
	} {
		router.POST(route.path, func(c *gin.Context) {
			deadline, ok := c.Request.Context().Deadline()
			if remaining := time.Until(deadline); !ok || remaining > route.timeout || remaining < route.timeout-time.Second {
				t.Errorf("%s deadline remaining %v, want about %v", route.path, remaining, route.timeout)
			}
			c.Status(http.StatusNoContent)
		})
		requireStatus(t, invoke(router, http.MethodPost, route.path, "", "", "", nil), http.StatusNoContent)
	}
}

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn, err := devconfig.DatabaseURL()
	if err != nil {
		t.Skip("set POSTGRES_PASSWORD for the real PostgreSQL integration test")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("cannot initialize local test database")
	}
	schema := "identity_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		admin.Close()
		t.Fatal("local test PostgreSQL is unavailable")
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close(); _, _ = admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); admin.Close() })
	up := strings.Split(migrations.IdentitySQL, "-- +goose Down")[0]
	if _, err = pool.Exec(ctx, up); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestPostgresAuthenticationLifecycle(t *testing.T) {
	pool := testPool(t)
	h, err := NewHandler(PostgresStore{Pool: pool}, Options{Origin: "http://127.0.0.1:4173", Cost: bcrypt.MinCost})
	if err != nil {
		t.Fatal(err)
	}
	router := h.Router()
	origin := h.origin
	guest, guestCookie := parseSession(t, invoke(router, "GET", "/api/auth/session", "", "", "", nil))
	if guest.User != nil || len(guest.CSRF) != 43 || len(guestCookie.Value) != 43 || !guestCookie.HttpOnly || guestCookie.SameSite != http.SameSiteStrictMode || guestCookie.Path != "/api" {
		t.Fatal("invalid anonymous session or cookie flags")
	}
	requireStatus(t, invoke(router, "GET", "/api/auth/me", "", "", "", guestCookie), 401)
	credentials := `{"username":"Artist_01","password":"test-password-long-enough"}`
	t.Run("csrf_required_before_register", func(t *testing.T) {
		requireStatus(t, invoke(router, "POST", "/api/auth/register", credentials, origin, "", guestCookie), 403)
	})
	registered, cookie := parseSession(t, invoke(router, "POST", "/api/auth/register", credentials, origin, guest.CSRF, guestCookie))
	if registered.User == nil || registered.User.Username != "artist_01" || cookie.Value == guestCookie.Value || registered.CSRF == guest.CSRF {
		t.Fatal("registration must canonicalize account and rotate session")
	}
	t.Run("registration_stores_password_hash", func(t *testing.T) {
		var hash string
		if err := pool.QueryRow(context.Background(), "SELECT password_hash FROM dev_account WHERE username='artist_01'").Scan(&hash); err != nil {
			t.Fatal(err)
		}
		if hash == "test-password-long-enough" || bcrypt.CompareHashAndPassword([]byte(hash), []byte("test-password-long-enough")) != nil {
			t.Fatal("password was not hashed")
		}
		var exists bool
		if err := pool.QueryRow(context.Background(), "SELECT EXISTS(SELECT 1 FROM dev_session WHERE token_hash=$1)", sessionHash(cookie.Value)).Scan(&exists); err != nil || !exists {
			t.Fatal("token verifier missing")
		}
	})
	t.Run("previous_session_revoked", func(t *testing.T) {
		requireStatus(t, invoke(router, "GET", "/api/auth/me", "", "", "", guestCookie), 401)
	})
	t.Run("new_session_authenticated", func(t *testing.T) { requireStatus(t, invoke(router, "GET", "/api/auth/me", "", "", "", cookie), 200) })
	t.Run("cross_origin_logout_rejected", func(t *testing.T) {
		requireStatus(t, invoke(router, "POST", "/api/auth/logout", "{}", "http://evil.example", registered.CSRF, cookie), 403)
		requireStatus(t, invoke(router, "GET", "/api/auth/me", "", "", "", cookie), 200)
	})
	t.Run("invalid_csrf_cannot_logout", func(t *testing.T) {
		requireStatus(t, invoke(router, "POST", "/api/auth/logout", "{}", origin, "invalid", cookie), 403)
	})
	loggedOut, anonymousCookie := parseSession(t, invoke(router, "POST", "/api/auth/logout", "{}", origin, registered.CSRF, cookie))
	if loggedOut.User != nil {
		t.Fatal("logout response still contains user")
	}
	t.Run("logout_invalidates_old_cookie", func(t *testing.T) { requireStatus(t, invoke(router, "GET", "/api/auth/me", "", "", "", cookie), 401) })
	t.Run("bad_password_does_not_log_in", func(t *testing.T) {
		requireStatus(t, invoke(router, "POST", "/api/auth/login", `{"username":"artist_01","password":"incorrect-password-123"}`, origin, loggedOut.CSRF, anonymousCookie), 401)
		requireStatus(t, invoke(router, "GET", "/api/auth/me", "", "", "", anonymousCookie), 401)
	})
	t.Run("unknown_account_same_failure", func(t *testing.T) {
		requireStatus(t, invoke(router, "POST", "/api/auth/login", `{"username":"unknown_01","password":"incorrect-password-123"}`, origin, loggedOut.CSRF, anonymousCookie), 401)
	})
	t.Run("duplicate_account_transaction_rolls_back", func(t *testing.T) {
		requireStatus(t, invoke(router, "POST", "/api/auth/register", credentials, origin, loggedOut.CSRF, anonymousCookie), 409)
		if _, err := h.store.FindSession(context.Background(), sessionHash(anonymousCookie.Value)); err != nil {
			t.Fatal("duplicate registration destroyed previous session")
		}
	})
	login, newCookie := parseSession(t, invoke(router, "POST", "/api/auth/login", credentials, origin, loggedOut.CSRF, anonymousCookie))
	if login.User == nil || login.User.ID != registered.User.ID {
		t.Fatal("login did not return original account")
	}
	t.Run("sessions_persist_after_handler_restart", func(t *testing.T) {
		restarted, err := NewHandler(PostgresStore{Pool: pool}, Options{Origin: origin, Cost: bcrypt.MinCost})
		if err != nil {
			t.Fatal(err)
		}
		requireStatus(t, invoke(restarted.Router(), "GET", "/api/auth/me", "", "", "", newCookie), 200)
	})
	t.Run("expired_sessions_rejected", func(t *testing.T) {
		_, err := pool.Exec(context.Background(), "UPDATE dev_session SET expires_at=$1 WHERE token_hash=$2", time.Now().Add(-time.Second), sessionHash(newCookie.Value))
		if err != nil {
			t.Fatal(err)
		}
		requireStatus(t, invoke(router, "GET", "/api/auth/me", "", "", "", newCookie), 401)
	})
	guest2, cookie2 := parseSession(t, invoke(router, "GET", "/api/auth/session", "", "", "", nil))
	t.Run("two_users_have_distinct_identity", func(t *testing.T) {
		second, _ := parseSession(t, invoke(router, "POST", "/api/auth/register", `{"username":"artist_02","password":"test-password-long-enough"}`, origin, guest2.CSRF, cookie2))
		if second.User == nil || second.User.ID == registered.User.ID {
			t.Fatal("different accounts share identity")
		}
	})
	guest3, cookie3 := parseSession(t, invoke(router, "GET", "/api/auth/session", "", "", "", nil))
	t.Run("weak_or_long_password_and_unknown_fields_rejected", func(t *testing.T) {
		for _, body := range []string{`{"username":"artist_03","password":"short"}`, `{"username":"artist_03","password":"` + strings.Repeat("a", 73) + `"}`, `{"username":"artist_03","password":"test-password-long-enough","ownerId":"fake"}`} {
			requireStatus(t, invoke(router, "POST", "/api/auth/register", body, origin, guest3.CSRF, cookie3), 400)
		}
	})
	t.Run("session_rotation_is_atomic", func(t *testing.T) {
		_, next := newSession(nil)
		if err := h.store.Rotate(context.Background(), sessionHash(cookie3.Value), next, nil); err != nil {
			t.Fatal(err)
		}
		_, another := newSession(nil)
		if !errors.Is(h.store.Rotate(context.Background(), sessionHash(cookie3.Value), another, nil), ErrNotFound) {
			t.Fatal("old session reused")
		}
	})
}

func TestProductionOriginsSecureCookieAndRegistrationToggle(t *testing.T) {
	pool := testPool(t)
	h, err := NewHandler(PostgresStore{Pool: pool}, Options{
		Origins:      []string{"https://yingxiang-studio.onrender.com", "https://comic.example.com"},
		Cost:         bcrypt.MinCost,
		SecureCookie: true,
		Mode:         "production",
	})
	if err != nil {
		t.Fatal(err)
	}
	router := h.Router()

	health := invoke(router, http.MethodGet, "/api/health", "", "", "", nil)
	requireStatus(t, health, http.StatusOK)
	if !strings.Contains(health.Body.String(), `"production"`) {
		t.Fatalf("expected production mode in /api/health, got %s", health.Body.String())
	}

	guest, guestCookie := parseSession(t, invoke(router, http.MethodGet, "/api/auth/session", "", "https://comic.example.com", "", nil))
	if !guestCookie.Secure || !guestCookie.HttpOnly || guestCookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("expected Secure+HttpOnly+SameSiteStrict cookie in production, got %+v", guestCookie)
	}

	// Both configured origins are accepted; unlisted origins are blocked.
	creds := `{"username":"render_user1","password":"test-password-long-enough"}`
	requireStatus(t, invoke(router, http.MethodPost, "/api/auth/register", creds, "https://other.onrender.com", guest.CSRF, guestCookie), http.StatusForbidden)
	_, authedCookie := parseSession(t, invoke(router, http.MethodPost, "/api/auth/register", creds, "https://comic.example.com", guest.CSRF, guestCookie))
	if !authedCookie.Secure {
		t.Fatal("expected rotated session cookie to preserve Secure=true")
	}

	// Emergency DisableRegistration switch blocks new signups while allowing existing login.
	closedHandler, err := NewHandler(PostgresStore{Pool: pool}, Options{
		Origins:             []string{"https://yingxiang-studio.onrender.com"},
		Cost:                bcrypt.MinCost,
		SecureCookie:        true,
		Mode:                "production",
		DisableRegistration: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	closedRouter := closedHandler.Router()
	g2, c2 := parseSession(t, invoke(closedRouter, http.MethodGet, "/api/auth/session", "", "https://yingxiang-studio.onrender.com", "", nil))
	requireStatus(t, invoke(closedRouter, http.MethodPost, "/api/auth/register", `{"username":"render_user2","password":"test-password-long-enough"}`, "https://yingxiang-studio.onrender.com", g2.CSRF, c2), http.StatusForbidden)
	requireStatus(t, invoke(closedRouter, http.MethodPost, "/api/auth/login", creds, "https://yingxiang-studio.onrender.com", g2.CSRF, c2), http.StatusOK)
}
