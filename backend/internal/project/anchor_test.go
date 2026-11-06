package project

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/google/uuid"
)

func TestSceneAndPropInputsPersistAndExcludeHiddenObjects(t *testing.T) {
	pool := poolForTest(t)
	account := register(t, router(t, pool), "anchor_artist")
	store := Store{Pool: pool, ReferenceRoot: t.TempDir()}
	ctx := context.Background()
	draft, err := store.Save(ctx, account.User.ID, fixture(t), true)
	if err != nil {
		t.Fatal(err)
	}
	scene := GenerationAnchor{ID: uuid.NewString(), Kind: "SCENE", Name: "银杏道", ImageID: uuid.NewString(), Description: "桌子在右侧"}
	prop := GenerationAnchor{ID: uuid.NewString(), Kind: "PROP", Name: "旁轴相机", ImageID: uuid.NewString(), Description: "平顶银色"}
	for _, anchor := range []GenerationAnchor{scene, prop} {
		path := store.anchorImagePath(account.User.ID, draft.ID, anchor.ImageID)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(anchor.Name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	draft.Anchors = []GenerationAnchor{scene, prop}
	draft.Panels[0].AnchorReferences = []AnchorSelection{{scene.ID, "VISIBLE"}, {prop.ID, "OCCLUDED"}}
	if err := draft.Validate(); err != nil {
		t.Fatal(err)
	}
	draft, err = store.Save(ctx, account.User.ID, draft, false)
	if err != nil {
		t.Fatal(err)
	}
	images, snapshots, err := store.ResolveInputs(ctx, account.User.ID, draft.ID, draft.Panels[0].ID, nil, draft.Panels[0].AnchorReferences)
	want := []string{"data:image/jpeg;base64," + base64.StdEncoding.EncodeToString([]byte(scene.Name))}
	if err != nil || !reflect.DeepEqual(images, want) || len(snapshots) != 2 || snapshots[1].Visibility != "OCCLUDED" {
		t.Fatalf("hidden prop became an input: %+v %v", snapshots, err)
	}
	changed := append([]AnchorSelection(nil), draft.Panels[0].AnchorReferences...)
	changed[1].Visibility = "VISIBLE"
	if _, _, err := store.ResolveInputs(ctx, account.User.ID, draft.ID, draft.Panels[0].ID, nil, changed); !errors.Is(err, ErrReferenceMismatch) {
		t.Fatal("unsaved visibility accepted")
	}
	draft.Panels[0].GeneratedImage = &GeneratedImage{ID: uuid.NewString(), Source: "ark", Anchors: snapshots}
	encoded, err := json.Marshal(draft)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeDraft(encoded); err != nil {
		t.Fatalf("generated anchor snapshot cannot pass the HTTP decoder: %v", err)
	}
	draft.Anchors[1].Description = "后续修改的说明"
	draft, err = store.Save(ctx, account.User.ID, draft, false)
	if err != nil {
		t.Fatal(err)
	}
	if draft.Panels[0].GeneratedImage.Anchors[1].Description != prop.Description {
		t.Fatal("old image snapshot changed")
	}
	if _, _, err := store.ResolveInputs(ctx, uuid.NewString(), draft.ID, draft.Panels[0].ID, nil, draft.Panels[0].AnchorReferences); !errors.Is(err, ErrNotFound) {
		t.Fatal("cross-account reference accepted")
	}
	broken := draft.Panels[0].AnchorReferences
	broken[0].Visibility = "OCCLUDED"
	if draft.Validate() == nil {
		t.Fatal("hidden scene accepted")
	}
}
