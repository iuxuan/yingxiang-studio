package generation

import (
	"bytes"
	"context"
	"errors"
	"image"
	"io"
	"net/http"
	"path"
	"slices"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/iuxuan/yingxiang-studio/backend/internal/identity"
	"github.com/iuxuan/yingxiang-studio/backend/internal/project"
	"github.com/iuxuan/yingxiang-studio/backend/internal/storage"
)

func uploadPanelImage(getProject func(context.Context, string, string) (project.Draft, error), blobs storage.BlobStore) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxImageBytes+(64<<10))
		if err := c.Request.ParseMultipartForm(1 << 20); err != nil {
			var limit *http.MaxBytesError
			if errors.As(err, &limit) {
				c.JSON(413, gin.H{"error": "图片不能超过 12 MiB。"})
				return
			}
			c.JSON(400, gin.H{"error": "无法读取图片上传表单。"})
			return
		}
		form := c.Request.MultipartForm
		defer form.RemoveAll()
		projectIDs, panelIDs, images := form.Value["projectId"], form.Value["panelId"], form.File["image"]
		if len(projectIDs) != 1 || len(panelIDs) != 1 || len(images) != 1 || !canonicalID(projectIDs[0]) || !canonicalID(panelIDs[0]) {
			c.JSON(400, gin.H{"error": "请选择已保存的分镜和一张候选图。"})
			return
		}
		if images[0].Size > maxImageBytes {
			c.JSON(413, gin.H{"error": "图片不能超过 12 MiB。"})
			return
		}
		owner := identity.CurrentUser(c).ID
		draft, err := getProject(c.Request.Context(), owner, projectIDs[0])
		if err != nil && !errors.Is(err, project.ErrNotFound) {
			c.JSON(503, gin.H{"error": "项目服务暂不可用，请稍后重试。"})
			return
		}
		if err != nil || !slices.ContainsFunc(draft.Panels, func(panel project.Panel) bool { return panel.ID == panelIDs[0] }) {
			c.JSON(404, gin.H{"error": "未找到已保存的分镜，请先保存项目。"})
			return
		}
		file, err := images[0].Open()
		if err != nil {
			c.JSON(400, gin.H{"error": "无法读取上传的图片。"})
			return
		}
		defer file.Close()
		data, err := io.ReadAll(io.LimitReader(file, maxImageBytes+1))
		if err != nil {
			c.JSON(400, gin.H{"error": "无法读取上传的图片。"})
			return
		}
		if len(data) > maxImageBytes {
			c.JSON(413, gin.H{"error": "图片不能超过 12 MiB。"})
			return
		}
		config, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || (format != "jpeg" && format != "png") ||
			config.Width < 15 || config.Height < 15 || config.Width > 4096 || config.Height > 4096 ||
			config.Width > 16*config.Height || config.Height > 16*config.Width {
			c.JSON(422, gin.H{"error": "请选择 PNG 或 JPEG 图片，宽高各为 15–4096 像素，宽高比在 1:16 到 16:1 之间。"})
			return
		}
		if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
			c.JSON(422, gin.H{"error": "图片不完整或已损坏。"})
			return
		}
		extension := ".jpg"
		contentType := "image/jpeg"
		if format == "png" {
			extension = ".png"
			contentType = "image/png"
		}
		id := uuid.NewString()
		key := path.Join(storage.NamespacePanelImages, owner, id+extension)
		if blobs == nil || blobs.Put(c.Request.Context(), key, contentType, data) != nil {
			c.JSON(503, gin.H{"error": "候选图保存失败。"})
			return
		}
		c.JSON(201, project.GeneratedImage{ID: id, Source: "upload"})
	}
}

func canonicalID(value string) bool {
	id, err := uuid.Parse(value)
	return err == nil && id.String() == value
}
