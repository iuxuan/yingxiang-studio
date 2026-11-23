package project

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/iuxuan/yingxiang-studio/backend/internal/devconfig"
	"github.com/iuxuan/yingxiang-studio/backend/internal/identity"
	"github.com/iuxuan/yingxiang-studio/backend/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

const origin = "http://127.0.0.1:4173"

func fixture(t *testing.T) Draft {
	t.Helper()
	data, err := os.ReadFile("testdata/draft.json")
	if err != nil {
		t.Fatal(err)
	}
	var d Draft
	if err = json.Unmarshal(data, &d); err != nil {
		t.Fatal(err)
	}
	return d
}
func poolForTest(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn, err := devconfig.DatabaseURL()
	if err != nil {
		t.Skip("set POSTGRES_PASSWORD for real PG integration")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := "project_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close(); _, _ = admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); admin.Close() })
	for _, sql := range []string{migrations.IdentitySQL, migrations.ProjectSQL} {
		if _, err = pool.Exec(ctx, strings.Split(sql, "-- +goose Down")[0]); err != nil {
			t.Fatal(err)
		}
	}
	return pool
}

type actor struct {
	Cookie *http.Cookie
	CSRF   string
	User   identity.User
}

func call(r http.Handler, a actor, method, path string, body any) *httptest.ResponseRecorder {
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	req.Header.Set("Origin", origin)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-XSRF-TOKEN", a.CSRF)
	req.Header.Set("X-Account-ID", a.User.ID)
	if d, ok := body.(Draft); ok && method == "POST" {
		req.Header.Set("Idempotency-Key", d.ID)
	}
	if a.Cookie != nil {
		req.AddCookie(a.Cookie)
	}
	out := httptest.NewRecorder()
	r.ServeHTTP(out, req)
	return out
}
func status(t *testing.T, r *httptest.ResponseRecorder, want int) {
	t.Helper()
	if r.Code != want {
		t.Fatalf("status %d want %d: %s", r.Code, want, r.Body.String())
	}
}
func session(t *testing.T, r *httptest.ResponseRecorder, previous actor) actor {
	t.Helper()
	status(t, r, 200)
	var s struct {
		User identity.User `json:"user"`
		CSRF string        `json:"csrfToken"`
	}
	if err := json.Unmarshal(r.Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	a := actor{User: s.User, CSRF: s.CSRF, Cookie: previous.Cookie}
	for _, c := range r.Result().Cookies() {
		if c.Name == identity.CookieName {
			a.Cookie = c
		}
	}
	return a
}
func register(t *testing.T, r http.Handler, name string) actor {
	guest := session(t, call(r, actor{}, "GET", "/api/auth/session", nil), actor{})
	return session(t, call(r, guest, "POST", "/api/auth/register", map[string]string{"username": name, "password": "long-test-password"}), guest)
}
func router(t *testing.T, pool *pgxpool.Pool) http.Handler {
	t.Helper()
	gin.SetMode(gin.TestMode)
	h, err := identity.NewHandler(identity.PostgresStore{Pool: pool}, identity.Options{Origin: origin, Cost: bcrypt.MinCost})
	if err != nil {
		t.Fatal(err)
	}
	r := h.Router()
	Register(r, h, Store{Pool: pool})
	return r
}
func readDraft(t *testing.T, r *httptest.ResponseRecorder) Draft {
	t.Helper()
	status(t, r, 200)
	var d Draft
	if err := json.Unmarshal(r.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	return d
}
func TestModelValidation(t *testing.T) {
	d := fixture(t)
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, placement := range []string{"BELOW", "ABOVE", "OVERLAY_TOP", "OVERLAY_BOTTOM"} {
		copy := fixture(t)
		p := placement
		copy.Panels[0].LetteringPlacement = &p
		if err := copy.Validate(); err != nil {
			t.Fatalf("valid placement %q rejected: %v", placement, err)
		}
	}
	for name, mutate := range map[string]func(*Draft){
		"foreign_cast":     func(d *Draft) { d.Panels[0].CharacterIDs = []string{uuid.NewString()} },
		"missing_cast":     func(d *Draft) { d.Panels[0].CharacterIDs = nil },
		"duplicate_id":     func(d *Draft) { d.Characters[1].ID = d.Characters[0].ID },
		"bad_speaker":      func(d *Draft) { id := uuid.NewString(); d.Panels[0].Dialogues[0].SpeakerID = &id },
		"long_emoji_title": func(d *Draft) { d.Title = strings.Repeat("😀", 41) },
		"blank_title":      func(d *Draft) { d.Title = "   " },
		"null_dialogues":   func(d *Draft) { d.Panels[0].Dialogues = nil },
		"invalid_layout":   func(d *Draft) { d.Direction = "RIGHT_TO_LEFT" },
		"empty_placement": func(d *Draft) {
			p := ""
			d.Panels[0].LetteringPlacement = &p
		},
		"unknown_placement": func(d *Draft) {
			p := "CENTER"
			d.Panels[0].LetteringPlacement = &p
		},
		"lowercase_placement": func(d *Draft) {
			p := "below"
			d.Panels[0].LetteringPlacement = &p
		},
		"thought_kind": func(d *Draft) {
			d.Panels[0].Dialogues[0].Kind = "THOUGHT"
		},
		"too_many_dialogues": func(d *Draft) {
			d.Panels[0].Dialogues = make([]Dialogue, 9)
			for i := range d.Panels[0].Dialogues {
				d.Panels[0].Dialogues[i] = Dialogue{ID: uuid.NewString(), Kind: "NARRATION", Text: "多一条"}
			}
		},
		"previous_without_current": func(d *Draft) {
			d.Panels[0].PreviousImage = &GeneratedImage{ID: uuid.NewString(), Source: "upload"}
		},
		"duplicate_artwork": func(d *Draft) {
			image := &GeneratedImage{ID: uuid.NewString(), Source: "upload"}
			d.Panels[0].PreviousImage, d.Panels[0].GeneratedImage = image, image
		},
	} {
		t.Run(name, func(t *testing.T) {
			copy := fixture(t)
			mutate(&copy)
			if copy.Validate() == nil {
				t.Fatal("invalid draft accepted")
			}
		})
	}
}

func TestArtworkReplacementAndRestorePersist(t *testing.T) {
	r := router(t, poolForTest(t))
	artist := register(t, r, "artwork_artist")
	draft := fixture(t)
	index := 2
	original := &GeneratedImage{ID: uuid.NewString(), Source: "ark"}
	candidate := &GeneratedImage{ID: uuid.NewString(), Source: "upload"}
	draft.Panels[index].GeneratedImage = original
	initial := readDraft(t, call(r, artist, "POST", "/api/projects", draft))
	url := "/api/projects/" + draft.ID
	saved := initial
	saved.Panels[index].GeneratedImage, saved.Panels[index].PreviousImage = candidate, original
	readDraft(t, call(r, artist, "PUT", url+"/draft", saved))
	read := readDraft(t, call(r, artist, "GET", url, nil))
	if !reflect.DeepEqual(read.Panels[index].GeneratedImage, candidate) || !reflect.DeepEqual(read.Panels[index].PreviousImage, original) {
		t.Fatal("could not reopen both images after replacing the adopted artwork")
	}
	read.Panels[index].GeneratedImage, read.Panels[index].PreviousImage = read.Panels[index].PreviousImage, read.Panels[index].GeneratedImage
	readDraft(t, call(r, artist, "PUT", url+"/draft", read))
	restored := readDraft(t, call(r, artist, "GET", url, nil))
	if !reflect.DeepEqual(restored.Panels[index].GeneratedImage, original) || !reflect.DeepEqual(restored.Panels[index].PreviousImage, candidate) {
		t.Fatal("could not reopen both images after restoring the previous artwork")
	}
}

func TestProjectLifecycleIsolationAndConflicts(t *testing.T) {
	pool := poolForTest(t)
	r := router(t, pool)
	a := register(t, r, "artist_a")
	b := register(t, r, "artist_b")
	d := fixture(t)
	d.SamplePreset = "campus-club-3d"
	d.StylePreset = "ANIME_3D"
	status(t, call(r, actor{}, "GET", "/api/projects", nil), 401)
	status(t, call(r, actor{}, "POST", "/api/projects", d), 401)
	saved := readDraft(t, call(r, a, "POST", "/api/projects", d))
	if saved.Version != 1 || saved.ID != d.ID {
		t.Fatal("bad create revision")
	}
	expected := d
	expected.Version = saved.Version
	expected.UpdatedAt = saved.UpdatedAt
	if !reflect.DeepEqual(saved, expected) {
		t.Fatal("round trip lost fields")
	}
	// Exact duplicate creation is safe even if the first response was lost.
	replay := readDraft(t, call(r, a, "POST", "/api/projects", d))
	if replay.Version != 1 {
		t.Fatal("duplicate creation")
	}
	changed := d
	changed.Title = "different request"
	status(t, call(r, a, "POST", "/api/projects", changed), 409)
	status(t, call(r, b, "GET", "/api/projects/"+d.ID, nil), 404)
	status(t, call(r, b, "PUT", "/api/projects/"+d.ID+"/draft", saved), 404)
	status(t, call(r, b, "POST", "/api/projects", d), 404)
	var page Page
	response := call(r, b, "GET", "/api/projects", nil)
	status(t, response, 200)
	_ = json.Unmarshal(response.Body.Bytes(), &page)
	if len(page.Projects) != 0 {
		t.Fatal("leaked another account's projects")
	}
	mismatch := a
	mismatch.User = b.User
	status(t, call(r, mismatch, "POST", "/api/projects", d), 409)
	noCSRF := a
	noCSRF.CSRF = "wrong"
	status(t, call(r, noCSRF, "PUT", "/api/projects/"+d.ID+"/draft", saved), 403)
	invalid := fixture(t)
	invalid.Panels[0].CharacterIDs = []string{uuid.NewString()}
	status(t, call(r, a, "PUT", "/api/projects/"+d.ID+"/draft", invalid), 422)
	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM comic_panel WHERE project_id=$1", d.ID).Scan(&n); err != nil || n != 8 {
		t.Fatal("failed write damaged existing panels")
	}
	// Two requests based on one revision: exactly one may commit.
	first, second := saved, saved
	first.Title = "A wins?"
	second.Title = "B wins?"
	responses := make(chan *httptest.ResponseRecorder, 2)
	var wg sync.WaitGroup
	for _, draft := range []Draft{first, second} {
		wg.Add(1)
		go func(d Draft) { defer wg.Done(); responses <- call(r, a, "PUT", "/api/projects/"+d.ID+"/draft", d) }(draft)
	}
	wg.Wait()
	close(responses)
	codes := map[int]int{}
	for result := range responses {
		codes[result.Code]++
	}
	if codes[200] != 1 || codes[409] != 1 {
		t.Fatalf("concurrent result: %v", codes)
	}
	current := readDraft(t, call(r, a, "GET", "/api/projects/"+d.ID, nil))
	if current.Version != 2 {
		t.Fatal("lost revision")
	}
	current.Panels[0], current.Panels[1] = current.Panels[1], current.Panels[0]
	current.Panels[0].Dialogues = append(current.Panels[0].Dialogues, Dialogue{ID: uuid.NewString(), Kind: "NARRATION", Text: "新版对白"})
	current = readDraft(t, call(r, a, "PUT", "/api/projects/"+d.ID+"/draft", current))
	// New handler simulates process restart; login rotates session but preserves all project fields.
	r = router(t, pool)
	guest := session(t, call(r, a, "POST", "/api/auth/logout", map[string]string{}), a)
	status(t, call(r, a, "GET", "/api/projects/"+d.ID, nil), 401)
	again := session(t, call(r, guest, "POST", "/api/auth/login", map[string]string{"username": "artist_a", "password": "long-test-password"}), guest)
	reopened := readDraft(t, call(r, again, "GET", "/api/projects/"+d.ID, nil))
	if !reflect.DeepEqual(current, reopened) {
		t.Fatal("logout/restart/relogin lost content or order")
	}
}
func TestPaginationAndTransactionRollback(t *testing.T) {
	pool := poolForTest(t)
	r := router(t, pool)
	a := register(t, r, "many_projects")
	store := Store{Pool: pool}
	ctx := context.Background()
	d := fixture(t)
	for i := 0; i < 52; i++ {
		d.ID = uuid.NewString()
		if _, err := store.Save(ctx, a.User.ID, d, true); err != nil {
			t.Fatal(err)
		}
	}
	response := call(r, a, "GET", "/api/projects", nil)
	status(t, response, 200)
	var page Page
	_ = json.Unmarshal(response.Body.Bytes(), &page)
	if len(page.Projects) != 50 || page.NextCursor == "" {
		t.Fatal("page limit/cursor missing")
	}
	second := call(r, a, "GET", "/api/projects?cursor="+page.NextCursor, nil)
	status(t, second, 200)
	var next Page
	_ = json.Unmarshal(second.Body.Bytes(), &next)
	if len(next.Projects) != 2 || next.NextCursor != "" {
		t.Fatal("pagination lost projects")
	}
	status(t, call(r, a, "GET", "/api/projects?cursor=broken", nil), 400)
	original, err := store.Get(ctx, a.User.ID, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Force a child constraint failure after metadata UPDATE; all earlier changes must roll back.
	if _, err = pool.Exec(ctx, `ALTER TABLE comic_panel ADD CONSTRAINT forced_failure CHECK ((content->>'action') <> 'force rollback')`); err != nil {
		t.Fatal(err)
	}
	draft := fixture(t)
	draft.ID = original.ID
	draft.Title = "must not commit"
	draft.Panels[0].Action = "force rollback"
	if _, err = store.Save(ctx, a.User.ID, draft, false); err == nil {
		t.Fatal("expected DB constraint failure")
	}
	after, err := store.Get(ctx, a.User.ID, d.ID)
	if err != nil || !reflect.DeepEqual(original, after) {
		t.Fatal("partial save escaped transaction")
	}
}

func TestStrictDecode(t *testing.T) {
	data, _ := json.Marshal(fixture(t))
	if _, err := decodeDraft(data); err != nil {
		t.Fatal(err)
	}
	var valid map[string]any
	_ = json.Unmarshal(data, &valid)
	for _, kind := range []string{"missing", "null", "unknown", "trailing", "details_null", "placement_null"} {
		t.Run(kind, func(t *testing.T) {
			var body map[string]any
			_ = json.Unmarshal(data, &body)
			switch kind {
			case "missing":
				delete(body, "storyBrief")
			case "null":
				body["title"] = nil
			case "unknown":
				body["ownerId"] = "attacker"
			case "details_null":
				body["characters"].([]any)[0].(map[string]any)["details"] = nil
			case "placement_null":
				body["panels"].([]any)[0].(map[string]any)["letteringPlacement"] = nil
			}
			encoded, _ := json.Marshal(body)
			if kind == "trailing" {
				encoded = append(encoded, []byte(" {}")...)
			}
			if _, err := decodeDraft(encoded); err == nil {
				t.Fatal("invalid JSON shape accepted")
			}
		})
	}
}

func TestLetteringPlacementAndDialogueOrderPersist(t *testing.T) {
	pool := poolForTest(t)
	r := router(t, pool)
	artist := register(t, r, "lettering_artist")
	draft := fixture(t)
	// Keep panel 0 without letteringPlacement (legacy omission), set explicit values on panels 1..4.
	placements := []string{"BELOW", "ABOVE", "OVERLAY_TOP", "OVERLAY_BOTTOM"}
	for i, val := range placements {
		p := val
		draft.Panels[i+1].LetteringPlacement = &p
	}
	speaker := draft.Panels[1].CharacterIDs[0]
	draft.Panels[1].Dialogues = []Dialogue{
		{ID: uuid.NewString(), SpeakerID: nil, Kind: "SFX", Text: "哗啦——"},
		{ID: uuid.NewString(), SpeakerID: &speaker, Kind: "SPEECH", Text: "第一行\n第二行 <b>HTML</b>"},
		{ID: uuid.NewString(), SpeakerID: nil, Kind: "NARRATION", Text: strings.Repeat("雨", 500)},
		{ID: uuid.NewString(), SpeakerID: nil, Kind: "NARRATION", Text: "   "},
		{ID: uuid.NewString(), SpeakerID: &speaker, Kind: "SPEECH", Text: strings.Repeat("abcde12345", 20)},
		{ID: uuid.NewString(), SpeakerID: nil, Kind: "SFX", Text: "滴答"},
		{ID: uuid.NewString(), SpeakerID: &speaker, Kind: "SPEECH", Text: "第七条"},
		{ID: uuid.NewString(), SpeakerID: nil, Kind: "NARRATION", Text: "第八条"},
	}
	draft.Panels[2].Dialogues = []Dialogue{}
	saved := readDraft(t, call(r, artist, "POST", "/api/projects", draft))
	if saved.Panels[0].LetteringPlacement != nil {
		t.Fatalf("legacy omitted placement was mutated to %v", *saved.Panels[0].LetteringPlacement)
	}
	for i, want := range placements {
		got := saved.Panels[i+1].LetteringPlacement
		if got == nil || *got != want {
			t.Fatalf("panel %d placement = %v, want %s", i+1, got, want)
		}
	}
	// Reorder dialogues and change placement, save update, reject stale revision & invalid enum.
	stale := saved
	stale.Panels = append([]Panel(nil), saved.Panels...)
	saved.Panels[1].Dialogues = append([]Dialogue(nil), saved.Panels[1].Dialogues...)
	saved.Panels[1].Dialogues[0], saved.Panels[1].Dialogues[1] = saved.Panels[1].Dialogues[1], saved.Panels[1].Dialogues[0]
	nextPlacement := "ABOVE"
	saved.Panels[0].LetteringPlacement = &nextPlacement
	updated := readDraft(t, call(r, artist, "PUT", "/api/projects/"+draft.ID+"/draft", saved))
	status(t, call(r, artist, "PUT", "/api/projects/"+draft.ID+"/draft", stale), 409)
	bad := updated
	bad.Panels = append([]Panel(nil), updated.Panels...)
	invalidPlacement := "MIDDLE"
	bad.Panels[0].LetteringPlacement = &invalidPlacement
	status(t, call(r, artist, "PUT", "/api/projects/"+draft.ID+"/draft", bad), 422)
	// Logout, recreate router, relogin, verify full persistence.
	r = router(t, pool)
	guest := session(t, call(r, artist, "POST", "/api/auth/logout", map[string]string{}), artist)
	again := session(t, call(r, guest, "POST", "/api/auth/login", map[string]string{"username": "lettering_artist", "password": "long-test-password"}), guest)
	reopened := readDraft(t, call(r, again, "GET", "/api/projects/"+draft.ID, nil))
	if !reflect.DeepEqual(updated, reopened) {
		t.Fatalf("reopened draft lost letteringPlacement or dialogue order/content")
	}
}
