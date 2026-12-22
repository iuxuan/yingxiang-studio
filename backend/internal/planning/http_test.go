package planning

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/iuxuan/yingxiang-studio/backend/internal/project"
)

func TestStoryboardProviderAndValidation(t *testing.T) {
	input := request{"小禾在下雨后和阿谷修好一艘纸船。", []character{
		{ID: uuid.NewString(), Name: "小禾"},
		{ID: uuid.NewString(), Name: "阿谷"},
	}}
	makeOutline := func(cast, speaker string, count int) string {
		panel := `{"narrative":"纸船下水","scene":"院子","shot":"MEDIUM","angle":"平视","action":"小禾放下纸船","emotion":"期待","continuity":"船头朝南","cast":["` + cast + `"],"dialogues":[{"kind":"SPEECH","speaker":"` + speaker + `","text":"能浮起来了。"}]}`
		return `{"panels":[` + strings.TrimSuffix(strings.Repeat(panel+",", count), ",") + `]}`
	}
	for _, tc := range []struct {
		name           string
		providerOutput string
		want           int
	}{
		{"valid storyboard", makeOutline("A", "A", 8), http.StatusOK},
		{"missing panel", makeOutline("A", "A", 7), http.StatusBadGateway},
		{"invented cast", makeOutline("C", "A", 8), http.StatusBadGateway},
		{"speaker not in cast", makeOutline("A", "B", 8), http.StatusBadGateway},
		{"extra model fields", strings.Replace(makeOutline("A", "A", 8), `"action":`, `"imageId":"unexpected","action":`, 1), http.StatusBadGateway},
	} {
		t.Run(tc.name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body struct {
					Model    string              `json:"model"`
					Messages []map[string]string `json:"messages"`
					Format   map[string]string   `json:"response_format"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Model != "test-model" || body.Format["type"] != "json_object" || len(body.Messages) != 2 {
					t.Error("invalid Ark request", err)
				} else if material := body.Messages[1]["content"]; !strings.Contains(material, input.StoryBrief) || strings.Contains(material, input.Characters[0].ID) {
					t.Error("story material is missing or contains the internal ID")
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
					"finish_reason": "stop", "message": map[string]string{"content": tc.providerOutput},
				}}})
			}))
			defer upstream.Close()
			provider := arkProvider{upstream.Client(), upstream.URL, "test-model", "test-key"}
			router := gin.New()
			router.POST("/api/storyboard-plans", handle(provider.plan))
			data, err := json.Marshal(input)
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/storyboard-plans", strings.NewReader(string(data))))
			if rec.Code != tc.want {
				t.Fatalf("got %d, want %d", rec.Code, tc.want)
			}
			if tc.want != http.StatusOK {
				return
			}
			var response struct{ Panels []project.Panel }
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil || len(response.Panels) != 8 {
				t.Fatalf("invalid response: %v", err)
			}
			for _, panel := range response.Panels {
				if panel.SketchIndex != project.NoSampleSketch || panel.GeneratedImage != nil ||
					panel.CharacterIDs[0] != input.Characters[0].ID || *panel.Dialogues[0].SpeakerID != input.Characters[0].ID {
					t.Fatal("panel was not mapped to the existing character, or contains incorrect art data")
				}
			}
		})
	}
}

func TestModelNotOpenShowsActivationGuidance(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":"ModelNotOpen","message":"private provider details"}}`))
	}))
	defer upstream.Close()
	provider := arkProvider{upstream.Client(), upstream.URL, "test-model", "test-key"}
	router := gin.New()
	router.POST("/api/storyboard-plans", handle(provider.plan))
	data, err := json.Marshal(request{"两个人修好一艘纸船。", []character{
		{ID: uuid.NewString(), Name: "小禾"},
		{ID: uuid.NewString(), Name: "阿谷"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/storyboard-plans", strings.NewReader(string(data))))
	if rec.Code != http.StatusBadGateway ||
		!strings.Contains(rec.Body.String(), "STORYBOARD_MODEL_NOT_OPEN") ||
		!strings.Contains(rec.Body.String(), "开通管理") ||
		strings.Contains(rec.Body.String(), "private provider details") {
		t.Fatalf("unexpected response: %d %s", rec.Code, rec.Body.String())
	}
}

func TestPlannedBalloonDraft(t *testing.T) {
	data, err := os.ReadFile("../project/testdata/draft.json")
	if err != nil {
		t.Fatal(err)
	}
	var draft project.Draft
	if err := json.Unmarshal(data, &draft); err != nil {
		t.Fatal(err)
	}
	input := request{StoryBrief: draft.StoryBrief}
	for _, c := range draft.Characters {
		input.Characters = append(input.Characters, character{ID: c.ID, Name: c.Name})
	}
	const shot = `{"narrative":"出发","scene":"院子","shot":"MEDIUM","angle":"平视","action":"走","emotion":"期待","continuity":"向南","cast":["A"],"dialogues":[]}`
	var plan outline
	if err := json.Unmarshal([]byte(`{"panels":[`+strings.TrimSuffix(strings.Repeat(shot+",", 8), ",")+`]}`), &plan); err != nil {
		t.Fatal(err)
	}
	draft.Panels, err = plan.toPanels(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range draft.Panels {
		if p.LetteringPlacement == nil || *p.LetteringPlacement != "BALLOON" {
			t.Fatal("expected BALLOON")
		}
	}
	if err := draft.Validate(); err != nil {
		t.Fatal(err)
	}
}
