// Package jobs implements T13/T14 persistent panel generation jobs, explainable progress,
// cancellation semantics, concurrency/quota admission control, and cost/failure ledgers.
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

	StatusQueued              = "QUEUED"
	StatusRunning             = "RUNNING"
	StatusCancelRequested     = "CANCEL_REQUESTED"
	StatusSucceeded           = "SUCCEEDED"
	StatusFailed              = "FAILED"
	StatusCancelled           = "CANCELLED"
	StatusNeedsReconciliation = "NEEDS_RECONCILIATION"

	StageQueued              = "QUEUED"
	StagePreparingInputs     = "PREPARING_INPUTS"
	StageRenderingModel      = "RENDERING_MODEL"
	StagePersistingAsset     = "PERSISTING_ASSET"
	StageCompleted           = "COMPLETED"
	StageFailed              = "FAILED"
	StageCancelled           = "CANCELLED"
	StageNeedsReconciliation = "NEEDS_RECONCILIATION"

	CostZeroMock             = "ZERO_MOCK"
	CostReserved             = "RESERVED"
	CostEstimatedBilled      = "ESTIMATED_BILLED"
	CostFailedPotential      = "FAILED_POTENTIAL_COST"
	CostReleased             = "RELEASED"
	CostUnconfirmedReconcile = "UNCONFIRMED_RECONCILE"

	CancelCapabilityNow         = "CANCELLABLE_NOW"
	CancelCapabilityRequestOnly = "REQUEST_ONLY_NON_CANCELLABLE_UPSTREAM"
	CancelCapabilityTerminal    = "TERMINAL"

	FailureValidation       = "VALIDATION"
	FailureQuota            = "QUOTA"
	FailureTimeoutAmbiguous = "TIMEOUT_AMBIGUOUS"
	FailureProviderError    = "PROVIDER_ERROR"
	FailureStorageError     = "STORAGE_ERROR"
	FailureProcessRestart   = "PROCESS_RESTART"
)

var (
	ErrNotFound               = errors.New("任务或项目不存在，或无权访问。")
	ErrIdempotencyConflict    = errors.New("同一请求标识已用于不同的生成参数，请刷新后重试。")
	ErrNotCancellable         = errors.New("任务已结束，无法取消。")
	ErrInvalidKey             = errors.New("缺少有效的 Idempotency-Key 请求头。")
	ErrUserConcurrencyLimit   = errors.New("当前账号已有进行中的生成任务达到上限，请等待完成或取消排队后再试。")
	ErrGlobalQueueFull        = errors.New("后台生成队列当前较忙，暂不接收新任务，请稍后再试。")
	ErrDailyQuotaExceeded     = errors.New("当前账号今日单格生成额度已用完，请明天再试或联系调整额度。")
	ErrDailyBudgetExceeded    = errors.New("今日真实生成预算上限已到达，已停止接收新的付费生成任务。")
	ErrRateLimited            = errors.New("提交过于频繁，请稍后再试。")
	ErrGlobalQuotaUnavailable = errors.New("全局额度服务暂不可用，为防止超额已暂停接收新的付费生成任务。")
)

type Job struct {
	ID               string                   `json:"id"`
	OwnerID          string                   `json:"-"`
	ProjectID        string                   `json:"projectId"`
	PanelID          string                   `json:"panelId"`
	Kind             string                   `json:"kind"`
	Status           string                   `json:"status"`
	Stage            string                   `json:"stage"`
	StageLabel       string                   `json:"stageLabel"`
	Progress         int                      `json:"progress"`
	ProviderMode     string                   `json:"providerMode"`
	CancelCapability string                   `json:"cancelCapability"`
	CancelRequested  bool                     `json:"cancelRequested"`
	EstimatedCostFen int                      `json:"estimatedCostFen"`
	CostStatus       string                   `json:"costStatus"`
	FailureCategory  string                   `json:"failureCategory,omitempty"`
	MaxRetries       int                      `json:"maxRetries"`
	QueuePosition    int                      `json:"queuePosition,omitempty"`
	IdempotencyKey   string                   `json:"idempotencyKey"`
	Input            generation.RenderRequest `json:"inputSnapshot"`
	Result           *project.GeneratedImage  `json:"resultImage,omitempty"`
	ErrorMessage     string                   `json:"errorMessage,omitempty"`
	Attempts         int                      `json:"attempts"`
	CreatedAt        time.Time                `json:"createdAt"`
	StartedAt        *time.Time               `json:"startedAt,omitempty"`
	UpdatedAt        time.Time                `json:"updatedAt"`
	FinishedAt       *time.Time               `json:"finishedAt,omitempty"`
}

type QuotaSummary struct {
	Mode                string `json:"mode"`
	Queue               string `json:"queue"`
	ActiveJobs          int    `json:"activeJobs"`
	MaxActivePerUser    int    `json:"maxActivePerUser"`
	GlobalQueuedJobs    int    `json:"globalQueuedJobs"`
	MaxGlobalQueue      int    `json:"maxGlobalQueue"`
	DailyUsed           int    `json:"dailyUsed"`
	DailyLimit          int    `json:"dailyLimit"`
	DailySucceeded      int    `json:"dailySucceeded"`
	DailyFailed         int    `json:"dailyFailed"`
	DailyCancelled      int    `json:"dailyCancelled"`
	DailyReconcile      int    `json:"dailyReconcile"`
	EstimatedSpendFen   int    `json:"estimatedSpendFen"`
	UnconfirmedCostJobs int    `json:"unconfirmedCostJobs"`
	DailyBudgetFen      int    `json:"dailyBudgetFen"`
	PerJobEstimateFen   int    `json:"perJobEstimateFen"`
	RateLimitPerMinute  int    `json:"rateLimitPerMinute"`
}

func decorateJob(job *Job) {
	job.StageLabel = StageLabel(job.Stage, job.ProviderMode)
	job.CancelCapability = CancelCapabilityFor(job.Status)
}

func StageLabel(stage, providerMode string) string {
	switch stage {
	case StageQueued:
		return "已入队，等待后台执行"
	case StagePreparingInputs:
		return "校验分镜与装填参考图"
	case StageRenderingModel:
		if providerMode == "ark" {
			return "调用火山方舟生成画面"
		}
		return "演示引擎渲染分镜画面"
	case StagePersistingAsset:
		return "原子写入候选图文件"
	case StageCompleted:
		return "候选图已落盘，等待确认采用"
	case StageFailed:
		return "执行失败（已有分镜未改动）"
	case StageCancelled:
		return "已取消排队（未调用模型）"
	case StageNeedsReconciliation:
		return "上游结果待核对（已停止自动重试）"
	default:
		return "处理中"
	}
}

func CancelCapabilityFor(status string) string {
	switch status {
	case StatusQueued:
		return CancelCapabilityNow
	case StatusRunning, StatusCancelRequested:
		return CancelCapabilityRequestOnly
	default:
		return CancelCapabilityTerminal
	}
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
