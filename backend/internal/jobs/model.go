// Package jobs implements T13 persistent panel generation jobs backed by PostgreSQL and Asynq/Redis.
package jobs

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/iuxuan/yingxiang-studio/backend/internal/generation"
	"github.com/iuxuan/yingxiang-studio/backend/internal/project"
)

const (
	KindPanelRender = "PANEL_RENDER"

	StatusQueued    = "QUEUED"
	StatusRunning   = "RUNNING"
	StatusSucceeded = "SUCCEEDED"
	StatusFailed    = "FAILED"
	StatusCancelled = "CANCELLED"
)

var (
	ErrNotFound            = errors.New("任务或项目不存在，或无权访问。")
	ErrIdempotencyConflict = errors.New("同一请求标识已用于不同的生成参数，请刷新后重试。")
	ErrNotCancellable      = errors.New("任务已开始执行或已结束，无法取消。")
	ErrInvalidKey          = errors.New("缺少有效的 Idempotency-Key 请求头。")
)

type Job struct {
	ID             string                   `json:"id"`
	OwnerID        string                   `json:"-"`
	ProjectID      string                   `json:"projectId"`
	PanelID        string                   `json:"panelId"`
	Kind           string                   `json:"kind"`
	Status         string                   `json:"status"`
	IdempotencyKey string                   `json:"idempotencyKey"`
	Input          generation.RenderRequest `json:"inputSnapshot"`
	Result         *project.GeneratedImage  `json:"resultImage,omitempty"`
	ErrorMessage   string                   `json:"errorMessage,omitempty"`
	Attempts       int                      `json:"attempts"`
	CreatedAt      time.Time                `json:"createdAt"`
	UpdatedAt      time.Time                `json:"updatedAt"`
	FinishedAt     *time.Time               `json:"finishedAt,omitempty"`
}

func validUUID(id string) bool {
	parsed, err := uuid.Parse(id)
	return err == nil && parsed.String() == id
}

func validIdempotencyKey(key string) bool {
	if len(key) == 0 || len(key) > 128 {
		return false
	}
	for _, r := range key {
		if unicode.IsSpace(r) || r < 0x21 || r > 0x7e {
			return false
		}
	}
	return true
}

func normalizeRequest(projectID string, input generation.RenderRequest) generation.RenderRequest {
	input.ProjectID = projectID
	input.Prompt = strings.TrimSpace(input.Prompt)
	input.SamplePreset = strings.TrimSpace(input.SamplePreset)
	if len(input.References) == 0 {
		input.References = nil
	}
	if len(input.Anchors) == 0 {
		input.Anchors = nil
	}
	return input
}

func hashRequest(input generation.RenderRequest) string {
	data, _ := json.Marshal(input)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
