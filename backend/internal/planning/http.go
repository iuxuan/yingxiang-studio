// Package planning turns a story brief into a storyboard candidate.
package planning

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/iuxuan/yingxiang-studio/backend/internal/identity"
	"github.com/iuxuan/yingxiang-studio/backend/internal/project"
)

type character struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Appearance string `json:"appearance"`
	Costume    string `json:"costume"`
	Traits     string `json:"traits"`
}

type request struct {
	StoryBrief string      `json:"storyBrief"`
	Characters []character `json:"characters"`
}

type outline struct {
	Panels []struct {
		Narrative  string   `json:"narrative"`
		Scene      string   `json:"scene"`
		Shot       string   `json:"shot"`
		Angle      string   `json:"angle"`
		Action     string   `json:"action"`
		Emotion    string   `json:"emotion"`
		Continuity string   `json:"continuity"`
		Cast       []string `json:"cast"`
		Dialogues  []struct {
			Speaker string `json:"speaker"`
			Kind    string `json:"kind"`
			Text    string `json:"text"`
		} `json:"dialogues"`
	} `json:"panels"`
}

func Register(router *gin.Engine, auth *identity.Handler, model, key string) {
	var plan func(context.Context, request) (outline, error)
	if model != "" && key != "" {
		provider := arkProvider{http.DefaultClient, arkEndpoint, model, key}
		plan = provider.plan
	}
	router.POST("/api/storyboard-plans", auth.RequireUser(true), handle(plan))
}

func handle(plan func(context.Context, request) (outline, error)) gin.HandlerFunc {
	pending := make(chan struct{}, 1)
	return func(c *gin.Context) {
		if plan == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "故事分镜生成尚未启用，请在本地服务配置方舟文本模型。"})
			return
		}
		var input request
		body := http.MaxBytesReader(c.Writer, c.Request.Body, 24<<10)
		defer body.Close()
		if err := decodeJSON(json.NewDecoder(body), &input); err != nil || !input.valid() {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请填写故事梗概，并为两个角色位置填写姓名。"})
			return
		}
		select {
		case pending <- struct{}{}:
			defer func() { <-pending }()
		default:
			c.JSON(http.StatusTooManyRequests, gin.H{"error": "已有分镜正在生成，请稍后重试。"})
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 45*time.Second)
		defer cancel()
		result, err := plan(ctx, input)
		if err != nil {
			switch {
			case ctx.Err() == context.DeadlineExceeded:
				c.JSON(http.StatusGatewayTimeout, gin.H{"error": "生成分镜超时，当前分镜仍可编辑。"})
			case errors.Is(err, errKeyUnauthorized):
				c.JSON(http.StatusBadGateway, gin.H{"error": "方舟鉴权失败，请检查服务端 API Key。"})
			case errors.Is(err, errModelNotOpen):
				c.JSON(http.StatusBadGateway, gin.H{"error": "当前方舟账号未开通分镜使用的文本模型，请在方舟控制台的「开通管理」中开通该模型。", "code": "STORYBOARD_MODEL_NOT_OPEN"})
			case errors.Is(err, errModelUnavailable):
				c.JSON(http.StatusBadGateway, gin.H{"error": "方舟文本模型不可访问，请检查模型 ID 或接入点权限。"})
			default:
				log.Printf("storyboard planning failed: %v", err)
				c.JSON(http.StatusBadGateway, gin.H{"error": "方舟未返回可用的分镜，请稍后重试或检查文本模型权限。"})
			}
			return
		}
		panels, err := result.toPanels(input)
		if err != nil {
			log.Printf("storyboard outline rejected: %v", err)
			c.JSON(http.StatusBadGateway, gin.H{"error": "生成结果未通过八格分镜校验，请重新生成。"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"panels": panels})
	}
}

func (input request) valid() bool {
	if !validText(input.StoryBrief, 1200) || len(input.Characters) != 2 || input.Characters[0].ID == input.Characters[1].ID {
		return false
	}
	for _, member := range input.Characters {
		id, err := uuid.Parse(member.ID)
		if err != nil || id.String() != member.ID || !validText(member.Name, 40) ||
			!fits(member.Appearance, 500) || !fits(member.Costume, 300) || !fits(member.Traits, 300) {
			return false
		}
	}
	return true
}

func (draft outline) toPanels(input request) ([]project.Panel, error) {
	if len(draft.Panels) != 8 {
		return nil, fmt.Errorf("got %d panels, expected 8", len(draft.Panels))
	}
	roles := map[string]string{"A": input.Characters[0].ID, "B": input.Characters[1].ID}
	scenes := make(map[string]bool)
	panels := make([]project.Panel, 0, len(draft.Panels))
	for i, shot := range draft.Panels {
		for _, field := range []string{shot.Narrative, shot.Scene, shot.Angle, shot.Action, shot.Emotion, shot.Continuity} {
			if !validText(field, 1000) {
				return nil, fmt.Errorf("panel %d has an invalid text field", i+1)
			}
		}
		switch shot.Shot {
		case "ESTABLISHING", "WIDE", "MEDIUM", "CLOSE_UP", "EXTREME_CLOSE_UP":
		default:
			return nil, fmt.Errorf("panel %d has an invalid shot", i+1)
		}
		scene := strings.TrimSpace(shot.Scene)
		scenes[scene] = true
		if len(scenes) > 2 {
			return nil, fmt.Errorf("panel %d introduces a third scene", i+1)
		}
		if len(shot.Cast) < 1 || len(shot.Cast) > 2 {
			return nil, fmt.Errorf("panel %d has an invalid cast size", i+1)
		}
		if shot.Dialogues == nil || len(shot.Dialogues) > 8 {
			return nil, fmt.Errorf("panel %d has an invalid dialogue array", i+1)
		}
		placement := "BALLOON"
		panel := project.Panel{
			LetteringPlacement: &placement,
			ID:                 uuid.NewString(), Narrative: shot.Narrative, Scene: scene, Shot: shot.Shot,
			Angle: shot.Angle, Action: shot.Action, Emotion: shot.Emotion, Continuity: shot.Continuity,
			SketchIndex: project.NoSampleSketch, Dialogues: make([]project.Dialogue, 0, len(shot.Dialogues)),
		}
		cast := make(map[string]bool)
		for _, role := range shot.Cast {
			id, ok := roles[role]
			if !ok || cast[role] {
				return nil, fmt.Errorf("panel %d has an unknown or repeated cast role", i+1)
			}
			cast[role] = true
			panel.CharacterIDs = append(panel.CharacterIDs, id)
		}
		for _, row := range shot.Dialogues {
			if !validText(row.Text, 500) {
				return nil, fmt.Errorf("panel %d has invalid dialogue text", i+1)
			}
			line := project.Dialogue{ID: uuid.NewString(), Kind: row.Kind, Text: row.Text}
			switch row.Kind {
			case "SPEECH":
				if !cast[row.Speaker] {
					return nil, fmt.Errorf("panel %d has a speaker outside its cast", i+1)
				}
				id := roles[row.Speaker]
				line.SpeakerID = &id
			case "NARRATION", "SFX":
				if row.Speaker != "NONE" {
					return nil, fmt.Errorf("panel %d assigns a speaker to narration or sound", i+1)
				}
			default:
				return nil, fmt.Errorf("panel %d has an invalid dialogue kind", i+1)
			}
			panel.Dialogues = append(panel.Dialogues, line)
		}
		panels = append(panels, panel)
	}
	return panels, nil
}

func fits(text string, limit int) bool {
	return !strings.ContainsRune(text, 0) && len(utf16.Encode([]rune(text))) <= limit
}

func validText(text string, limit int) bool {
	return strings.TrimSpace(text) != "" && fits(text, limit)
}

func decodeJSON(decoder *json.Decoder, value any) error {
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return errExtraJSON
	}
	return nil
}
