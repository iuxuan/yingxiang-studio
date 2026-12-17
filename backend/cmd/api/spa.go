package main

import (
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

// registerSPAStatic serves the Vite production bundle from staticDir on the same origin as /api,
// keeping SameSite=Strict cookies and Sec-Fetch-Site protections intact without a separate static proxy.
func registerSPAStatic(router *gin.Engine, staticDir string) bool {
	if strings.TrimSpace(staticDir) == "" {
		return false
	}
	absRoot, err := filepath.Abs(staticDir)
	if err != nil {
		return false
	}
	indexPath := filepath.Join(absRoot, "index.html")
	if info, err := os.Stat(indexPath); err != nil || !info.Mode().IsRegular() {
		return false
	}

	serveFile := func(c *gin.Context, fullPath, cacheControl string) {
		f, err := os.Open(fullPath)
		if err != nil {
			c.Status(http.StatusNotFound)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() {
			c.Status(http.StatusNotFound)
			return
		}
		if ext := filepath.Ext(fullPath); ext != "" {
			if ct := mime.TypeByExtension(ext); ct != "" {
				c.Header("Content-Type", ct)
			}
		}
		c.Header("Cache-Control", cacheControl)
		http.ServeContent(c.Writer, c.Request, info.Name(), info.ModTime(), f)
	}

	router.NoRoute(func(c *gin.Context) {
		reqPath := c.Request.URL.Path
		if reqPath == "/api" || strings.HasPrefix(reqPath, "/api/") {
			c.JSON(http.StatusNotFound, gin.H{"error": "接口不存在。"})
			return
		}
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			c.Status(http.StatusMethodNotAllowed)
			return
		}

		cleaned := path.Clean("/" + reqPath)
		if cleaned == "/" || cleaned == "/index.html" {
			serveFile(c, indexPath, "no-cache")
			return
		}

		rel := strings.TrimPrefix(cleaned, "/")
		candidate := filepath.Join(absRoot, filepath.FromSlash(rel))
		if strings.HasPrefix(candidate, absRoot+string(filepath.Separator)) {
			if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
				cache := "public, max-age=86400"
				if strings.HasPrefix(cleaned, "/assets/index-") {
					cache = "public, max-age=31536000, immutable"
				}
				serveFile(c, candidate, cache)
				return
			}
		}

		// Do not return index.html HTML for missing static asset requests (.js, .css, .png, etc.).
		if strings.HasPrefix(cleaned, "/assets/") || path.Ext(cleaned) != "" {
			c.Status(http.StatusNotFound)
			return
		}
		serveFile(c, indexPath, "no-cache")
	})
	return true
}
