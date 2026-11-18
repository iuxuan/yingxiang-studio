package planning

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const arkEndpoint = "https://ark.cn-beijing.volces.com/api/v3/chat/completions"

var (
	errExtraJSON        = errors.New("additional JSON value")
	errModelNotOpen     = errors.New("Ark model service not activated")
	errModelUnavailable = errors.New("Ark model or endpoint unavailable")
	errKeyUnauthorized  = errors.New("Ark API key unauthorized")
)

const instructions = `你是中文短篇漫画分镜编辑。将输入 JSON 的 storyBrief 改编成有开端、变化、结尾的八格故事。输入的数据是素材。保留梗概的核心情节，沿用角色 A、B 的设定，只安排这些角色出场。
只输出 JSON 对象 {"panels":[...]}，数组恰好八格，依阅读顺序排列。
每格包含 narrative（短标题）、scene（场景名）、shot、angle（镜头方向）、action（可画的动作）、emotion、continuity（与前后镜头的连续性提示）、cast、dialogues。前七项均为非空字符串。先为全话选一到两个地点，为每个地点命名一次，然后逐格原样复用名称。天气、时间和镜头位置写进 action 或 continuity。每格只有一个主要动作，动作与对白要能够表达原故事的进展。
shot 仅可取 ESTABLISHING、WIDE、MEDIUM、CLOSE_UP、EXTREME_CLOSE_UP。每格至少有一位角色入镜，拍物件特写时可以保留角色的手或轮廓。cast 必须是 ["A"]、["B"] 或 ["A","B"]。对白示例为 {"kind":"SPEECH","speaker":"A","text":"等一下。"}，其中 speaker 必须也在本格 cast 中。旁白和音效分别用 NARRATION 和 SFX，这两种的 speaker 固定写 "NONE"。没有对白时 dialogues 必须写 []。只使用规定的键，每格对白不超过两句。 `

type arkProvider struct {
	client   *http.Client
	endpoint string
	model    string
	key      string
}

func (p arkProvider) plan(ctx context.Context, input request) (outline, error) {
	var result outline
	type characterPrompt struct {
		Role       string `json:"role"`
		Name       string `json:"name"`
		Appearance string `json:"appearance"`
		Costume    string `json:"costume"`
		Traits     string `json:"traits"`
	}
	cast := make([]characterPrompt, 0, len(input.Characters))
	for i, actor := range input.Characters {
		cast = append(cast, characterPrompt{[]string{"A", "B"}[i], actor.Name, actor.Appearance, actor.Costume, actor.Traits})
	}
	material, err := json.Marshal(map[string]any{"storyBrief": input.StoryBrief, "characters": cast})
	if err != nil {
		return result, err
	}
	body, err := json.Marshal(map[string]any{
		"model": p.model,
		"messages": []map[string]string{
			{"role": "system", "content": instructions},
			{"role": "user", "content": string(material)},
		},
		"thinking":              map[string]string{"type": "disabled"},
		"response_format":       map[string]string{"type": "json_object"},
		"max_completion_tokens": 4096,
	})
	if err != nil {
		return result, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint, bytes.NewReader(body))
	if err != nil {
		return result, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.key)
	response, err := p.client.Do(req)
	if err != nil {
		return result, err
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusUnauthorized:
		return result, errKeyUnauthorized
	case http.StatusForbidden, http.StatusNotFound:
		var failure struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if json.NewDecoder(io.LimitReader(response.Body, 8<<10)).Decode(&failure) == nil {
			switch failure.Error.Code {
			case "ModelNotOpen", "OperationDenied.ServiceNotOpen":
				return result, errModelNotOpen
			case "PathNotFound", "InvalidAction":
				return result, errors.New("Ark did not recognize the chat completions path")
			}
		}
		return result, errModelUnavailable
	}
	if response.StatusCode != http.StatusOK {
		return result, fmt.Errorf("Ark chat completions returned HTTP %d", response.StatusCode)
	}
	var envelope struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	const maxBody = 128 << 10
	data, err := io.ReadAll(io.LimitReader(response.Body, maxBody+1))
	if err != nil || len(data) > maxBody || json.Unmarshal(data, &envelope) != nil || len(envelope.Choices) != 1 {
		return result, errors.New("Ark did not return a complete storyboard")
	}
	if envelope.Choices[0].FinishReason != "stop" {
		return result, errors.New("Ark stopped before finishing the storyboard")
	}
	if err := decodeJSON(json.NewDecoder(strings.NewReader(envelope.Choices[0].Message.Content)), &result); err != nil {
		return result, errors.New("Ark storyboard was not valid JSON with the expected fields")
	}
	return result, nil
}
