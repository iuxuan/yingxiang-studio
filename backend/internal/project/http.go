package project

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/iuxuan/yingxiang-studio/backend/internal/identity"
)

func Register(r *gin.Engine, auth *identity.Handler, store Store) {
	registerReferences(r, auth, store)
	registerBackupAndDeletion(r, auth, store)
	r.GET("/api/projects", auth.RequireUser(false), func(c *gin.Context) {
		var cursor *Cursor
		if raw := c.Query("cursor"); raw != "" {
			data, err := base64.RawURLEncoding.DecodeString(raw)
			var x Cursor
			if len(raw) > 512 || err != nil || json.Unmarshal(data, &x) != nil || !validID(x.ID) || x.At.IsZero() {
				c.JSON(400, gin.H{"error": "项目分页位置无效。"})
				return
			}
			cursor = &x
		}
		list, err := store.List(c.Request.Context(), identity.CurrentUser(c).ID, cursor)
		if err != nil {
			respondError(c, err)
			return
		}
		page := Page{Projects: list}
		if len(list) > 50 {
			page.Projects = list[:50]
			last := list[49]
			data, _ := json.Marshal(Cursor{At: last.UpdatedAt, ID: last.ID})
			page.NextCursor = base64.RawURLEncoding.EncodeToString(data)
		}
		c.JSON(200, page)
	})
	r.GET("/api/projects/:id", auth.RequireUser(false), func(c *gin.Context) {
		if !validID(c.Param("id")) {
			c.JSON(404, gin.H{"error": "项目不存在或无权访问。"})
			return
		}
		d, err := store.Get(c.Request.Context(), identity.CurrentUser(c).ID, c.Param("id"))
		if err != nil {
			respondError(c, err)
			return
		}
		c.JSON(200, d)
	})
	save := func(create bool) gin.HandlerFunc {
		return func(c *gin.Context) {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
			data, err := io.ReadAll(c.Request.Body)
			if err != nil {
				c.JSON(400, gin.H{"error": "漫画数据体积过大或读取失败。"})
				return
			}
			d, err := decodeDraft(data)
			if err != nil {
				c.JSON(400, gin.H{"error": "漫画数据格式不正确，缺少字段或包含未知字段。"})
				return
			}
			if err := d.Validate(); err != nil {
				c.JSON(422, gin.H{"error": err.Error()})
				return
			}
			if create {
				if c.GetHeader("Idempotency-Key") != d.ID {
					c.JSON(400, gin.H{"error": "创建项目需要与项目 ID 一致的请求标识。"})
					return
				}
			} else if c.Param("id") != d.ID {
				c.JSON(400, gin.H{"error": "项目 ID 不一致。"})
				return
			}
			saved, err := store.Save(c.Request.Context(), identity.CurrentUser(c).ID, d, create)
			if err != nil {
				respondError(c, err)
				return
			}
			c.JSON(200, saved)
		}
	}
	r.POST("/api/projects", auth.RequireUser(true), save(true))
	r.PUT("/api/projects/:id/draft", auth.RequireUser(true), save(false))
}
func respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrMissingReferenceFile), errors.Is(err, ErrVersionHistoryChanged):
		c.JSON(422, gin.H{"error": err.Error()})
	case errors.Is(err, ErrNotFound):
		c.JSON(404, gin.H{"error": "项目不存在或无权访问。"})
	case errors.Is(err, ErrConflict):
		c.JSON(409, gin.H{"error": "这个项目已有新版本。当前修改没有覆盖它，请先下载备份，再重新读取。"})
	case errors.Is(err, ErrCreateConflict):
		c.JSON(409, gin.H{"error": "该项目已创建。请先备份当前修改，再从项目列表打开已保存的版本。"})
	default:
		c.JSON(503, gin.H{"error": "项目服务暂不可用。当前修改仍保留，请稍后重试。"})
	}
}
