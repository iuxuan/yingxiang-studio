package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRegisterSPAStatic(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dist := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dist, "assets"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dist, "index.html"), []byte("<!doctype html><title>映想漫画</title>"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dist, "assets", "index-abc123.js"), []byte("console.log('ok')"), 0644); err != nil {
		t.Fatal(err)
	}

	r := gin.New()
	r.GET("/api/health", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	if !registerSPAStatic(r, dist) {
		t.Fatal("expected registerSPAStatic to mount dist directory")
	}

	check := func(method, url string, wantStatus int, wantSubstr, wantCache string) {
		t.Helper()
		req := httptest.NewRequest(method, url, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != wantStatus {
			t.Fatalf("%s %s status = %d, want %d (body=%s)", method, url, rec.Code, wantStatus, rec.Body.String())
		}
		if wantSubstr != "" && !strings.Contains(rec.Body.String(), wantSubstr) {
			t.Fatalf("%s %s body %q missing %q", method, url, rec.Body.String(), wantSubstr)
		}
		if wantCache != "" && rec.Header().Get("Cache-Control") != wantCache {
			t.Fatalf("%s %s Cache-Control = %q, want %q", method, url, rec.Header().Get("Cache-Control"), wantCache)
		}
	}

	check(http.MethodGet, "/", http.StatusOK, "映想漫画", "no-cache")
	check(http.MethodGet, "/reader", http.StatusOK, "映想漫画", "no-cache")
	check(http.MethodGet, "/assets/index-abc123.js", http.StatusOK, "console.log", "public, max-age=31536000, immutable")
	check(http.MethodGet, "/assets/missing.js", http.StatusNotFound, "", "")
	check(http.MethodGet, "/favicon.ico", http.StatusNotFound, "", "")
	check(http.MethodGet, "/api/unknown-route", http.StatusNotFound, "接口不存在", "")
	check(http.MethodPost, "/reader", http.StatusMethodNotAllowed, "", "")
}
