package generation

import (
	"bytes"
	"context"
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
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/iuxuan/yingxiang-studio/backend/internal/identity"
	"github.com/iuxuan/yingxiang-studio/backend/internal/project"
	"github.com/iuxuan/yingxiang-studio/backend/internal/storage"
)

const (
	maxImageBytes              = 12 << 20
	DefaultMaxLiveCallsPerBoot = 1
	MaxAllowedLiveCallsPerBoot = 500
	DefaultArkImageModel       = "doubao-seedream-5-0-flash-260915"
)

var (
	ErrDisabled               = errors.New("单格生成未启用。请在本地 Go 服务配置生成模式。")
	ErrInvalidInput           = errors.New("请检查当前分镜的内容。")
	ErrInputsUnsaved          = errors.New("请先保存当前项目、角色版本、参考方向、场景道具和分镜出场设置，再生成图片。")
	ErrQuotaExhausted         = errors.New("本次服务启动的真实调用额度已用完。请先核对方舟用量。")
	ErrStorageFailed          = errors.New("图片保存失败，请先核对调用用量。")
	ErrAmbiguousProvider      = errors.New("方舟连接失败或超时，上游是否已受理并计费待核对，请先核对用量。")
	ErrCanceledBeforeProvider = errors.New("已在调用生成服务前取消任务。")
)

// RenderHooks reports real execution stage milestones and allows clean pre-provider cancellation.
type RenderHooks struct {
	OnStage func(stage string, progress int) error
}

// RenderRequest is the validated panel generation request shared by sync and queued jobs.
type RenderRequest struct {
	Prompt             string                       `json:"prompt"`
	Sketch             int                          `json:"sketchIndex"`
	SamplePreset       string                       `json:"samplePreset"`
	ProjectID          string                       `json:"projectId"`
	PanelID            string                       `json:"panelId"`
	References         []project.ReferenceSelection `json:"references,omitempty"`
	UseSavedReferences bool                         `json:"useSavedReferences,omitempty"`
	Anchors            []project.AnchorSelection    `json:"anchors,omitempty"`
	UseSavedAnchors    bool                         `json:"useSavedAnchors,omitempty"`
}

// Renderer executes mock or Volcengine Ark single-panel rendering and persists images atomically.
type Renderer struct {
	projects     project.Store
	mode         string
	root         string
	assets       storage.BlobStore
	key          string
	imageModel   string
	demo         image.Image
	campus       image.Image
	campus3D     image.Image
	maxLiveCalls int
	arkGenerate  func(ctx context.Context, key, prompt string, references []string) ([]byte, error)

	mu        sync.Mutex
	liveCount int
}

// ArkImageModelFromEnv resolves ARK_IMAGE_MODEL with a default of DefaultArkImageModel.
func ArkImageModelFromEnv() string {
	if m := strings.TrimSpace(os.Getenv("ARK_IMAGE_MODEL")); m != "" {
		return m
	}
	return DefaultArkImageModel
}

// SetAssetStore configures an S3/R2 or custom BlobStore for generated and uploaded panel images.
func (r *Renderer) SetAssetStore(assets storage.BlobStore) {
	r.assets = assets
}

// SetImageModel overrides the Volcengine Ark image model ID/endpoint.
func (r *Renderer) SetImageModel(model string) {
	if trimmed := strings.TrimSpace(model); trimmed != "" {
		r.imageModel = trimmed
	}
}

func (r *Renderer) blobStore() storage.BlobStore {
	if r.assets != nil {
		return r.assets
	}
	return storage.NewLocalStore("", r.root)
}

// MaxLiveCallsFromEnv parses ARK_MAX_LIVE_CALLS_PER_BOOT with a fail-safe default of 1
// and a bounded safety ceiling of MaxAllowedLiveCallsPerBoot.
func MaxLiveCallsFromEnv() int {
	return parseMaxLiveCalls(os.Getenv("ARK_MAX_LIVE_CALLS_PER_BOOT"))
}

func parseMaxLiveCalls(raw string) int {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return DefaultMaxLiveCallsPerBoot
	}
	parsed, err := strconv.Atoi(trimmed)
	if err != nil || parsed <= 0 {
		return DefaultMaxLiveCallsPerBoot
	}
	if parsed > MaxAllowedLiveCallsPerBoot {
		return MaxAllowedLiveCallsPerBoot
	}
	return parsed
}

func NewRenderer(projects project.Store, mode, root, atlas, key string) *Renderer {
	return NewRendererWithLimit(projects, mode, root, atlas, key, DefaultMaxLiveCallsPerBoot)
}

func NewRendererWithLimit(projects project.Store, mode, root, atlas, key string, maxLiveCalls int) *Renderer {
	if maxLiveCalls <= 0 {
		maxLiveCalls = DefaultMaxLiveCallsPerBoot
	}
	if maxLiveCalls > MaxAllowedLiveCallsPerBoot {
		maxLiveCalls = MaxAllowedLiveCallsPerBoot
	}
	r := &Renderer{
		projects:     projects,
		mode:         mode,
		root:         root,
		assets:       projects.Assets,
		key:          key,
		imageModel:   ArkImageModelFromEnv(),
		maxLiveCalls: maxLiveCalls,
	}
	r.arkGenerate = func(ctx context.Context, apiKey, prompt string, references []string) ([]byte, error) {
		return generateWithModel(ctx, apiKey, r.imageModel, prompt, references)
	}
	if mode == "mock" {
		r.demo = loadAtlas(atlas)
		r.campus = loadAtlas(filepath.Join(filepath.Dir(atlas), "campus-club-atlas.jpg"))
		r.campus3D = loadAtlas(filepath.Join(filepath.Dir(atlas), "campus-club-3d-atlas.png"))
	}
	return r
}

// LiveCallBudget reports how many live Ark attempts have occurred in this process
// and the configured per-boot safety cap.
func (r *Renderer) LiveCallBudget() (used, limit int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	limit = r.maxLiveCalls
	if limit <= 0 {
		limit = DefaultMaxLiveCallsPerBoot
	}
	return r.liveCount, limit
}

func (r *Renderer) AvailableMode() string {
	if r.mode == "mock" && r.demo != nil || r.mode == "ark" && r.key != "" {
		return r.mode
	}
	return "off"
}

func (r *Renderer) ValidateAndResolve(ctx context.Context, owner string, input RenderRequest) ([]string, []project.AnchorSnapshot, error) {
	if r.AvailableMode() == "off" {
		return nil, nil, ErrDisabled
	}
	if strings.TrimSpace(input.Prompt) == "" || input.Sketch < project.NoSampleSketch || input.Sketch > 7 {
		return nil, nil, ErrInvalidInput
	}
	var references []string
	var anchors []project.AnchorSnapshot
	if input.UseSavedReferences || len(input.References) > 0 || input.UseSavedAnchors || len(input.Anchors) > 0 {
		var err error
		references, anchors, err = r.projects.ResolveInputs(ctx, owner, input.ProjectID, input.PanelID, input.References, input.Anchors)
		if err != nil {
			return nil, nil, ErrInputsUnsaved
		}
	}
	return references, anchors, nil
}

func (r *Renderer) Render(ctx context.Context, owner string, input RenderRequest) (*project.GeneratedImage, error) {
	return r.RenderWithHooks(ctx, owner, input, RenderHooks{})
}

func (r *Renderer) RenderWithHooks(ctx context.Context, owner string, input RenderRequest, hooks RenderHooks) (*project.GeneratedImage, error) {
	report := func(stage string, progress int) error {
		if hooks.OnStage == nil {
			return nil
		}
		return hooks.OnStage(stage, progress)
	}
	if err := report("PREPARING_INPUTS", 20); err != nil {
		return nil, err
	}
	references, anchors, err := r.ValidateAndResolve(ctx, owner, input)
	if err != nil {
		return nil, err
	}
	blobs := r.blobStore()
	if err := report("RENDERING_MODEL", 55); err != nil {
		return nil, err
	}
	var data []byte
	if r.mode == "ark" {
		r.mu.Lock()
		limit := r.maxLiveCalls
		if limit <= 0 {
			limit = DefaultMaxLiveCallsPerBoot
		}
		if r.liveCount >= limit {
			r.mu.Unlock()
			return nil, ErrQuotaExhausted
		}
		r.liveCount++
		r.mu.Unlock()
		fn := r.arkGenerate
		if fn == nil {
			fn = func(callCtx context.Context, apiKey, prompt string, refs []string) ([]byte, error) {
				return generateWithModel(callCtx, apiKey, r.imageModel, prompt, refs)
			}
		}
		data, err = fn(ctx, r.key, input.Prompt, references)
	} else {
		atlas := r.demo
		if input.SamplePreset == "campus-club" {
			atlas = r.campus
		}
		if input.SamplePreset == "campus-club-3d" {
			atlas = r.campus3D
		}
		data, err = sample(atlas, max(0, input.Sketch))
	}
	if err != nil {
		return nil, err
	}
	if err := report("PERSISTING_ASSET", 85); err != nil {
		return nil, err
	}
	id := uuid.NewString()
	key := path.Join(storage.NamespacePanelImages, owner, id+".jpg")
	if err := blobs.Put(ctx, key, "image/jpeg", data); err != nil {
		return nil, ErrStorageFailed
	}
	result := &project.GeneratedImage{
		ID:     id,
		Source: r.mode,
	}
	if len(input.References) > 0 {
		result.References = append([]project.ReferenceSelection(nil), input.References...)
	}
	if len(anchors) > 0 {
		result.Anchors = anchors
	}
	return result, nil
}

func writeFileAtomic(target string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(target), ".panel-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, target); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func Register(router *gin.Engine, auth *identity.Handler, projects project.Store, mode, root, atlas, key string) *Renderer {
	return RegisterWithOptions(router, auth, projects, NewRenderer(projects, mode, root, atlas, key), "")
}

func RegisterWithOptions(router *gin.Engine, auth *identity.Handler, projects project.Store, renderer *Renderer, queueBackend string) *Renderer {
	router.GET("/api/panel-images/:accountID/:id", auth.RequireUser(false), func(c *gin.Context) {
		id := c.Param("id")
		if !canonicalID(id) {
			c.Status(http.StatusNotFound)
			return
		}
		blobs := renderer.blobStore()
		owner := identity.CurrentUser(c).ID
		for _, asset := range []struct{ extension, contentType string }{
			{".jpg", "image/jpeg"}, {".png", "image/png"},
		} {
			key := path.Join(storage.NamespacePanelImages, owner, id+asset.extension)
			data, err := blobs.Get(c.Request.Context(), key)
			if err == nil {
				c.Data(http.StatusOK, asset.contentType, data)
				return
			}
			if !errors.Is(err, os.ErrNotExist) {
				c.Status(http.StatusServiceUnavailable)
				return
			}
		}
		c.Status(http.StatusNotFound)
	})
	router.POST("/api/panel-images/upload", auth.RequireUploadUser(), uploadPanelImage(projects.Get, renderer.blobStore()))

	router.GET("/api/panel-images", auth.RequireUser(false), func(c *gin.Context) {
		resp := gin.H{"mode": renderer.AvailableMode()}
		if queueBackend != "" {
			resp["asyncJobs"] = true
			resp["queue"] = queueBackend
		}
		c.JSON(200, resp)
	})
	router.POST("/api/panel-images", auth.RequireUser(true), func(c *gin.Context) {
		if renderer.AvailableMode() == "off" {
			c.JSON(503, gin.H{"error": ErrDisabled.Error()})
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
		var input RenderRequest
		if c.ShouldBindJSON(&input) != nil || strings.TrimSpace(input.Prompt) == "" || input.Sketch < project.NoSampleSketch || input.Sketch > 7 {
			c.JSON(400, gin.H{"error": ErrInvalidInput.Error()})
			return
		}
		result, err := renderer.Render(c.Request.Context(), identity.CurrentUser(c).ID, input)
		if err != nil {
			switch {
			case errors.Is(err, ErrDisabled), errors.Is(err, ErrStorageFailed):
				c.JSON(503, gin.H{"error": err.Error()})
			case errors.Is(err, ErrInvalidInput):
				c.JSON(400, gin.H{"error": err.Error()})
			case errors.Is(err, ErrInputsUnsaved):
				c.JSON(409, gin.H{"error": err.Error()})
			case errors.Is(err, ErrQuotaExhausted):
				c.JSON(429, gin.H{"error": err.Error()})
			default:
				c.JSON(502, gin.H{"error": err.Error()})
			}
			return
		}
		c.JSON(201, result)
	})
	return renderer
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

func generate(ctx context.Context, key, prompt string, references []string) ([]byte, error) {
	return generateWithModel(ctx, key, DefaultArkImageModel, prompt, references)
}

func generateWithModel(ctx context.Context, key, model, prompt string, references []string) ([]byte, error) {
	if strings.TrimSpace(model) == "" {
		model = DefaultArkImageModel
	}
	parameters := map[string]any{
		"model": model, "prompt": prompt, "size": "1792x1344",
		"response_format": "b64_json", "watermark": true,
	}
	if len(references) > 0 {
		parameters["image"] = references
	}
	payload, _ := json.Marshal(parameters)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://ark.cn-beijing.volces.com/api/v3/images/generations", bytes.NewReader(payload))
	if err != nil {
		return nil, errors.New("无法创建方舟请求。")
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: 120 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(req)
	if err != nil {
		return nil, ErrAmbiguousProvider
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
