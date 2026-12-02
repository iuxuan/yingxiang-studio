package jobs

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/iuxuan/yingxiang-studio/backend/internal/generation"
	"github.com/iuxuan/yingxiang-studio/backend/internal/identity"
	"github.com/iuxuan/yingxiang-studio/backend/internal/project"
)

func Register(router *gin.Engine, auth *identity.Handler, store Store, renderer PanelRenderer, dispatcher Dispatcher) {
	RegisterWithRateLimiter(router, auth, store, renderer, dispatcher, nil)
}

func RegisterWithRateLimiter(router *gin.Engine, auth *identity.Handler, store Store, renderer PanelRenderer, dispatcher Dispatcher, limiter RateLimiter) {
	queueBackend := ""
	if dispatcher != nil {
		queueBackend = dispatcher.Backend()
	}

	router.GET("/api/jobs/quota", auth.RequireUser(false), func(c *gin.Context) {
		mode := renderer.AvailableMode()
		summary, err := store.Quota(c.Request.Context(), identity.CurrentUser(c).ID, mode, queueBackend)
		if err != nil {
			respondJobError(c, err)
			return
		}
		c.JSON(http.StatusOK, summary)
	})

	router.POST("/api/projects/:id/panel-jobs", auth.RequireUser(true), func(c *gin.Context) {
		projectID := c.Param("id")
		if !validUUID(projectID) {
			c.JSON(http.StatusNotFound, gin.H{"error": ErrNotFound.Error(), "errorCode": "PROJECT_NOT_FOUND"})
			return
		}
		mode := renderer.AvailableMode()
		if mode == "off" {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": generation.ErrDisabled.Error(), "errorCode": "GENERATION_DISABLED"})
			return
		}
		idempotencyKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
		if !validIdempotencyKey(idempotencyKey) {
			c.JSON(http.StatusBadRequest, gin.H{"error": ErrInvalidKey.Error(), "errorCode": "INVALID_IDEMPOTENCY_KEY"})
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
		var input generation.RenderRequest
		if c.ShouldBindJSON(&input) != nil || !validUUID(input.PanelID) || strings.TrimSpace(input.Prompt) == "" || input.Sketch < project.NoSampleSketch || input.Sketch > 7 {
			c.JSON(http.StatusBadRequest, gin.H{"error": generation.ErrInvalidInput.Error(), "errorCode": "INVALID_INPUT"})
			return
		}
		input.ProjectID = projectID
		owner := identity.CurrentUser(c).ID
		owns, err := store.OwnsPanel(c.Request.Context(), owner, projectID, input.PanelID)
		if err != nil {
			respondJobError(c, err)
			return
		}
		if !owns {
			c.JSON(http.StatusNotFound, gin.H{"error": ErrNotFound.Error(), "errorCode": "PROJECT_NOT_FOUND"})
			return
		}
		// Idempotent replay succeeds even when quota/rate limits are currently full.
		if existing, found, err := store.FindByIdempotencyKey(c.Request.Context(), owner, projectID, input, idempotencyKey); err != nil {
			respondJobError(c, err)
			return
		} else if found {
			if existing.Status == StatusQueued && dispatcher != nil {
				if err := dispatcher.Enqueue(c.Request.Context(), existing.ID); err != nil {
					log.Printf("jobs: deferred replay dispatch for %s (%v)", existing.ID, err)
				}
			}
			c.JSON(http.StatusOK, existing)
			return
		}

		// Burst rate limit via Redis (fail-closed for paid Ark calls if global quota Redis is down).
		if limiter != nil {
			policy := store.Policy.normalized(mode)
			allowed, retryAfter, rlErr := limiter.Allow(c.Request.Context(), owner, mode, policy.RateLimitPerMinute)
			if rlErr != nil {
				if retryAfter > 0 {
					c.Header("Retry-After", strconv.Itoa(retryAfter))
				}
				respondJobError(c, rlErr)
				return
			}
			if !allowed {
				if retryAfter > 0 {
					c.Header("Retry-After", strconv.Itoa(retryAfter))
				}
				c.JSON(http.StatusTooManyRequests, gin.H{"error": ErrRateLimited.Error(), "errorCode": "RATE_LIMITED"})
				return
			}
		}

		if _, _, err := renderer.ValidateAndResolve(c.Request.Context(), owner, input); err != nil {
			switch {
			case errors.Is(err, generation.ErrDisabled):
				c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error(), "errorCode": "GENERATION_DISABLED"})
			case errors.Is(err, generation.ErrInvalidInput):
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error(), "errorCode": "INVALID_INPUT"})
			case errors.Is(err, generation.ErrInputsUnsaved):
				c.JSON(http.StatusConflict, gin.H{"error": err.Error(), "errorCode": "INPUTS_UNSAVED"})
			default:
				c.JSON(http.StatusBadGateway, gin.H{"error": err.Error(), "errorCode": "INPUT_RESOLUTION_FAILED"})
			}
			return
		}

		job, created, err := store.CreateOrReplay(c.Request.Context(), owner, projectID, input, idempotencyKey, mode)
		if err != nil {
			respondJobError(c, err)
			return
		}
		if job.Status == StatusQueued && dispatcher != nil {
			if err := dispatcher.Enqueue(c.Request.Context(), job.ID); err != nil {
				// Job is already persisted in PostgreSQL; recovery loop will dispatch it.
				log.Printf("jobs: deferred dispatch for %s (%v)", job.ID, err)
			}
		}
		if created {
			c.JSON(http.StatusAccepted, job)
			return
		}
		c.JSON(http.StatusOK, job)
	})

	router.GET("/api/projects/:id/jobs", auth.RequireUser(false), func(c *gin.Context) {
		projectID := c.Param("id")
		panelID := strings.TrimSpace(c.Query("panelId"))
		list, err := store.ListByProject(c.Request.Context(), identity.CurrentUser(c).ID, projectID, panelID, 20)
		if err != nil {
			respondJobError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"jobs": list})
	})

	router.GET("/api/jobs/:id", auth.RequireUser(false), func(c *gin.Context) {
		job, err := store.Get(c.Request.Context(), identity.CurrentUser(c).ID, c.Param("id"))
		if err != nil {
			respondJobError(c, err)
			return
		}
		c.JSON(http.StatusOK, job)
	})

	router.POST("/api/jobs/:id/cancel", auth.RequireUser(true), func(c *gin.Context) {
		job, outcome, err := store.Cancel(c.Request.Context(), identity.CurrentUser(c).ID, c.Param("id"))
		if err != nil {
			if errors.Is(err, ErrNotCancellable) {
				c.JSON(http.StatusConflict, gin.H{"error": err.Error(), "errorCode": "JOB_NOT_CANCELLABLE", "job": job})
				return
			}
			respondJobError(c, err)
			return
		}
		if outcome == CancelOutcomeCancelled && dispatcher != nil {
			dispatcher.Cancel(c.Request.Context(), job.ID)
		}
		if outcome == CancelOutcomeRequested {
			c.JSON(http.StatusAccepted, job)
			return
		}
		c.JSON(http.StatusOK, job)
	})
}

func respondJobError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidKey):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error(), "errorCode": "INVALID_IDEMPOTENCY_KEY"})
	case errors.Is(err, ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error(), "errorCode": "JOB_NOT_FOUND"})
	case errors.Is(err, ErrIdempotencyConflict):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error(), "errorCode": "IDEMPOTENCY_CONFLICT"})
	case errors.Is(err, ErrNotCancellable):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error(), "errorCode": "JOB_NOT_CANCELLABLE"})
	case errors.Is(err, ErrUserConcurrencyLimit):
		c.Header("Retry-After", "3")
		c.JSON(http.StatusTooManyRequests, gin.H{"error": err.Error(), "errorCode": "USER_CONCURRENCY_LIMIT"})
	case errors.Is(err, ErrDailyQuotaExceeded):
		c.JSON(http.StatusTooManyRequests, gin.H{"error": err.Error(), "errorCode": "DAILY_QUOTA_EXCEEDED"})
	case errors.Is(err, ErrDailyBudgetExceeded):
		c.JSON(http.StatusTooManyRequests, gin.H{"error": err.Error(), "errorCode": "DAILY_BUDGET_EXCEEDED"})
	case errors.Is(err, ErrRateLimited):
		c.Header("Retry-After", "10")
		c.JSON(http.StatusTooManyRequests, gin.H{"error": err.Error(), "errorCode": "RATE_LIMITED"})
	case errors.Is(err, ErrGlobalQueueFull):
		c.Header("Retry-After", "5")
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error(), "errorCode": "QUEUE_CAPACITY_EXCEEDED"})
	case errors.Is(err, ErrGlobalQuotaUnavailable):
		c.Header("Retry-After", "5")
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error(), "errorCode": "GLOBAL_QUOTA_UNAVAILABLE"})
	default:
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "任务服务暂不可用，请稍后重试。", "errorCode": "JOB_SERVICE_UNAVAILABLE"})
	}
}
