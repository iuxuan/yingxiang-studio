package generation

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/iuxuan/yingxiang-studio/backend/internal/identity"
	"github.com/iuxuan/yingxiang-studio/backend/internal/project"
)

const maxImageBytes = 12 << 20

func Register(router *gin.Engine, auth *identity.Handler, projects project.Store, mode, root, atlas, key string) {
	var mu sync.Mutex
	liveAttempted := false
	var demo, campus, campus3D image.Image
	if mode == "mock" {
		demo = loadAtlas(atlas)
		campus = loadAtlas(filepath.Join(filepath.Dir(atlas), "campus-club-atlas.jpg"))
		campus3D = loadAtlas(filepath.Join(filepath.Dir(atlas), "campus-club-3d-atlas.png"))
	}

	router.GET("/api/panel-images/:accountID/:id", auth.RequireUser(false), func(c *gin.Context) {
		id := c.Param("id")
		if !canonicalID(id) {
			c.Status(http.StatusNotFound)
			return
		}
		dir := filepath.Join(root, identity.CurrentUser(c).ID)
		for _, asset := range []struct{ extension, contentType string }{
			{".jpg", "image/jpeg"}, {".png", "image/png"},
		} {
			path := filepath.Join(dir, id+asset.extension)
			if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
				c.Header("Content-Type", asset.contentType)
				c.File(path)
				return
			}
		}
		c.Status(http.StatusNotFound)
	})
	router.POST("/api/panel-images/upload", auth.RequireUploadUser(), uploadPanelImage(projects.Get, root))

	router.GET("/api/panel-images", auth.RequireUser(false), func(c *gin.Context) {
		available := "off"
		if mode == "mock" && demo != nil || mode == "ark" && key != "" {
			available = mode
		}
		c.JSON(200, gin.H{"mode": available})
	})
	router.POST("/api/panel-images", auth.RequireUser(true), func(c *gin.Context) {
		if mode != "mock" && (mode != "ark" || key == "") {
			c.JSON(503, gin.H{"error": "单格生成未启用。请在本地 Go 服务配置生成模式。"})
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
		var input struct {
			Prompt             string                       `json:"prompt"`
			Sketch             int                          `json:"sketchIndex"`
			SamplePreset       string                       `json:"samplePreset"`
			ProjectID          string                       `json:"projectId"`
			PanelID            string                       `json:"panelId"`
			References         []project.ReferenceSelection `json:"references"`
			UseSavedReferences bool                         `json:"useSavedReferences"`
			Anchors            []project.AnchorSelection    `json:"anchors"`
			UseSavedAnchors    bool                         `json:"useSavedAnchors"`
		}
		if c.ShouldBindJSON(&input) != nil || strings.TrimSpace(input.Prompt) == "" || input.Sketch < project.NoSampleSketch || input.Sketch > 7 {
			c.JSON(400, gin.H{"error": "请检查当前分镜的内容。"})
			return
		}
		owner := identity.CurrentUser(c).ID
		var references []string
		var anchors []project.AnchorSnapshot
		if input.UseSavedReferences || len(input.References) > 0 || input.UseSavedAnchors || len(input.Anchors) > 0 {
			var err error
			references, anchors, err = projects.ResolveInputs(c.Request.Context(), owner, input.ProjectID, input.PanelID, input.References, input.Anchors)
			if err != nil {
				c.JSON(409, gin.H{"error": "请先保存当前项目、角色版本、参考方向、场景道具和分镜出场设置，再生成图片。"})
				return
			}
		}
		dir := filepath.Join(root, owner)
		if err := os.MkdirAll(dir, 0700); err != nil {
			c.JSON(503, gin.H{"error": "图片保存目录不可用。"})
			return
		}
		var data []byte
		var err error
		if mode == "ark" {
			mu.Lock()
			if liveAttempted {
				mu.Unlock()
				c.JSON(429, gin.H{"error": "本次服务启动的真实调用额度已用完。请先核对方舟用量。"})
				return
			}
			liveAttempted = true
			mu.Unlock()
			data, err = generate(c.Request, key, input.Prompt, references)
		} else {
			atlas := demo
			if input.SamplePreset == "campus-club" {
				atlas = campus
			}
			if input.SamplePreset == "campus-club-3d" {
				atlas = campus3D
			}
			data, err = sample(atlas, max(0, input.Sketch))
		}
		if err != nil {
			c.JSON(502, gin.H{"error": err.Error()})
			return
		}
		id := uuid.NewString()
		if os.WriteFile(filepath.Join(dir, id+".jpg"), data, 0600) != nil {
			c.JSON(503, gin.H{"error": "图片保存失败，请先核对调用用量。"})
			return
		}
		result := gin.H{"id": id, "source": mode}
		if len(input.References) > 0 {
			result["references"] = input.References
		}
		if len(anchors) > 0 {
			result["anchors"] = anchors
		}
		c.JSON(201, result)
	})
}

func loadAtlas(path string) image.Image {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	atlas, _, _ := image.Decode(file)
	return atlas
}

func sample(atlas image.Image, index int) ([]byte, error) {
	if atlas == nil {
		return nil, errors.New("本地演示图集无法读取。")
	}
	bounds := atlas.Bounds()
	cell := bounds.Size().Div(4)
	tile := bounds.Min.Add(image.Pt((index+8)%4*cell.X, (index+8)/4*cell.Y))
	view := image.NewRGBA(image.Rectangle{Max: cell})
	draw.Draw(view, view.Bounds(), atlas, tile, draw.Src)
	var out bytes.Buffer
	err := jpeg.Encode(&out, view, nil)
	return out.Bytes(), err
}

func generate(in *http.Request, key, prompt string, references []string) ([]byte, error) {
	parameters := map[string]any{
		"model": "doubao-seedream-5-0-flash-260915", "prompt": prompt, "size": "1792x1344",
		"response_format": "b64_json", "watermark": true,
	}
	if len(references) > 0 {
		parameters["image"] = references
	}
	payload, _ := json.Marshal(parameters)
	req, err := http.NewRequestWithContext(in.Context(), http.MethodPost,
		"https://ark.cn-beijing.volces.com/api/v3/images/generations", bytes.NewReader(payload))
	if err != nil {
		return nil, errors.New("无法创建方舟请求。")
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 120 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(req)
	if err != nil {
		return nil, errors.New("方舟连接失败或超时，请先核对用量。")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("方舟返回 HTTP %d，请核对模型权限及用量。", response.StatusCode)
	}
	var result struct {
		Data []struct {
			Image string `json:"b64_json"`
		} `json:"data"`
	}
	if json.NewDecoder(io.LimitReader(response.Body, 17<<20)).Decode(&result) != nil || len(result.Data) != 1 {
		return nil, errors.New("方舟未返回一张有效图片，请核对用量。")
	}
	data, err := base64.StdEncoding.DecodeString(result.Data[0].Image)
	if err != nil || len(data) > maxImageBytes {
		return nil, errors.New("图片格式无效或超出大小限制。")
	}
	if _, err := jpeg.DecodeConfig(bytes.NewReader(data)); err != nil {
		return nil, errors.New("方舟未返回有效的 JPEG 图片。")
	}
	return data, nil
}
