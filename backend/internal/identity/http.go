package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/time/rate"
)

const CookieName = "yingxiang_dev_session"
const lifetime = 8 * time.Hour

var usernamePattern = regexp.MustCompile(`^[a-z0-9_]{3,32}$`)

type Options struct {
	Origin              string
	Origins             []string
	Cost                int
	SecureCookie        bool
	Mode                string
	DisableRegistration bool
}
type Handler struct {
	store               Store
	origin              string
	allowedOrigins      map[string]bool
	cost                int
	secureCookie        bool
	mode                string
	disableRegistration bool
	dummyHash           []byte
	attempts            *rate.Limiter
	bootstrap           *rate.Limiter
	hashSlots           chan struct{}
}
type sessionResponse struct {
	User *User  `json:"user"`
	CSRF string `json:"csrfToken"`
}
type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func NewHandler(store Store, options Options) (*Handler, error) {
	cost := options.Cost
	if cost == 0 {
		cost = 12
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("dummy-password-no-account"), cost)
	if err != nil {
		return nil, err
	}
	allowed := map[string]bool{}
	primary := strings.TrimRight(strings.TrimSpace(options.Origin), "/")
	if primary != "" {
		allowed[primary] = true
	}
	for _, item := range options.Origins {
		norm := strings.TrimRight(strings.TrimSpace(item), "/")
		if norm == "" {
			continue
		}
		if primary == "" {
			primary = norm
		}
		allowed[norm] = true
	}
	mode := strings.TrimSpace(options.Mode)
	if mode == "" {
		mode = "local-development"
	}
	return &Handler{
		store:               store,
		origin:              primary,
		allowedOrigins:      allowed,
		cost:                cost,
		secureCookie:        options.SecureCookie,
		mode:                mode,
		disableRegistration: options.DisableRegistration,
		dummyHash:           hash,
		attempts:            rate.NewLimiter(rate.Every(3*time.Second), 10),
		bootstrap:           rate.NewLimiter(rate.Every(time.Second), 30),
		hashSlots:           make(chan struct{}, 4),
	}, nil
}
func (h *Handler) allowsOrigin(raw string) bool {
	norm := strings.TrimRight(strings.TrimSpace(raw), "/")
	return norm != "" && h.allowedOrigins[norm]
}
func (h *Handler) Router() *gin.Engine {
	r := gin.New()
	_ = r.SetTrustedProxies(nil)
	r.Use(gin.Recovery(), func(c *gin.Context) {
		isAPI := c.Request.URL.Path == "/api" || strings.HasPrefix(c.Request.URL.Path, "/api/")
		if isAPI {
			c.Header("Cache-Control", "no-store")
		}
		c.Header("X-Content-Type-Options", "nosniff")
		timeout := 5 * time.Second
		if !isAPI {
			timeout = 30 * time.Second
		} else if c.Request.Method == http.MethodPost {
			switch c.FullPath() {
			case "/api/panel-images":
				timeout = 125 * time.Second
			case "/api/storyboard-plans":
				timeout = 50 * time.Second
			case "/api/projects/import":
				timeout = 45 * time.Second
			}
		} else if c.Request.Method == http.MethodGet && c.FullPath() == "/api/projects/:id/backup" {
			timeout = 45 * time.Second
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	})
	r.GET("/api/health", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok", "mode": h.mode}) })
	r.GET("/api/auth/session", h.session)
	r.GET("/api/auth/me", h.me)
	r.POST("/api/auth/register", h.writeGuard(), h.register)
	r.POST("/api/auth/login", h.writeGuard(), h.login)
	r.POST("/api/auth/logout", h.writeGuard(), h.logout)
	return r
}
func fail(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": message})
}
func sessionHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
func randomToken() string {
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		panic("secure random source unavailable")
	}
	return base64.RawURLEncoding.EncodeToString(token)
}
func newSession(user *User) (string, Session) {
	token := randomToken()
	return token, Session{Hash: sessionHash(token), CSRF: randomToken(), User: user, Expires: time.Now().Add(lifetime)}
}
func (h *Handler) setSession(c *gin.Context, token string, session Session) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/api",
		HttpOnly: true,
		Secure:   h.secureCookie,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(lifetime.Seconds()),
		Expires:  session.Expires,
	})
}
func (h *Handler) lookup(c *gin.Context) (Session, error) {
	token, err := c.Cookie(CookieName)
	if err != nil || len(token) != 43 {
		return Session{}, ErrNotFound
	}
	return h.store.FindSession(c.Request.Context(), sessionHash(token))
}
func respond(c *gin.Context, session Session) {
	c.JSON(http.StatusOK, sessionResponse{User: session.User, CSRF: session.CSRF})
}
func (h *Handler) session(c *gin.Context) {
	if origin := c.GetHeader("Origin"); (origin != "" && !h.allowsOrigin(origin)) || c.GetHeader("Sec-Fetch-Site") == "cross-site" {
		fail(c, 403, "请求来源不受支持。")
		return
	}
	session, err := h.lookup(c)
	if err == nil {
		respond(c, session)
		return
	}
	if !errors.Is(err, ErrNotFound) {
		fail(c, 503, "账号服务暂不可用，请稍后重试。")
		return
	}
	if !h.bootstrap.Allow() {
		fail(c, 429, "请求过于频繁，请稍后再试。")
		return
	}
	token, session := newSession(nil)
	if err = h.store.CreateSession(c.Request.Context(), session); err != nil {
		fail(c, 503, "账号服务暂不可用，请稍后重试。")
		return
	}
	h.setSession(c, token, session)
	respond(c, session)
}
func (h *Handler) me(c *gin.Context) {
	session, err := h.lookup(c)
	if errors.Is(err, ErrNotFound) || (err == nil && session.User == nil) {
		fail(c, 401, "请先登录。")
		return
	}
	if err != nil {
		fail(c, 503, "账号服务暂不可用。")
		return
	}
	c.JSON(200, gin.H{"user": session.User})
}
func (h *Handler) writeGuard() gin.HandlerFunc {
	return h.writeGuardFor("application/json", "请使用 JSON 请求。")
}

func (h *Handler) writeGuardFor(contentType, formatError string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !h.allowsOrigin(c.GetHeader("Origin")) || c.GetHeader("Sec-Fetch-Site") == "cross-site" {
			fail(c, 403, "请求来源不受支持。")
			return
		}
		if c.ContentType() != contentType {
			fail(c, 415, formatError)
			return
		}
		session, err := h.lookup(c)
		if errors.Is(err, ErrNotFound) {
			fail(c, 401, "会话已失效，请重新打开登录窗口。")
			return
		}
		if err != nil {
			fail(c, 503, "账号服务暂不可用。")
			return
		}
		if subtle.ConstantTimeCompare([]byte(c.GetHeader("X-XSRF-TOKEN")), []byte(session.CSRF)) != 1 {
			fail(c, 403, "会话校验失败，请重新打开登录窗口。")
			return
		}
		c.Set("session", session)
	}
}
func readCredentials(c *gin.Context) (credentials, bool) {
	var input credentials
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		fail(c, 400, "账号信息格式不正确。")
		return input, false
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		fail(c, 400, "账号信息格式不正确。")
		return input, false
	}
	input.Username = strings.ToLower(strings.TrimSpace(input.Username))
	if !usernamePattern.MatchString(input.Username) {
		fail(c, 400, "账号使用 3–32 位英文字母、数字或下划线。")
		return input, false
	}
	if utf8.RuneCountInString(input.Password) < 12 || len(input.Password) > 72 {
		fail(c, 400, "密码至少 12 个字符，最多 72 字节。")
		return input, false
	}
	return input, true
}
func (h *Handler) hashGuard(c *gin.Context) bool {
	if !h.attempts.Allow() {
		c.Header("Retry-After", "30")
		fail(c, 429, "尝试次数过多，请稍后再试。")
		return false
	}
	select {
	case h.hashSlots <- struct{}{}:
		return true
	default:
		fail(c, 429, "账号服务繁忙，请稍后再试。")
		return false
	}
}
func (h *Handler) finish(c *gin.Context, user *User, account *Account) {
	previous := c.MustGet("session").(Session)
	token, next := newSession(user)
	if err := h.store.Rotate(c.Request.Context(), previous.Hash, next, account); err != nil {
		switch {
		case errors.Is(err, ErrExists):
			fail(c, 409, "这个账号已被使用，请更换账号或直接登录。")
		case errors.Is(err, ErrNotFound):
			fail(c, 401, "会话已更新，请重新打开登录窗口。")
		default:
			fail(c, 503, "账号服务暂不可用，当前会话未变更。")
		}
		return
	}
	h.setSession(c, token, next)
	respond(c, next)
}
func (h *Handler) register(c *gin.Context) {
	if h.disableRegistration {
		fail(c, http.StatusForbidden, "当前暂未开放新账号注册。")
		return
	}
	input, ok := readCredentials(c)
	if !ok {
		return
	}
	if !h.hashGuard(c) {
		return
	}
	defer func() { <-h.hashSlots }()
	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), h.cost)
	if err != nil {
		fail(c, 500, "无法创建账号，请稍后重试。")
		return
	}
	account := Account{User: User{ID: uuid.NewString(), Username: input.Username}, PasswordHash: string(hash)}
	h.finish(c, &account.User, &account)
}
func (h *Handler) login(c *gin.Context) {
	input, ok := readCredentials(c)
	if !ok {
		return
	}
	if !h.hashGuard(c) {
		return
	}
	defer func() { <-h.hashSlots }()
	account, err := h.store.FindAccount(c.Request.Context(), input.Username)
	if err != nil && !errors.Is(err, ErrNotFound) {
		fail(c, 503, "账号服务暂不可用。")
		return
	}
	hash := h.dummyHash
	if err == nil {
		hash = []byte(account.PasswordHash)
	}
	match := bcrypt.CompareHashAndPassword(hash, []byte(input.Password)) == nil
	if !match || err != nil {
		fail(c, 401, "账号或密码不正确。")
		return
	}
	h.finish(c, &account.User, nil)
}
func (h *Handler) logout(c *gin.Context) { h.finish(c, nil, nil) }

// RequireUser applies the same session and write-source checks to business routes.
func (h *Handler) RequireUser(write bool) gin.HandlerFunc {
	if write {
		return h.requireUser(h.writeGuard())
	}
	return h.requireUser(nil)
}

// RequireUploadUser applies the write checks to a multipart image upload.
func (h *Handler) RequireUploadUser() gin.HandlerFunc {
	return h.requireUser(h.writeGuardFor("multipart/form-data", "请使用图片上传表单。"))
}

func (h *Handler) requireUser(guard gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		var session Session
		if guard != nil {
			guard(c)
			if c.IsAborted() {
				return
			}
			session = c.MustGet("session").(Session)
		} else {
			var err error
			session, err = h.lookup(c)
			if err != nil {
				if errors.Is(err, ErrNotFound) {
					fail(c, 401, "会话已失效，请重新登录。")
				} else {
					fail(c, 503, "账号服务暂不可用。")
				}
				return
			}
		}
		if session.User == nil {
			fail(c, 401, "请先登录后保存项目。")
			return
		}
		accountID := c.GetHeader("X-Account-ID")
		if guard == nil && c.Param("accountID") != "" {
			accountID = c.Param("accountID")
		}
		if accountID != session.User.ID {
			fail(c, 409, "账号会话已变化，请备份当前修改后重新登录。")
			return
		}
		c.Set("user", *session.User)
		c.Next()
	}
}
func CurrentUser(c *gin.Context) User { return c.MustGet("user").(User) }
