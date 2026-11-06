package project

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/iuxuan/yingxiang-studio/backend/internal/identity"
	"golang.org/x/crypto/bcrypt"
)

func TestTurnaroundReferencesSurvivePanelOutfitChange(t *testing.T) {
	pool := poolForTest(t)
	account := register(t, router(t, pool), "turnaround_artist")
	store := Store{Pool: pool, ReferenceRoot: t.TempDir()}
	ctx := context.Background()

	draft, err := store.Save(ctx, account.User.ID, fixture(t), true)
	if err != nil {
		t.Fatal(err)
	}
	panel := &draft.Panels[0]
	characterID := panel.CharacterIDs[0]
	var character *Character
	for i := range draft.Characters {
		if draft.Characters[i].ID == characterID {
			character = &draft.Characters[i]
			break
		}
	}
	if character == nil {
		t.Fatal("fixture has no lead character")
	}
	version := CharacterVersion{
		ID: uuid.NewString(), ImageID: uuid.NewString(), TurnaroundImageID: uuid.NewString(),
		Name: character.Name, Appearance: character.Appearance, Costume: character.Costume, Traits: character.Traits,
	}
	want := []string{}
	for i, imageID := range []string{version.ImageID, version.TurnaroundImageID} {
		file := store.referencePath(account.User.ID, draft.ID, character.ID, imageID)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		data := []byte{byte(i + 1)}
		if err := os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
		want = append(want, "data:image/jpeg;base64,"+base64.StdEncoding.EncodeToString(data))
	}
	character.Versions = []CharacterVersion{version}
	character.ActiveVersionID = version.ID
	draft, err = store.Save(ctx, account.User.ID, draft, false)
	if err != nil {
		t.Fatal(err)
	}

	draft.Panels[0].Outfits = []PanelOutfit{{CharacterID: characterID, Costume: "炭灰风衣"}}
	saved, err := store.Save(ctx, account.User.ID, draft, false)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(saved.Panels[0].Outfits, draft.Panels[0].Outfits) {
		t.Fatal("per-panel outfit was lost on save")
	}
	refs := []ReferenceSelection{{CharacterID: characterID, VersionID: version.ID}}
	got, err := store.ResolveReferences(ctx, account.User.ID, draft.ID, draft.Panels[0].ID, refs)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("wardrobe change altered the ordered identity inputs: %v", err)
	}
}

func TestReferenceCropKeepsOnlyTheChosenRegion(t *testing.T) {
	picture := image.NewRGBA(image.Rect(0, 0, 100, 60))
	for y := 0; y < 60; y++ {
		for x := 0; x < 100; x++ {
			c := color.RGBA{R: 255, A: 255}
			if x >= 50 {
				c = color.RGBA{B: 255, A: 255}
			}
			picture.Set(x, y, c)
		}
	}
	got, err := cropReference(picture, &ReferenceCrop{X: 50, Y: 10, Width: 40, Height: 40})
	if err != nil || got.Bounds() != image.Rect(0, 0, 40, 40) || got.At(0, 0) != (color.RGBA{B: 255, A: 255}) {
		t.Fatalf("wrong crop: %v", err)
	}
	for _, bad := range []ReferenceCrop{
		{X: -1, Width: 20, Height: 20}, {Width: 14, Height: 20}, {X: 80, Width: 40, Height: 40}, {Width: 1000, Height: 40},
	} {
		if _, err := cropReference(picture, &bad); err == nil {
			t.Fatalf("accepted invalid crop: %+v", bad)
		}
	}
}

func TestReferenceViewIgnoresScreenPlacement(t *testing.T) {
	for angle, want := range map[string]string{
		"平视，人物在画面左侧": "FRONT", "学姐在右": "FRONT", "严格左侧面胸上近景": "LEFT",
		"知夏右侧近景，向画面左侧看": "RIGHT", "从正后方平视": "BACK", "两人身后的跟拍": "BACK",
	} {
		if got := ReferenceViewFor(Panel{Angle: angle}); got != want {
			t.Fatalf("%s: got %s want %s", angle, got, want)
		}
	}
	if ReferenceViewFor(Panel{Angle: "正后方", ReferenceView: "LEFT"}) != "LEFT" {
		t.Fatal("manual selection ignored")
	}
}

func TestReferenceUploadCropUsesAuthenticatedProjectAndValidBounds(t *testing.T) {
	pool := poolForTest(t)
	store := Store{Pool: pool, ReferenceRoot: t.TempDir()}
	handler, err := identity.NewHandler(identity.PostgresStore{Pool: pool}, identity.Options{Origin: origin, Cost: bcrypt.MinCost})
	if err != nil {
		t.Fatal(err)
	}
	r := handler.Router()
	Register(r, handler, store)
	account := register(t, r, "crop_artist")
	draft, err := store.Save(context.Background(), account.User.ID, fixture(t), true)
	if err != nil {
		t.Fatal(err)
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 100, 100))); err != nil {
		t.Fatal(err)
	}
	body := map[string]any{"projectId": draft.ID, "characterId": draft.Characters[0].ID,
		"image": "data:image/png;base64," + base64.StdEncoding.EncodeToString(encoded.Bytes()),
		"crop":  ReferenceCrop{X: 10, Y: 20, Width: 40, Height: 30}}
	response := call(r, account, "POST", "/api/character-references", body)
	status(t, response, 201)
	var result struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(store.referencePath(account.User.ID, draft.ID, draft.Characters[0].ID, result.ID))
	if err != nil {
		t.Fatal(err)
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width != 40 || config.Height != 30 {
		t.Fatalf("wrong saved crop dimensions: %+v %v", config, err)
	}
	body["crop"] = ReferenceCrop{X: 90, Y: 20, Width: 40, Height: 30}
	status(t, call(r, account, "POST", "/api/character-references", body), 422)
	stranger := register(t, r, "other_crop_artist")
	status(t, call(r, stranger, "POST", "/api/character-references", body), 404)

	delete(body, "characterId")
	body["crop"] = ReferenceCrop{X: 10, Y: 20, Width: 40, Height: 30}
	response = call(r, account, "POST", "/api/generation-anchors", body)
	status(t, response, 201)
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	url := "/api/generation-anchors/" + account.User.ID + "/" + draft.ID + "/" + result.ID
	response = call(r, account, "GET", url, nil)
	status(t, response, 200)
	config, err = jpeg.DecodeConfig(bytes.NewReader(response.Body.Bytes()))
	if err != nil || config.Width != 40 || config.Height != 30 {
		t.Fatalf("wrong saved anchor crop: %+v %v", config, err)
	}
	status(t, call(r, stranger, "GET", url, nil), 409)
	status(t, call(r, stranger, "POST", "/api/generation-anchors", body), 404)
	body["crop"] = ReferenceCrop{X: 90, Y: 20, Width: 40, Height: 30}
	status(t, call(r, account, "POST", "/api/generation-anchors", body), 422)
}

func TestSingleViewReferencesAreSavedImmutableAndMatchThePanel(t *testing.T) {
	pool := poolForTest(t)
	account := register(t, router(t, pool), "single_view_artist")
	store := Store{Pool: pool, ReferenceRoot: t.TempDir()}
	ctx := context.Background()
	draft, err := store.Save(ctx, account.User.ID, fixture(t), true)
	if err != nil {
		t.Fatal(err)
	}
	character := &draft.Characters[0]
	version := CharacterVersion{ID: uuid.NewString(), ImageID: uuid.NewString(), TurnaroundImageID: uuid.NewString(),
		FrontImageID: uuid.NewString(), LeftImageID: uuid.NewString(), BackImageID: uuid.NewString(), RightImageID: uuid.NewString(), Name: character.Name}
	dataByID := map[string]string{}
	for _, id := range []string{version.ImageID, version.TurnaroundImageID, version.FrontImageID, version.LeftImageID, version.BackImageID, version.RightImageID} {
		path := store.referencePath(account.User.ID, draft.ID, character.ID, id)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(id), 0600); err != nil {
			t.Fatal(err)
		}
		dataByID[id] = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString([]byte(id))
	}
	character.Versions = []CharacterVersion{version}
	character.ActiveVersionID = version.ID
	characterID := character.ID
	draft.Panels[0].CharacterIDs = []string{characterID}
	for _, view := range []string{"FRONT", "LEFT", "BACK", "RIGHT"} {
		draft.Panels[0].ReferenceView = view
		draft.Panels[0].Outfits = []PanelOutfit{{CharacterID: characterID, Costume: "象牙白针织衫和长裤"}}
		draft, err = store.Save(ctx, account.User.ID, draft, false)
		if err != nil {
			t.Fatal(err)
		}
		refs := []ReferenceSelection{{CharacterID: characterID, VersionID: version.ID, View: view, SingleView: view != "FRONT"}}
		got, err := store.ResolveReferences(ctx, account.User.ID, draft.ID, draft.Panels[0].ID, refs)
		want := []string{dataByID[version.ImageID], dataByID[version.bodyImage(view)]}
		if view != "FRONT" {
			want = want[1:]
		}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: wrong view inputs: %v", view, err)
		}
		refs[0].View = "INVALID"
		if _, err := store.ResolveReferences(ctx, account.User.ID, draft.ID, draft.Panels[0].ID, refs); !errors.Is(err, ErrReferenceMismatch) {
			t.Fatal("wrong view was accepted")
		}
	}
	draft.Characters[0].Versions[0].FrontImageID = version.LeftImageID
	if _, err := store.Save(ctx, account.User.ID, draft, false); !errors.Is(err, ErrVersionHistoryChanged) {
		t.Fatalf("old version rewritten: %v", err)
	}
}
