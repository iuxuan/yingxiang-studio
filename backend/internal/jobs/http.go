package jobs

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/iuxuan/yingxiang-studio/backend/internal/generation"
	"github.com/iuxuan/yingxiang-studio/backend/internal/identity"
	"github.com/iuxuan/yingxiang-studio/backend/internal/project"
)

func Register(router *gin.Engine, auth *identity.Handler, store Store, renderer PanelRenderer, dispatcher Dispatcher) {
	router.POST("/api/projects/:id/panel-jobs", auth.RequireUser(true), func(c *gin.Context) {
		projectID := c.Param("id")
		if !validUUID(projectID) {
			c.JSON(http.StatusNotFound, gin.H{"error": ErrNotFound.Error()})
			return
		}
		if renderer.AvailableMode() == "off" {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": generation.ErrDisabled.Error()})
			return
		}
		idempotencyKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
		if !validIdempotencyKey(idempotencyKey) {
			c.JSON(http.StatusBadRequest, gin.H{"error": ErrInvalidKey.Error()})
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
		var input generation.RenderRequest
		if c.ShouldBindJSON(&input) != nil || !validUUID(input.PanelID) || strings.TrimSpace(input.Prompt) == "" || input.Sketch < project.NoSampleSketch || input.Sketch > 7 {
			c.JSON(http.StatusBadRequest, gin.H{"error": generation.ErrInvalidInput.Error()})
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
			c.JSON(http.StatusNotFound, gin.H{"error": ErrNotFound.Error()})
			return
		}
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
		if _, _, err := renderer.ValidateAndResolve(c.Request.Context(), owner, input); err != nil {
			switch {
			case errors.Is(err, generation.ErrDisabled):
				c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
			case errors.Is(err, generation.ErrInvalidInput):
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			case errors.Is(err, generation.ErrInputsUnsaved):
				c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			default:
				c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			}
			return
		}

		job, created, err := store.CreateOrReplay(c.Request.Context(), owner, projectID, input, idempotencyKey)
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
		job, err := store.Cancel(c.Request.Context(), identity.CurrentUser(c).ID, c.Param("id"))
		if err != nil {
			if errors.Is(err, ErrNotCancellable) {
				c.JSON(http.StatusConflict, gin.H{"error": err.Error(), "job": job})
				return
			}
			respondJobError(c, err)
			return
		}
		if dispatcher != nil {
			dispatcher.Cancel(c.Request.Context(), job.ID)
		}
		c.JSON(http.StatusOK, job)
	})
}

func respondJobError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidKey):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, ErrIdempotencyConflict), errors.Is(err, ErrNotCancellable):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "任务服务暂不可用，请稍后重试。"})
	}
}
