package project

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/google/uuid"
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
