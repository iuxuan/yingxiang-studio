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
)

const maxImageBytes = 12 << 20

func Register(router *gin.Engine, auth *identity.Handler, mode, root, atlas, key string) {
	var mu sync.Mutex
	liveAttempted := false
	var demo image.Image
	if mode == "mock" {
		file, err := os.Open(atlas)
		if err == nil {
			demo, _, _ = image.Decode(file)
			_ = file.Close()
		}
	}

	router.GET("/api/panel-images/:accountID/:id", auth.RequireUser(false), func(c *gin.Context) {
		id, err := uuid.Parse(c.Param("id"))
		if err != nil || id.String() != c.Param("id") {
			c.Status(http.StatusNotFound)
			return
		}
		c.Header("Content-Type", "image/jpeg")
		c.File(filepath.Join(root, identity.CurrentUser(c).ID, id.String()+".jpg"))
	})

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
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
		var input struct {
			Prompt string `json:"prompt"`
			Sketch int    `json:"sketchIndex"`
		}
		if c.ShouldBindJSON(&input) != nil || strings.TrimSpace(input.Prompt) == "" || input.Sketch < 0 || input.Sketch > 7 {
			c.JSON(400, gin.H{"error": "请检查当前分镜的内容。"})
			return
		}
		dir := filepath.Join(root, identity.CurrentUser(c).ID)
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
			data, err = generate(c.Request, key, input.Prompt)
		} else {
			data, err = sample(demo, input.Sketch)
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
		c.JSON(201, gin.H{"id": id, "source": mode})
	})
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

func generate(in *http.Request, key, prompt string) ([]byte, error) {
	payload, _ := json.Marshal(map[string]any{
		"model": "doubao-seedream-5-0-flash-260915", "prompt": prompt, "size": "1792x1344",
		"response_format": "b64_json", "watermark": true,
	})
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
